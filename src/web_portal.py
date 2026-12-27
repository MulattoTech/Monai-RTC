"""Local Monai web player with a read-only view of camera HEVC metadata."""
import argparse
import http.client
import ipaddress
import json
import re
import subprocess
import threading
import time
import urllib.request
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path
from urllib.parse import urlsplit

from camera_environment import camera_environment
from media_tools import find_media_tool


WEB = Path(__file__).resolve().parents[1] / 'web'
STREAM = 'rtsp://127.0.0.1:8554/MonaiBabyCamera'
START_CODE = re.compile(rb'\x00\x00\x00?\x01')
# This exact prefix was correlated with the green phone overlay on this camera.
GREEN_RECT = re.compile(rb'0,3:(\d{1,5}),(\d{1,5});(\d{1,5}),(\d{1,5})\x00')
MAX_AGE = 0.45
WHEP_PATH = re.compile(r'/(MonaiBabyCameraBrowser|MonaiBabyCamera480)/whep(?:/([a-zA-Z0-9_-]{1,128}))?')
REMOTE_HOST = 'babycam.m-techlabs.com'


class Access:
    """Optional, read-only Cloudflare Access origin. Never trust identity headers alone."""
    def __init__(self, team, audience):
        import jwt
        if not re.fullmatch(r'[a-z0-9-]{1,63}', team) or not re.fullmatch(r'[a-f0-9]{64}', audience):
            raise ValueError('Invalid Access team slug or application audience')
        self.jwt = jwt
        self.audience = audience
        self.issuer = f'https://{team}.cloudflareaccess.com'
        self.keys = jwt.PyJWKClient(self.issuer + '/cdn-cgi/access/certs', timeout=5)

    def expiry(self, assertion):
        if not assertion:
            return 0
        try:
            key = self.keys.get_signing_key_from_jwt(assertion)
            claims = self.jwt.decode(assertion, key.key, algorithms=['RS256'],
                                     issuer=self.issuer, audience=self.audience,
                                     options={'require': ['exp', 'iat', 'sub', 'email']})
            return int(claims['exp']) if claims['email'] else 0
        except (self.jwt.PyJWTError, OSError, ValueError, TypeError, OverflowError):
            return 0


def parse_boxes(nal):
    """Return only the observed camera format. Ignore all other classes."""
    if len(nal) < 3 or nal[0] >> 1 & 63 != 39:
        return []
    payload = nal[2:].replace(b'\x00\x00\x03', b'\x00\x00')
    boxes = []
    pos = 0
    while pos < len(payload):
        if payload[pos:] == b'\x80':
            return boxes
        fields = []
        for _ in range(2):
            value = 0
            while pos < len(payload) and payload[pos] == 255:
                value += 255
                pos += 1
            if pos >= len(payload):
                return []
            fields.append(value + payload[pos])
            pos += 1
        kind, size = fields
        if pos + size > len(payload):
            return []
        if kind == 5 and size > 16:
            match = GREEN_RECT.fullmatch(payload[pos + 16:pos + size])
            if match:
                left, top, right, bottom = map(int, match.groups())
                if 0 <= left < right <= 10000 and 0 <= top < bottom <= 10000:
                    boxes.append([left, top, right, bottom])
        pos += size
    return []


def prefix_units(pipe):
    # FFmpeg filters out video slices. The next start code delimits each SEI.
    pending = b''
    while chunk := pipe.read1(8192):
        parts = START_CODE.split(pending + chunk)
        pending = parts.pop()
        if len(pending) > 65536:
            pending = b''
        for part in parts:
            if part and part[0] >> 1 & 63 == 39:
                yield part


class Metadata:
    def __init__(self, ffmpeg):
        self.ffmpeg = ffmpeg
        self.lock = threading.Lock()
        self.stopping = threading.Event()
        self.frame = (0, [])
        self.viewer_until = 0
        self.worker = None
        self.process = None

    def read(self):
        with self.lock:
            now = time.monotonic()
            self.viewer_until = now + 6
            if not self.stopping.is_set() and not self.worker:
                self.worker = threading.Thread(target=self.run, daemon=True)
                self.worker.start()
            seen, boxes = self.frame
            age = now - seen
            if not seen or age >= MAX_AGE:
                return {'online': False, 'boxes': [], 'ttl': 0}
            return {'online': True, 'boxes': boxes, 'ttl': int((MAX_AGE - age) * 1000)}

    def run(self):
        command = [
            self.ffmpeg, '-nostdin', '-v', 'error', '-rtsp_transport', 'tcp',
            '-timeout', '5000000', '-analyzeduration', '500000', '-probesize', '262144',
            '-i', STREAM, '-map', '0:v:0', '-c:v', 'copy',
            '-bsf:v', 'filter_units=pass_types=39|40', '-flush_packets', '1',
            '-f', 'hevc', 'pipe:1',
        ]
        try:
            while not self.stopping.is_set():
                with self.lock:
                    if time.monotonic() >= self.viewer_until or self.stopping.is_set():
                        return
                    self.process = subprocess.Popen(
                        command, stdout=subprocess.PIPE, stderr=subprocess.DEVNULL,
                        creationflags=getattr(subprocess, 'CREATE_NO_WINDOW', 0))
                    child = self.process
                try:
                    for nal in prefix_units(child.stdout):
                        with self.lock:
                            if self.stopping.is_set() or time.monotonic() >= self.viewer_until:
                                return
                            self.frame = (time.monotonic(), parse_boxes(nal))
                finally:
                    child.terminate()
                    child.wait()
                    child.stdout.close()
                    with self.lock:
                        self.frame = (0, [])
                        self.process = None
                self.stopping.wait(1)
        finally:
            with self.lock:
                self.worker = None

    def close(self):
        self.stopping.set()
        with self.lock:
            if self.process:
                self.process.terminate()
            worker = self.worker
        if worker:
            worker.join(timeout=6)


class Portal(BaseHTTPRequestHandler):
    media_slots = threading.BoundedSemaphore(4)
    timeout = 12

    def deny(self):
        # Closing a socket with unread control bytes can reset the response on Windows.
        size = self.headers.get('Content-Length', '')
        if (self.command == 'POST' and self.path in ('/api/control', '/api/phone')
                and re.fullmatch('[1-9][0-9]{0,2}', size) and 'Transfer-Encoding' not in self.headers):
            self.rfile.read(int(size))
        self.send_error(403)
        return False

    def parse_request(self):
        if not super().parse_request():
            return False
        port = self.server.server_port
        self.expires = None
        access = getattr(self.server, 'access', None)
        if access:
            if (self.headers.get_all('Host') == [REMOTE_HOST] and self.command == 'GET'
                    and (self.headers.get('Sec-Fetch-Site') != 'cross-site'
                         or self.headers.get('Sec-Fetch-Mode') == 'navigate')):
                self.expires = access.expiry(self.headers.get('Cf-Access-Jwt-Assertion'))
                if self.expires > time.time():
                    return True
            return self.deny()
        if (self.headers.get('Host') not in (f'127.0.0.1:{port}', f'localhost:{port}') or
                (self.headers.get('Sec-Fetch-Site') == 'cross-site' and
                 self.headers.get('Sec-Fetch-Mode') != 'navigate') or
                any(key.lower().startswith(('cf-', 'x-forwarded-', 'forwarded'))
                    for key in self.headers)):
            return self.deny()
        return True

    def stream_mp4(self, variant):
        """Fragmented H.264/AAC over HTTP for networks without a WebRTC route."""
        if not self.media_slots.acquire(blocking=False):
            self.send_error(503)
            return
        child = None
        try:
            child = subprocess.Popen([
                self.server.metadata.ffmpeg, '-nostdin', '-v', 'error',
                '-rtsp_transport', 'tcp', '-timeout', '12000000',
                '-i', 'rtsp://127.0.0.1:8554/' + variant,
                '-map', '0:v:0', '-map', '0:a:0?', '-c:v', 'copy',
                '-c:a', 'aac', '-b:a', '96k', '-movflags', 'empty_moov+default_base_moof+frag_keyframe',
                '-frag_duration', '250000', '-f', 'mp4', 'pipe:1'],
                stdout=subprocess.PIPE, stderr=subprocess.DEVNULL,
                creationflags=getattr(subprocess, 'CREATE_NO_WINDOW', 0))
            self.connection.settimeout(12)
            self.send_response(200)
            self.send_header('Content-Type', 'video/mp4')
            self.send_header('Cache-Control', 'private, no-store, no-transform')
            self.send_header('Cross-Origin-Resource-Policy', 'same-origin')
            self.send_header('Accept-Ranges', 'none')
            self.end_headers()
            while chunk := child.stdout.read1(65536):
                if self.expires and self.expires <= time.time():
                    break
                self.wfile.write(chunk)
        except OSError:
            self.close_connection = True
        finally:
            try:
                if child:
                    child.terminate()
                    child.wait()
                    child.stdout.close()
            finally:
                self.media_slots.release()

    def log_message(self, *args):
        pass

    def forward_whep(self):
        # Only these two playback endpoints may reach the loopback media service.
        match = WHEP_PATH.fullmatch(self.path)
        if not match or bool(match[2]) != (self.command in ('PATCH', 'DELETE')):
            self.send_error(404)
            return
        origin = self.headers.get('Origin')
        if origin and origin not in ('http://' + self.headers['Host'], 'https://' + self.headers['Host']):
            self.send_error(403)
            return
        length = self.headers.get('Content-Length', '0')
        if not re.fullmatch('[0-9]{1,6}', length) or int(length) > 131072 or 'Transfer-Encoding' in self.headers:
            self.send_error(400)
            return
        headers = {key: self.headers[key] for key in ('Content-Type', 'If-Match') if key in self.headers}
        upstream = http.client.HTTPConnection('127.0.0.1', 9889, timeout=40)
        try:
            upstream.request(self.command, self.path, self.rfile.read(int(length)), headers)
            response = upstream.getresponse()
            body = response.read()
            location = urlsplit(response.getheader('Location', '')).path
            if response.status == 201 and not (WHEP_PATH.fullmatch(location) and location.startswith(self.path + '/')):
                self.send_error(502)
                return
            self.send_response(response.status)
            if response.status == 201:
                self.send_header('Location', location)
            for key in ('Content-Type', 'ETag', 'Link', 'Accept-Patch'):
                for value in response.headers.get_all(key, []):
                    self.send_header(key, value)
            self.send_header('Cache-Control', 'no-store')
            if response.status != 204:
                self.send_header('Content-Length', str(len(body)))
            self.end_headers()
            self.wfile.write(body)
        except (http.client.HTTPException, OSError):
            self.send_error(502)
        finally:
            upstream.close()

    do_PATCH = do_DELETE = do_OPTIONS = forward_whep

    def local_controls(self):
        return (getattr(self.server, 'camera_ip', None) and
                self.headers.get('Host') == f'127.0.0.1:{self.server.server_port}' and
                not any(key.lower().startswith(('cf-', 'x-forwarded-', 'forwarded'))
                        for key in self.headers))

    def phone_request(self):
        from phone_console import PhoneError
        if (not self.local_controls() or not getattr(self.server, 'phone', None)
                or self.headers.get_all('Origin') != [f'http://127.0.0.1:{self.server.server_port}']
                or self.headers.get('Sec-Fetch-Site') != 'same-origin'
                or self.headers.get('Content-Type') != 'application/json'
                or self.headers.get('X-Monai-Control') != 'phone'):
            return self.deny()
        length = self.headers.get('Content-Length', '')
        if (not re.fullmatch('[1-9][0-9]{0,2}', length) or int(length) > 384
                or len(self.headers.get_all('Content-Length')) != 1 or 'Transfer-Encoding' in self.headers):
            self.send_error(400)
            return
        try:
            request = json.loads(self.rfile.read(int(length)))
        except (ValueError, UnicodeError):
            self.send_error(400)
            return
        try:
            body = json.dumps(self.server.phone.handle(request)).encode()
            status = 200
        except PhoneError as error:
            body, status = json.dumps({'error': str(error)}).encode(), 409
        except Exception:
            # Never expose Android UI text, local paths or ADB exceptions.
            body, status = b'{"error":"Phone check failed. Check the phone before trying again."}', 502
        self.send_response(status)
        self.send_header('Cache-Control', 'no-store')
        self.send_header('Content-Type', 'application/json')
        self.send_header('Content-Length', str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def do_POST(self):
        if self.path == '/api/phone':
            return self.phone_request()
        if self.path != '/api/control':
            return self.forward_whep()
        if (not self.local_controls() or
                self.headers.get('Origin') != f'http://127.0.0.1:{self.server.server_port}' or
                self.headers.get('Content-Type') != 'application/json' or
                self.headers.get('X-Monai-Control') != 'local'):
            return self.deny()
        length = self.headers.get('Content-Length', '')
        if not re.fullmatch('[1-9][0-9]?', length) or 'Transfer-Encoding' in self.headers:
            self.send_error(400)
            return
        try:
            action = json.loads(self.rfile.read(int(length)))
        except (ValueError, UnicodeError):
            self.send_error(400)
            return
        directions = {'up': '0', 'right': '2', 'down': '4', 'left': '6'}
        if not isinstance(action, str) or action not in (*directions, '2', '4', '8'):
            self.send_error(400)
            return
        if not self.server.control_lock.acquire(blocking=False):
            self.send_error(409)
            return
        try:
            if action in directions:
                # A single bounded nudge always ends with the native STOP handshake.
                result = subprocess.run(
                    [self.server.binary, 'rtsp', 'ptz', '--camera-ip', str(self.server.camera_ip),
                     '--value', directions[action], '--duration', '150ms'],
                    env=camera_environment(), stdin=subprocess.DEVNULL, stdout=subprocess.DEVNULL,
                    stderr=subprocess.DEVNULL, creationflags=getattr(subprocess, 'CREATE_NO_WINDOW', 0))
                self.send_response(502 if result.returncode else 204)
            else:
                request = urllib.request.Request(
                    'http://127.0.0.1:10001/quality', json.dumps({'clarity': int(action)}).encode(),
                    {'Content-Type': 'application/json', 'X-Monai-Control': 'desktop'})
                with urllib.request.urlopen(request, timeout=4) as reply:
                    self.send_response(202 if reply.status == 202 else 502)
            self.end_headers()
        except OSError:
            self.send_error(502)
        finally:
            self.server.control_lock.release()

    def do_GET(self):
        path = self.path.partition('?')[0]
        if self.expires:
            if path in ('/', '/index.html'):
                path = '/camera.html'
            if path not in ('/camera.html', '/icon-192.png', '/icon-512.png', '/manifest.json',
                            '/reader.js', '/detections.js', '/recording.js',
                            '/live/MonaiBabyCameraBrowser.mp4', '/live/MonaiBabyCamera480.mp4'):
                self.send_error(404)
                return
        stream = re.fullmatch(r'/live/(MonaiBabyCameraBrowser|MonaiBabyCamera480)\.mp4', path)
        if stream:
            return self.stream_mp4(stream[1])
        if path == '/api/settings':
            # Only the local bridge's filtered session-start snapshot is exposed.
            upstream = http.client.HTTPConnection('127.0.0.1', 10001, timeout=2)
            try:
                upstream.request('GET', '/settings')
                response = upstream.getresponse()
                payload = response.read(2049)
                if response.status != 200 or len(payload) > 2048:
                    self.send_response(204)
                    self.end_headers()
                    return
                snapshot = json.loads(payload)
                if not isinstance(snapshot, dict) or not isinstance(snapshot.get('values'), dict):
                    raise ValueError()
                allowed = ('cry', 'covered', 'missing', 'sleepSchedule', 'soothing', 'indicator')
                values = {k: v for k, v in snapshot['values'].items() if k in allowed and type(v) is bool}
                volume = snapshot['values'].get('volume')
                if type(volume) is int and 0 <= volume <= 100:
                    values['volume'] = volume
                stamp = snapshot.get('at')
                if not values or not isinstance(stamp, str) or not re.fullmatch(r'[0-9T:.Z-]{20,35}', stamp):
                    raise ValueError()
                body = json.dumps({'values': values, 'at': stamp}).encode()
                mime = 'application/json'
            except (http.client.HTTPException, OSError, ValueError):
                self.send_error(502)
                return
            finally:
                upstream.close()
        elif path == '/api/detections':
            body = json.dumps(self.server.metadata.read()).encode()
            mime = 'application/json'
        else:
            name = 'index.html' if path == '/' else path[1:]
            if not re.fullmatch(r'[\w-]+\.(?:js|css|html|png|json)', name) or not (WEB / name).is_file():
                self.send_error(404)
                return
            mime = {'.js': 'text/javascript', '.html': 'text/html; charset=utf-8',
                    '.css': 'text/css', '.png': 'image/png', '.json': 'application/json'}[Path(name).suffix]
            body = (WEB / name).read_bytes()
            if name.endswith('.html'):
                body = body.replace(b'<html lang="en">', b'<html lang="en" data-local-gateway>')
                if self.local_controls():
                    body = body.replace(b'data-local-gateway>', b'data-local-gateway data-controls>')
                    if getattr(self.server, 'phone', None) and name == 'camera.html':
                        body = body.replace(b'</head>', b'<script defer src="/phone.js"></script></head>')
                if self.expires:
                    body = body.replace(b'data-local-gateway>', b'data-local-gateway data-buffered-only>')
        self.send_response(200)
        self.send_header('Content-Type', mime)
        self.send_header('Cache-Control', 'no-store')
        self.send_header('X-Frame-Options', 'DENY')
        self.send_header('Content-Length', str(len(body)))
        self.end_headers()
        self.wfile.write(body)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--port', type=int, default=8765)
    parser.add_argument('--access-team')
    parser.add_argument('--access-audience')
    parser.add_argument('--phone', action='store_true', help='Enable the local Monai Android companion')
    parser.add_argument('--camera-ip', type=ipaddress.IPv4Address,
                        help='Enable direct loopback-only camera controls for this LAN address')
    parser.add_argument('--binary', type=Path, default=WEB.parent / 'bridge/tuya-ipc-terminal/tuya-ipc-terminal.exe')
    args = parser.parse_args()
    if args.phone and (not args.camera_ip or args.access_team or args.access_audience):
        parser.error('The phone companion requires local controls and is unavailable remotely.')
    with ThreadingHTTPServer(('127.0.0.1', args.port), Portal) as server:
        if args.access_team is not None or args.access_audience is not None:
            if not args.access_team or not args.access_audience or args.camera_ip:
                parser.error('Use both Access arguments on a separate viewer without controls.')
            server.access = Access(args.access_team, args.access_audience)
        if args.camera_ip:
            if not args.camera_ip.is_private or not args.binary.is_file():
                parser.error('Controls require a private camera address and the built native bridge.')
            server.camera_ip = args.camera_ip
            server.binary = str(args.binary.resolve())
            server.control_lock = threading.Lock()
            if args.phone:
                from phone_console import Companion
                server.phone = Companion()
        server.metadata = Metadata(find_media_tool('ffmpeg'))
        print(f'http://127.0.0.1:{server.server_port}/camera.html', flush=True)
        try:
            server.serve_forever()
        except KeyboardInterrupt:
            pass
        finally:
            server.metadata.close()


if __name__ == '__main__':
    main()
