"""Local Monai web player with a read-only view of camera HEVC metadata."""
import argparse
import calendar
import datetime as dt
import http.client
import ipaddress
import json
import re
import subprocess
import tempfile
import threading
import time
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path
from urllib.parse import urlsplit

from media_tools import find_media_tool
import timed_frames


WEB = Path(__file__).resolve().parents[1] / 'web'
STREAM = 'rtsp://127.0.0.1:8554/MonaiBabyCamera'
START_CODE = re.compile(rb'\x00\x00\x00?\x01')
FRAME_ROUTE = re.compile(r'/api/frames/([a-f0-9]{32})\?at=(\d{1,11})')
RECORDING_MONTH = re.compile(r'month=([0-9]{4})-(0[1-9]|1[0-2])')
RECORDING_DAY = re.compile(r'day=([0-9]{4}-[0-9]{2}-[0-9]{2})')
# The native bridge accepts at most 128 KiB, with 12 bytes per clip and
# 28 bytes of envelope. Allow space for the corresponding JSON response.
MAX_RECORDING_CLIPS = ((128 << 10) - 28) // 12
MAX_AGE = 0.45
BROWSER_VARIANT = r'MonaiBabyCamera(?:Browser|1080|480)'
WHEP_PATH = re.compile(rf'/({BROWSER_VARIANT})/whep(?:/([a-zA-Z0-9_-]{{1,128}}))?')
LIVE_MP4_PATH = re.compile(rf'/live/({BROWSER_VARIANT})\.mp4')
LIVE_CLIP_PATH = re.compile(rf'/clip/({BROWSER_VARIANT})\.mp4')
LIVE_CLIP_LIMIT = 16 << 20
REMOTE_HOST = 'babycam.m-techlabs.com'
LAN_RANGES = tuple(map(ipaddress.IPv4Network, ('10.0.0.0/8', '172.16.0.0/12', '192.168.0.0/16')))
LAN_HOSTNAME = re.compile(r'[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?(?:\.local|\.home\.arpa)?')
VIEWER_PATHS = frozenset((
    '/camera.html', '/icon-192.png', '/icon-512.png', '/manifest.json',
    '/reader.js', '/buffered.js', '/detections.js', '/recording.js', '/viewer-sw.js', '/api/stream-state',
))


BOOL_SETTINGS = {
    'indicator': 'Status light', 'rotate': 'Rotate image', 'watermark': 'Timestamp watermark',
    'privacy': 'Privacy mode', 'motionTracking': 'Motion tracking', 'cardRecording': 'SD card recording',
    'sleepSchedule': 'Scheduled sleep mode', 'cry': 'Cry detection', 'coo': 'Infant cooing',
    'soothing': 'Cry soothing', 'covered': 'Face covered', 'missing': 'Face missing',
    'fenceEnabled': 'Virtual fence detection', 'sleepDetection': 'Sleep detection',
    'trackingActive': 'Camera auto tracking', 'detectionOverlay': 'Device AI overlay',
}
TIME_SETTINGS = {
    'sleepStart': 'Sleep mode start', 'sleepEnd': 'Sleep mode end',
    'sootheStart': 'Soothing start', 'sootheEnd': 'Soothing end',
}
CLOCK_WINDOWS = {'sleepWindow': 'Sleep mode hours', 'sootheWindow': 'Soothing hours'}
CLOCK_TIME = re.compile(r'(?:[01][0-9]|2[0-3]):[0-5][0-9]')
CHOICE_SETTINGS = {
    'night': ('Infrared night vision', {'0': 'Automatic', '1': 'Off', '2': 'On'}),
    'cardMode': ('SD recording mode', {'1': 'Events', '2': 'Continuous'}),
}


INTEGER_CHOICES = {
    'crySensitivity': ('Cry sensitivity', {'0': 'Low', '1': 'Medium', '2': 'High'}),
    'fenceSensitivity': ('Virtual fence sensitivity', {'1': 'Level 1', '2': 'Level 2', '3': 'Level 3'}),
    'faceMode': ('Face detection mode', {'0': 'After sleep', '1': 'All day'}),
    'trackingTarget': ('Camera tracking target', {'0': 'Off', '1': 'Baby only', '2': 'Everyone, baby first'}),
}
PLAYBACK_STATES = {'0': 'Stopped', '1': 'Playing', '2': 'Paused'}
CARD_STATES = {'1': 'Ready', '2': 'Card error', '3': 'Low space', '4': 'Formatting', '5': 'No card', '7': 'Waiting for card'}
CARD_CAPACITY = {'totalKB': 'SD card capacity', 'usedKB': 'SD card used', 'freeKB': 'SD card free'}
POSITION_FIELDS = {'cameraPan': 'Reported pan position', 'cameraTilt': 'Reported tilt position'}
READ_ONLY_SETTINGS = frozenset(('privacy', 'cardStatus', 'fencePolygon', 'trackingActive', *CARD_CAPACITY, *POSITION_FIELDS))


def camera_ready():
    """Return the configured ingest's readiness, or None if the API is unavailable."""
    conn = http.client.HTTPConnection('127.0.0.1', 9997, timeout=1)
    try:
        conn.request('GET', '/v3/paths/get/MonaiBabyCamera')
        response = conn.getresponse()
        if response.status != 200:
            return None
        raw = response.read(4097)
        if len(raw) > 4096:
            return None
        path = json.loads(raw)
        if isinstance(path, dict) and path.get('name') == 'MonaiBabyCamera' and type(path.get('ready')) is bool:
            return path['ready']
    except (OSError, http.client.HTTPException, ValueError):
        pass
    finally:
        conn.close()
    return None


def has_1080p_relay():
    """Return whether MediaMTX has the path, or None when it cannot be checked."""
    conn = http.client.HTTPConnection('127.0.0.1', 9997, timeout=1)
    try:
        conn.request('GET', '/v3/config/paths/get/MonaiBabyCamera1080')
        response = conn.getresponse()
        if response.status == 404:
            return False
        if response.status != 200:
            return None
        raw = response.read(8193)
        config = json.loads(raw) if len(raw) <= 8192 else None
        return True if isinstance(config, dict) and config.get('name') == 'MonaiBabyCamera1080' else None
    except (OSError, http.client.HTTPException, ValueError):
        return None
    finally:
        conn.close()


def setting_field(name, value):
    if name in BOOL_SETTINGS and type(value) is bool:
        return {'label': BOOL_SETTINGS[name], 'type': 'boolean'}
    if name in TIME_SETTINGS and isinstance(value, str) and CLOCK_TIME.fullmatch(value):
        return {'label': TIME_SETTINGS[name], 'type': 'time'}
    if (name in CLOCK_WINDOWS and isinstance(value, dict) and value.keys() == {'start', 'end'}
            and all(isinstance(t, str) and CLOCK_TIME.fullmatch(t) for t in value.values())):
        return {'label': CLOCK_WINDOWS[name], 'type': 'window'}
    if name in CHOICE_SETTINGS and isinstance(value, str):
        label, choices = CHOICE_SETTINGS[name]
        if value in choices:
            return {'label': label, 'type': 'choice', 'choices': choices}
    if name in INTEGER_CHOICES and type(value) is int:
        label, choices = INTEGER_CHOICES[name]
        if str(value) in choices:
            return {'label': label, 'type': 'choice', 'choices': choices, 'numeric': True}
    if name == 'soothingPlayback' and type(value) is int and str(value) in PLAYBACK_STATES:
        return {'label': 'Soothing playback', 'type': 'stop-playback', 'choices': PLAYBACK_STATES}
    if name == 'cardStatus' and type(value) is int and str(value) in CARD_STATES:
        return {'label': 'SD card status', 'type': 'choice', 'choices': CARD_STATES}
    if name in CARD_CAPACITY and type(value) is int and 0 <= value <= 99_999_999_999:
        return {'label': CARD_CAPACITY[name], 'type': 'capacity'}
    if name in POSITION_FIELDS and type(value) in (int, float) and -10000 <= value <= 10000:
        return {'label': POSITION_FIELDS[name], 'type': 'position'}
    if (name == 'fencePolygon' and isinstance(value, list) and len(value) in range(6, 17, 2)
            and all(type(coord) is int and 0 <= coord <= 10000 for coord in value)):
        return {'label': 'Saved virtual fence', 'type': 'fence'}
    if (name == 'fenceRegion' and isinstance(value, dict)
            and value.keys() == {'points', 'enabled', 'sensitivity', 'rotate'}
            and type(value['enabled']) is bool and type(value['rotate']) is bool
            and type(value['sensitivity']) is int and value['sensitivity'] in (1, 2, 3)
            and (value['points'] is None or setting_field('fencePolygon', value['points']) is not None)):
        return {'label': 'Virtual fence boundary', 'type': 'fence-editor'}
    if name == 'volume' and type(value) is int and 0 <= value <= 100:
        return {'label': 'Camera speaker volume', 'type': 'number', 'min': 0, 'max': 100}
    return None


def filter_snapshot(payload):
    data = json.loads(payload)
    if not isinstance(data, dict) or not isinstance(data.get('values'), dict):
        raise ValueError('Invalid settings snapshot')
    stamp = data.get('at')
    if not isinstance(stamp, str) or not re.fullmatch(r'[0-9T:.Z-]{20,35}', stamp):
        raise ValueError('Invalid settings timestamp')
    values, fields = {}, {}
    editable = data.get('editable')
    card_status = data['values'].get('cardStatus')
    card_ready = type(card_status) is int and card_status in (1, 3)
    hide_capacity = 'cardStatus' in data['values'] and not card_ready
    for name, value in data['values'].items():
        if hide_capacity and name in CARD_CAPACITY:
            continue
        field = setting_field(name, value)
        if field is not None:
            values[name] = value
            field['editable'] = (name not in READ_ONLY_SETTINGS and data.get('connected') is True
                                 and isinstance(editable, list) and name in editable
                                 and (name not in ('cardRecording', 'cardMode') or card_ready)
                                 and (name != 'soothingPlayback' or value in (1, 2)))
            fields[name] = field
    if not values:
        raise ValueError('No supported settings')
    snapshot = {'at': stamp, 'values': values, 'fields': fields}
    if data.get('trackingConfirmation') is True:
        snapshot['trackingConfirmation'] = True
    if data.get('connected') is True and data.get('calibrationAvailable') is True:
        snapshot['calibrationAvailable'] = True
    return snapshot


def valid_setting_request(data):
    if data == {}:
        return True
    required = {'field', 'expected', 'value'}
    if not isinstance(data, dict) or data.keys() not in (required, required | {'disable'}):
        return False
    name = data['field']
    if not isinstance(name, str) or name in READ_ONLY_SETTINGS:
        return False
    if 'disable' in data:
        disable = data['disable']
        prerequisites = {'fenceEnabled', 'sleepDetection', 'covered', 'missing'}
        if (name != 'trackingTarget' or data['value'] == 0 or not isinstance(disable, list)
                or not 1 <= len(disable) <= len(prerequisites)
                or not all(isinstance(item, str) and item in prerequisites for item in disable)
                or len(set(disable)) != len(disable)):
            return False
    if name == 'soothingPlayback':
        before, after = data['expected'], data['value']
        return type(before) is int and before in (1, 2) and type(after) is int and after == 0
    if name == 'fenceRegion':
        before, after = data['expected'], data['value']
        if (setting_field(name, before) is None or setting_field(name, after) is None
                or after['points'] is None or after['enabled'] is not True
                or any(before[key] != after[key] for key in ('sensitivity', 'rotate'))):
            return False
    return (setting_field(name, data['expected']) is not None
            and setting_field(name, data['value']) is not None and data['expected'] != data['value'])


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


def parse_detections(nal):
    """Return the observed baby record and vendor blue outlines from HEVC SEI."""
    if len(nal) < 3 or nal[0] >> 1 & 63 != 39:
        return [], []
    payload = nal[2:].replace(b'\x00\x00\x03', b'\x00\x00')
    boxes, people = [], []
    pos = 0
    while pos < len(payload):
        if payload[pos:] == b'\x80':
            return boxes, people
        fields = []
        for _ in range(2):
            value = 0
            while pos < len(payload) and payload[pos] == 255:
                value += 255
                pos += 1
            if pos >= len(payload):
                return [], []
            fields.append(value + payload[pos])
            pos += 1
        kind, size = fields
        if pos + size > len(payload):
            return [], []
        if kind == 5 and size > 16:
            green, blue = timed_frames.camera_detections(payload[pos + 16:pos + size])
            boxes.extend(green)
            people.extend(blue)
        pos += size
    return [], []


def parse_boxes(nal):
    return parse_detections(nal)[0]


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
    def __init__(self, ffmpeg, encoder='h264_amf'):
        self.ffmpeg = ffmpeg
        self.encoder = encoder
        self.views = timed_frames.Views()
        self.lock = threading.Lock()
        self.stopping = threading.Event()
        self.frame = (0, ([], []))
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
            seen, rectangles = self.frame
            age = now - seen
            if not seen or age >= MAX_AGE:
                return {'online': False, 'boxes': [], 'people': [], 'ttl': 0}
            boxes, people = rectangles
            return {'online': True, 'boxes': boxes, 'people': people, 'ttl': int((MAX_AGE - age) * 1000)}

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
                            self.frame = (time.monotonic(), parse_detections(nal))
                finally:
                    child.terminate()
                    child.wait()
                    child.stdout.close()
                    with self.lock:
                        self.frame = (0, ([], []))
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

    def handle(self):
        try:
            super().handle()
        except ConnectionError:
            # A change of view cancels outstanding fetches and media requests.
            self.close_connection = True

    def deny(self):
        # Closing a socket with unread control bytes can reset the response on Windows.
        size = self.headers.get('Content-Length', '')
        if (self.command == 'POST' and self.path in ('/api/control', '/api/settings', '/api/phone')
                and re.fullmatch('[1-9][0-9]{0,2}', size) and 'Transfer-Encoding' not in self.headers):
            self.rfile.read(int(size))
        self.send_error(403)
        return False

    def parse_request(self):
        if not super().parse_request():
            return False
        port = self.server.server_port
        self.expires = None
        lan = getattr(self.server, 'lan_network', None)
        if lan is not None:
            accepted_hosts = {f'{self.server.server_address[0]}:{port}'}
            name = getattr(self.server, 'lan_hostname', None)
            if name:
                accepted_hosts.add(f'{name}:{port}')
            hosts = self.headers.get_all('Host', [])
            whep = WHEP_PATH.fullmatch(self.path) if getattr(self.server, 'lan_webrtc', False) else None
            media_request = whep is not None and self.command in (
                ('PATCH', 'DELETE') if whep[2] else ('OPTIONS', 'POST'))
            if ((self.command == 'GET' or media_request) and len(hosts) == 1 and hosts[0].lower() in accepted_hosts
                    and ipaddress.IPv4Address(self.client_address[0]) in lan
                    and (self.headers.get('Sec-Fetch-Site') != 'cross-site'
                         or self.headers.get('Sec-Fetch-Mode') == 'navigate')
                    and not any(k.lower().startswith(('cf-', 'x-forwarded-', 'forwarded'))
                                for k in self.headers)):
                return True
            return self.deny()
        access = getattr(self.server, 'access', None)
        if access:
            can_post = (getattr(self.server, 'access_controls', False)
                        and self.command == 'POST' and self.path in ('/api/control', '/api/settings'))
            if (self.headers.get_all('Host') == [REMOTE_HOST] and (self.command == 'GET' or can_post)
                    and (self.headers.get('Sec-Fetch-Site') != 'cross-site'
                         or self.headers.get('Sec-Fetch-Mode') == 'navigate')):
                assertions = self.headers.get_all('Cf-Access-Jwt-Assertion', [])
                self.expires = access.expiry(assertions[0]) if len(assertions) == 1 else 0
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

    def stream_mp4(self, variant, view=None):
        """Fragmented H.264/AAC over HTTP for networks without a WebRTC route."""
        if not self.media_slots.acquire(blocking=False):
            self.send_error(503)
            return
        child = timeline = worker = None
        try:
            if view:
                timeline = self.server.metadata.views.open(view)
                if not timeline:
                    self.send_error(409)
                    return
            metadata = self.server.metadata
            args = timed_frames.command(metadata.ffmpeg, STREAM, variant, metadata.encoder) if view else [
                self.server.metadata.ffmpeg, '-nostdin', '-v', 'error',
                '-rtsp_transport', 'tcp', '-timeout', '12000000',
                '-i', 'rtsp://127.0.0.1:8554/' + variant,
                '-map', '0:v:0', '-map', '0:a:0?', '-c:v', 'copy',
                '-c:a', 'aac', '-b:a', '96k', '-movflags', 'empty_moov+default_base_moof+frag_keyframe',
                '-frag_duration', '250000', '-f', 'mp4', 'pipe:1']
            child = subprocess.Popen(
                args, stdout=subprocess.PIPE, stderr=subprocess.PIPE if timeline else subprocess.DEVNULL,
                creationflags=getattr(subprocess, 'CREATE_NO_WINDOW', 0))
            if timeline:
                worker = threading.Thread(target=timeline.consume, args=(child.stderr,), daemon=True)
                worker.start()
            self.connection.settimeout(12)
            first = child.stdout.read1(65536)
            if self.expires and self.expires <= time.time():
                self.deny()
                return
            if not first:
                self.send_error(503)
                return
            self.send_response(200)
            self.send_header('Content-Type', 'video/mp4')
            self.send_header('Cache-Control', 'private, no-store, no-transform')
            self.send_header('Cross-Origin-Resource-Policy', 'same-origin')
            self.send_header('Accept-Ranges', 'none')
            self.end_headers()
            self.wfile.write(first)
            while chunk := child.stdout.read1(65536):
                if self.expires and self.expires <= time.time():
                    break
                self.wfile.write(chunk)
        except OSError:
            self.close_connection = True
        finally:
            try:
                if timeline:
                    self.server.metadata.views.close(view)
                if child:
                    child.terminate()
                    child.wait()
                    child.stdout.close()
                    if worker:
                        worker.join(timeout=2)
                        child.stderr.close()
            finally:
                self.media_slots.release()

    def live_clip(self, variant):
        if (self.expires or self.headers.get_all('X-Monai-Clip') != ['export']
                or self.headers.get('Sec-Fetch-Site') == 'cross-site'):
            return self.deny()
        ffmpeg = getattr(getattr(self.server, 'metadata', None), 'ffmpeg', None)
        if not ffmpeg:
            return self.send_error(503)
        if not self.media_slots.acquire(blocking=False):
            return self.send_error(503)
        try:
            with tempfile.TemporaryDirectory(prefix='monai-live-clip-') as directory:
                path = Path(directory) / 'clip.mp4'
                result = subprocess.run([
                    ffmpeg, '-nostdin', '-v', 'error',
                    '-rtsp_transport', 'tcp', '-timeout', '12000000',
                    '-i', 'rtsp://127.0.0.1:8554/' + variant,
                    '-map', '0:v:0', '-map', '0:a:0?', '-t', '10',
                    '-c:v', 'copy', '-c:a', 'aac', '-b:a', '96k',
                    '-movflags', '+faststart', '-fs', str(LIVE_CLIP_LIMIT), str(path),
                ], stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, timeout=25,
                    creationflags=getattr(subprocess, 'CREATE_NO_WINDOW', 0))
                if result.returncode or not path.is_file():
                    return self.send_error(503)
                size = path.stat().st_size
                if not 0 < size <= LIVE_CLIP_LIMIT:
                    return self.send_error(503)
                with path.open('rb') as clip:
                    self.send_response(200)
                    self.send_header('Content-Type', 'video/mp4')
                    self.send_header('Content-Length', str(size))
                    self.send_header('Cache-Control', 'private, no-store, no-transform')
                    self.send_header('Cross-Origin-Resource-Policy', 'same-origin')
                    self.end_headers()
                    while data := clip.read(65536):
                        self.wfile.write(data)
        except subprocess.TimeoutExpired:
            self.send_error(504)
        except OSError:
            self.close_connection = True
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
        return ((getattr(self.server, 'local_controls_enabled', False) or getattr(self.server, 'camera_ip', None)) and
                self.headers.get('Host') == f'127.0.0.1:{self.server.server_port}' and
                not any(key.lower().startswith(('cf-', 'x-forwarded-', 'forwarded'))
                        for key in self.headers))

    def control_origin(self):
        if self.expires and getattr(self.server, 'access_controls', False):
            return 'https://' + REMOTE_HOST
        if self.local_controls():
            return f'http://127.0.0.1:{self.server.server_port}'
        return None

    def do_POST(self):
        if self.path == '/api/phone':
            return self.deny()
        if self.path not in ('/api/control', '/api/settings'):
            return self.forward_whep()
        origin = self.control_origin()
        if (not origin or self.headers.get_all('Origin') != [origin] or
                self.headers.get_all('Content-Type') != ['application/json'] or
                self.headers.get_all('X-Monai-Control') != ['local']):
            return self.deny()
        length = self.headers.get('Content-Length', '')
        maximum = 256 if self.path == '/api/settings' else 99
        if (not re.fullmatch('[1-9][0-9]{0,2}', length) or int(length) > maximum
                or len(self.headers.get_all('Content-Length', [])) != 1
                or 'Transfer-Encoding' in self.headers):
            self.send_error(400)
            return
        try:
            action = json.loads(self.rfile.read(int(length)))
        except (ValueError, UnicodeError):
            self.send_error(400)
            return
        if self.expires and self.expires <= time.time():
            return self.send_error(403)
        if self.path == '/api/settings':
            if not valid_setting_request(action):
                return self.send_error(400)
            return self.forward_settings(action)
        directions = ('up', 'right', 'down', 'left')
        if not isinstance(action, str) or action not in (*directions, '2', '4', '8', 'calibrate'):
            self.send_error(400)
            return
        if not self.server.control_lock.acquire(blocking=False):
            self.send_error(409)
            return
        try:
            if self.expires and self.expires <= time.time():
                return self.send_error(403)
            if action in directions:
                path, payload, accepted = '/nudge', {'direction': action}, 204
            elif action == 'calibrate':
                path, payload, accepted = '/calibrate', {'confirmed': True}, 202
            else:
                path, payload, accepted = '/quality', {'clarity': int(action)}, 202
            conn = http.client.HTTPConnection('127.0.0.1', 10001, timeout=8)
            try:
                conn.request('POST', path, json.dumps(payload).encode(), {
                    'Content-Type': 'application/json', 'X-Monai-Control': 'desktop',
                })
                upstream = conn.getresponse().status
            finally:
                conn.close()
            if self.expires and self.expires <= time.time():
                return self.send_error(403)
            status = upstream if upstream in (accepted, 409, 503) else 502
            self.send_response(status)
            self.send_header('Cache-Control', 'no-store')
            self.end_headers()
        except (OSError, http.client.HTTPException):
            self.send_error(403 if self.expires and self.expires <= time.time() else 502)
        finally:
            self.server.control_lock.release()

    def forward_settings(self, edit=None):
        if self.expires and self.expires <= time.time():
            return self.send_error(403)
        locked = edit is not None
        if locked and not self.server.control_lock.acquire(blocking=False):
            return self.send_error(409)
        conn = http.client.HTTPConnection('127.0.0.1', 10001, timeout=9 if locked else 2)
        try:
            if locked:
                if self.expires and self.expires <= time.time():
                    return self.send_error(403)
                conn.request('POST', '/settings', json.dumps(edit).encode(), {
                    'Content-Type': 'application/json', 'X-Monai-Control': 'desktop',
                })
            else:
                conn.request('GET', '/settings')
            upstream = conn.getresponse()
            if self.expires and self.expires <= time.time():
                return self.send_error(403)
            if upstream.status != 200:
                if not locked:
                    self.send_response(204)
                    self.send_header('Cache-Control', 'no-store')
                    self.end_headers()
                    return
                return self.send_error(upstream.status if upstream.status in (400, 409, 503, 504) else 502)
            data = upstream.read(4097)
            if len(data) > 4096:
                raise ValueError('Settings reply too large')
            snapshot = filter_snapshot(data)
            if edit and snapshot['values'].get(edit['field']) != edit['value']:
                raise ValueError('Camera readback did not confirm the setting')
            if edit and any(snapshot['values'].get(name) is not False for name in edit.get('disable', ())):
                raise ValueError('Camera readback did not confirm the tracking prerequisites')
            body = json.dumps(snapshot).encode()
            if self.expires and self.expires <= time.time():
                return self.send_error(403)
            self.send_response(200)
            self.send_header('Content-Type', 'application/json')
            self.send_header('Cache-Control', 'no-store')
            self.send_header('Content-Length', str(len(body)))
            self.end_headers()
            self.wfile.write(body)
        except (http.client.HTTPException, OSError, ValueError):
            self.send_error(403 if self.expires and self.expires <= time.time() else 502)
        finally:
            conn.close()
            if locked:
                self.server.control_lock.release()

    def read_requested_quality(self):
        """Return the bridge's requested source quality, independent of display size."""
        conn = http.client.HTTPConnection('127.0.0.1', 10001, timeout=2)
        try:
            conn.request('GET', '/quality')
            up = conn.getresponse()
            if up.status == 200:
                data = up.read(257)
                report = json.loads(data) if len(data) <= 256 else None
                value = report.get('requestedClarity') if isinstance(report, dict) else None
                if type(value) is int and value in (2, 4, 8):
                    return value
        except (http.client.HTTPException, OSError, ValueError):
            pass
        finally:
            conn.close()
        return None

    def read_recording_calendar(self, query):
        month = RECORDING_MONTH.fullmatch(query)
        day = RECORDING_DAY.fullmatch(query)
        try:
            date = dt.date.fromisoformat(day[1]) if day else None
        except ValueError:
            return self.send_error(400)
        if not date and (not month or int(month[1]) == 0):
            return self.send_error(400)
        conn = http.client.HTTPConnection('127.0.0.1', 10001, timeout=9)
        try:
            conn.request('GET', '/recordings?' + query, headers={'X-Monai-Control': 'desktop'})
            reply = conn.getresponse()
            if self.expires and self.expires <= time.time():
                return self.deny()
            if reply.status != 200:
                return self.send_error(reply.status if reply.status in (409, 503, 504) else 502)
            limit = 512 << 10 if date else 512
            payload = reply.read(limit + 1)
            if self.expires and self.expires <= time.time():
                return self.deny()
            if len(payload) > limit:
                return self.send_error(502)
            data = json.loads(payload)
            if not isinstance(data, dict):
                return self.send_error(502)
            if date:
                clips = data.get('clips')
                midnight = (date - dt.date(1970, 1, 1)).days * 86400
                if (data.get('day') != day[1] or not isinstance(clips, list) or len(clips) > MAX_RECORDING_CLIPS
                        or any(not isinstance(clip, dict) or type(clip.get('start')) is not int
                               or type(clip.get('end')) is not int
                               or not midnight - 86400 <= clip['start'] <= clip['end'] < midnight + 172800
                               for clip in clips)):
                    return self.send_error(502)
                result = {'day': day[1], 'clips': [{'start': clip['start'], 'end': clip['end']} for clip in clips]}
            else:
                days = data.get('days')
                end = calendar.monthrange(int(month[1]), int(month[2]))[1]
                if (not isinstance(days, list) or len(days) > end
                        or any(type(day) is not int or day < 1 or day > end for day in days)
                        or days != sorted(set(days)) or data.get('month') != query[6:]):
                    return self.send_error(502)
                result = {'month': data['month'], 'days': days}
            body = json.dumps(result).encode()
            self.send_response(200)
            self.send_header('Content-Type', 'application/json')
            self.send_header('Cache-Control', 'no-store')
            self.send_header('Content-Length', str(len(body)))
            self.end_headers()
            self.wfile.write(body)
        except TimeoutError:
            self.send_error(504)
        except (OSError, http.client.HTTPException, ValueError):
            self.send_error(502)
        finally:
            conn.close()

    def do_GET(self):
        path, _, query = self.path.partition('?')
        frames = FRAME_ROUTE.fullmatch(self.path)
        clip = LIVE_CLIP_PATH.fullmatch(self.path)
        stream = LIVE_MP4_PATH.fullmatch(path)
        lan_view = getattr(self.server, 'lan_network', None) is not None
        lan_webrtc = lan_view and getattr(self.server, 'lan_webrtc', False)
        if self.expires or lan_view:
            if path in ('/', '/index.html'):
                path = '/camera.html'
            if (not frames and not clip and not stream and path not in VIEWER_PATHS
                    and not (path == '/api/detections' and lan_webrtc)
                    and not (path in ('/api/settings', '/api/quality', '/api/recordings') and self.control_origin())):
                self.send_error(404)
                return
        if clip:
            return self.live_clip(clip[1])
        if stream:
            if not query:
                return self.stream_mp4(stream[1])
            view = re.fullmatch(r'view=([a-f0-9]{32})', query)
            if not view:
                self.send_error(400)
                return
            return self.stream_mp4(stream[1], view[1])
        if frames:
            timeline = self.server.metadata.views.get(frames[1])
            if not timeline:
                self.send_error(404)
                return
            selected, latest = timeline.window(int(frames[2]))
            body = json.dumps({'frames': selected, 'latest': latest}, separators=(',', ':')).encode()
            mime = 'application/json'
        elif path == '/api/stream-state':
            ready = camera_ready()
            state = {'ready': ready}
            check_1080p = getattr(self.server, 'check_1080p', None)
            if ready and check_1080p and self.headers.get_all('X-Monai-Playback-Capabilities') == ['1']:
                available = check_1080p()
                if type(available) is bool:
                    state['playback1080p'] = available
            body = json.dumps(state).encode()
            mime = 'application/json'
        elif path == '/api/quality':
            if not self.control_origin():
                self.send_error(403)
                return
            clarity = self.read_requested_quality()
            if self.expires and self.expires <= time.time():
                return self.deny()
            if clarity is None:
                self.send_error(503)
                return
            body = json.dumps({'requestedClarity': clarity}).encode()
            mime = 'application/json'
        elif path == '/api/settings':
            return self.forward_settings()
        elif path == '/api/recordings':
            if not self.control_origin():
                return self.deny()
            return self.read_recording_calendar(query)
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
                if name == 'camera.html' and getattr(self.server, 'metadata', None):
                    features = b'data-timed ' if self.expires else b'data-timed data-live-clip '
                    check_1080p = getattr(self.server, 'check_1080p', None)
                    if check_1080p and check_1080p():
                        features += b'data-1080p '
                    body = body.replace(b'<html lang="en" ', b'<html lang="en" ' + features)
                if self.control_origin():
                    body = body.replace(b'data-local-gateway>', b'data-local-gateway data-controls>')
                if self.expires or (lan_view and not lan_webrtc):
                    body = body.replace(b'data-local-gateway', b'data-local-gateway data-buffered-only', 1)
                if lan_view:
                    lan_attrs = b'data-local-gateway data-lan-view'
                    if getattr(self.server, 'lan_standalone', False):
                        lan_attrs += b' data-lan-standalone'
                    body = body.replace(b'data-local-gateway', lan_attrs, 1)
        if self.expires and self.expires <= time.time():
            return self.deny()
        self.send_response(200)
        self.send_header('Content-Type', mime)
        self.send_header('Cache-Control', 'no-store')
        self.send_header('X-Frame-Options', 'DENY')
        self.send_header('Content-Length', str(len(body)))
        self.end_headers()
        self.wfile.write(body)


def advertise_lan_view(address, port, hostname):
    from zeroconf import IPVersion, ServiceInfo, Zeroconf

    service_type = '_http._tcp.local.'
    descriptor = ServiceInfo(
        service_type, f'Monai Camera Viewer.{service_type}',
        parsed_addresses=[address], port=port, server=hostname + '.',
        properties={'path': '/camera.html'},
    )
    publisher = Zeroconf(interfaces=[address], ip_version=IPVersion.V4Only)
    try:
        publisher.register_service(descriptor)
    except Exception:
        publisher.close()
        raise
    return publisher


def main(argv=None, *, poll_lan_address=None):
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--port', type=int, default=8765)
    parser.add_argument('--access-team')
    parser.add_argument('--access-audience')
    parser.add_argument('--access-controls', action='store_true')
    parser.add_argument('--camera-ip', type=ipaddress.IPv4Address,
                        help='Enable direct loopback-only camera controls for this LAN address')
    parser.add_argument('--local-controls', action='store_true',
                        help='Enable direct loopback-only controls for the running local bridge')
    parser.add_argument('--binary', type=Path, default=WEB.parent / 'bridge/tuya-ipc-terminal/tuya-ipc-terminal.exe')
    parser.add_argument('--lan-address', type=ipaddress.IPv4Address)
    parser.add_argument('--lan-network', type=ipaddress.IPv4Network)
    parser.add_argument('--lan-hostname', type=str.lower)
    parser.add_argument('--lan-advertise', action='store_true')
    parser.add_argument('--lan-webrtc', action='store_true')
    parser.add_argument('--lan-standalone', action='store_true',
                        help='Use local-only navigation for a LAN viewer without a configured remote portal')
    parser.add_argument('--timed-encoder', choices=('h264_amf', 'libx264'), default='h264_amf',
                        help='Encoder for synchronized buffered playback and detection overlays')
    args = parser.parse_args(argv)
    local_controls = args.local_controls or args.camera_ip is not None
    if args.camera_ip is not None and not args.camera_ip.is_private:
        parser.error('Controls require a private camera address.')
    if local_controls and (args.access_team is not None or args.access_audience is not None):
        parser.error('Local controls require the loopback viewer.')
    if args.access_controls and not (args.access_team and args.access_audience):
        parser.error('Remote controls require a Cloudflare Access application.')
    if args.lan_advertise and not (args.lan_hostname and args.lan_hostname.endswith('.local')):
        parser.error('LAN advertisement requires an explicit .local hostname.')
    if args.lan_webrtc and args.lan_address is None:
        parser.error('LAN WebRTC requires a dedicated LAN viewer.')
    if args.lan_standalone and args.lan_address is None:
        parser.error('Standalone LAN navigation requires a dedicated LAN viewer.')
    if args.lan_hostname is not None and not LAN_HOSTNAME.fullmatch(args.lan_hostname):
        parser.error('LAN hostname must be a single computer name, .local name, or .home.arpa name.')
    if args.lan_address is not None or args.lan_network is not None or args.lan_hostname is not None:
        if (args.lan_address is None or args.lan_network is None
                or not any(args.lan_network.subnet_of(block) for block in LAN_RANGES)
                or args.lan_address not in args.lan_network
                or args.access_team is not None or args.access_audience is not None
                or local_controls):
            parser.error('LAN viewing requires a private IPv4 address and its subnet, without controls or Access options.')
    bind = str(args.lan_address) if args.lan_address is not None else '127.0.0.1'
    with ThreadingHTTPServer((bind, args.port), Portal) as server:
        server.lan_network = args.lan_network
        server.lan_hostname = args.lan_hostname
        server.lan_webrtc = args.lan_webrtc
        server.lan_standalone = args.lan_standalone
        if args.access_team is not None or args.access_audience is not None:
            if not args.access_team or not args.access_audience:
                parser.error('Use both Access arguments on a separate viewer without controls.')
            server.access = Access(args.access_team, args.access_audience)
            server.access_controls = args.access_controls
            if args.access_controls:
                server.control_lock = threading.Lock()
        if local_controls:
            server.local_controls_enabled = True
            server.control_lock = threading.Lock()
        server.metadata = Metadata(find_media_tool('ffmpeg'), args.timed_encoder)
        server.check_1080p = has_1080p_relay
        print(f'http://{bind}:{server.server_port}/camera.html', flush=True)
        publisher = None
        try:
            if args.lan_advertise:
                try:
                    publisher = advertise_lan_view(bind, server.server_port, args.lan_hostname)
                except Exception as exc:
                    print(f'LAN discovery is unavailable ({type(exc).__name__}); the IP address still works.', flush=True)
            if poll_lan_address is None:
                server.serve_forever()
            else:
                server.timeout = 1
                while True:
                    server.handle_request()
                    address = poll_lan_address()
                    if address is not None and address != args.lan_address and address in args.lan_network:
                        return address
        except KeyboardInterrupt:
            pass
        finally:
            if publisher:
                publisher.close()
            server.metadata.close()


if __name__ == '__main__':
    main()
