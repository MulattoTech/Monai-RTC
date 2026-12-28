import http.client
import ipaddress
from pathlib import Path
import subprocess
import threading
import time
from types import SimpleNamespace
import unittest
from unittest.mock import Mock, patch

from web_portal import Access, Portal, REMOTE_HOST, ThreadingHTTPServer

try:
    import jwt
    from cryptography.hazmat.primitives.asymmetric import rsa
except ImportError:
    jwt = None


class OriginTests(unittest.TestCase):
    def test_live_clip_export_is_local_and_bounded(self):
        class ClipPortal(Portal):
            media_slots = threading.BoundedSemaphore(1)

        with ThreadingHTTPServer(('127.0.0.1', 0), ClipPortal) as server:
            server.access = Mock()
            server.access.expiry.side_effect = lambda token: time.time() + 60 if token == 'approved' else 0
            server.metadata = SimpleNamespace(ffmpeg='fixture')
            threading.Thread(target=server.serve_forever, daemon=True).start()
            path = '/clip/MonaiBabyCamera480.mp4'
            auth = {'Cf-Access-Jwt-Assertion': 'approved', 'X-Monai-Clip': 'export'}
            outputs = []

            def fetch(target=path, **headers):
                client = http.client.HTTPConnection('127.0.0.1', server.server_port, timeout=3)
                try:
                    client.request('GET', target, headers=headers)
                    response = client.getresponse()
                    return response.status, response.getheader('Cache-Control'), response.read()
                finally:
                    client.close()

            def record(args, **kwargs):
                self.assertIn('rtsp://127.0.0.1:8554/MonaiBabyCamera480', args)
                self.assertEqual(args[args.index('-t') + 1], '10')
                self.assertEqual(kwargs['timeout'], 25)
                output = Path(args[-1])
                outputs.append(output)
                output.write_bytes(b'generated clip')
                return subprocess.CompletedProcess(args, 0)

            try:
                with patch('web_portal.subprocess.run', side_effect=record) as run:
                    self.assertEqual(fetch(Host=REMOTE_HOST, **{'X-Monai-Clip': 'export'})[0], 403)
                    self.assertEqual(fetch(Host=REMOTE_HOST, **auth)[0], 403)
                    server.access = None
                    self.assertEqual(fetch()[0], 403)
                    self.assertEqual(fetch(**{'X-Monai-Clip': 'export', 'Sec-Fetch-Site': 'cross-site'})[0], 403)
                    self.assertEqual(fetch('/clip/other.mp4', **{'X-Monai-Clip': 'export'})[0], 404)
                    run.assert_not_called()
                    with ClipPortal.media_slots:
                        self.assertEqual(fetch(**{'X-Monai-Clip': 'export'})[0], 503)
                    run.assert_not_called()
                    for lan in (None, ipaddress.IPv4Network('127.0.0.0/8')):
                        server.lan_network = lan
                        with self.subTest(lan=lan):
                            self.assertEqual(fetch(**{'X-Monai-Clip': 'export'}),
                                             (200, 'private, no-store, no-transform', b'generated clip'))
                            self.assertTrue(ClipPortal.media_slots.acquire(timeout=1))
                            try:
                                self.assertFalse(outputs[-1].exists())
                            finally:
                                ClipPortal.media_slots.release()
            finally:
                server.shutdown()

    def test_expired_stream_stops_sending_and_releases_the_media_slot(self):
        class OneStreamPortal(Portal):
            media_slots = threading.BoundedSemaphore(1)

        with ThreadingHTTPServer(('127.0.0.1', 0), OneStreamPortal) as server:
            server.access = Mock()
            server.access.expiry.return_value = 150
            server.metadata = SimpleNamespace(ffmpeg='fixture')
            threading.Thread(target=server.serve_forever, daemon=True).start()
            path = '/live/MonaiBabyCameraBrowser.mp4'
            headers = {'Host': REMOTE_HOST, 'Cf-Access-Jwt-Assertion': 'fixture'}
            clock = Mock()

            def read(expire_when):
                # Fast-forward independently of the OS and the test runner.
                now = 100
                clock.time.side_effect = lambda: now
                fragments = iter([b'first fragment', b'after expiry'])
                reads = 0

                def next_fragment(_):
                    nonlocal now, reads
                    reads += 1
                    if reads == expire_when:
                        now = 150
                    return next(fragments, b'')

                child = Mock()
                closed = threading.Event()
                child.stdout.read1.side_effect = next_fragment
                child.stdout.close.side_effect = closed.set
                with patch('web_portal.subprocess.Popen', return_value=child):
                    client = http.client.HTTPConnection('127.0.0.1', server.server_port, timeout=3)
                    try:
                        client.request('GET', path, headers=headers)
                        response = client.getresponse()
                        result = response.status, response.read()
                    finally:
                        client.close()
                    self.assertTrue(closed.wait(timeout=2), 'Media worker did not close its output')
                    self.assertTrue(OneStreamPortal.media_slots.acquire(timeout=2), 'Media slot was not released')
                    OneStreamPortal.media_slots.release()
                    child.terminate.assert_called_once()
                    child.wait.assert_called_once()
                    child.stdout.close.assert_called_once()
                return result

            try:
                with patch('web_portal.time', clock):
                    self.assertEqual(read(2), (200, b'first fragment'))
                    status, body = read(1)
                    self.assertEqual(status, 403)
                    self.assertNotIn(b'first fragment', body)
            finally:
                server.shutdown()

    def test_gateway_separation(self):
        with ThreadingHTTPServer(('127.0.0.1', 0), Portal) as server:
            threading.Thread(target=server.serve_forever, daemon=True).start()

            def request(path, method='GET', **headers):
                client = http.client.HTTPConnection('127.0.0.1', server.server_port, timeout=3)
                try:
                    client.request(method, path, headers=headers)
                    response = client.getresponse()
                    return response.status, response.read()
                finally:
                    client.close()

            try:
                self.assertEqual(request('/', Host=REMOTE_HOST)[0], 403)
                self.assertEqual(request('/', **{'CF-Ray': 'test'})[0], 403)
                self.assertEqual(request('/live/other.mp4')[0], 404)
                server.local_controls_enabled = True
                code, source = request('/camera.html')
                self.assertEqual(code, 200)
                self.assertIn(b'data-local-gateway data-controls>', source)
                code, source = request('/camera.html', Host=f'localhost:{server.server_port}')
                self.assertEqual(code, 200)
                self.assertNotIn(b'data-controls>', source)
                self.assertEqual(request('/api/settings', 'POST', Host=f'localhost:{server.server_port}')[0], 403)
                server.local_controls_enabled = False
                server.access = Mock()
                server.access.expiry.return_value = 0
                self.assertEqual(request('/', Host=REMOTE_HOST)[0], 403)
                server.access.expiry.return_value = time.time() + 30
                self.assertEqual(request('/')[0], 403)
                code, source = request('/', Host=REMOTE_HOST, **{'Cf-Access-Jwt-Assertion': 'fixture'})
                self.assertEqual(code, 200)
                self.assertIn(b'data-local-gateway data-buffered-only>', source)
                self.assertNotIn(b'data-local-gateway data-controls>', source)
                for path in ('/api/detections', '/api/settings', '/api/quality', '/qrcode.png', '/live/other.mp4'):
                    self.assertEqual(request(path, Host=REMOTE_HOST, **{'Cf-Access-Jwt-Assertion': 'fixture'})[0], 404)
                self.assertEqual(request('/api/control', 'POST', Host=REMOTE_HOST)[0], 403)
            finally:
                server.shutdown()

    def test_lan_view_is_read_only_and_rejects_proxy_and_foreign_origin(self):
        with ThreadingHTTPServer(('127.0.0.1', 0), Portal) as server:
            server.lan_network = ipaddress.IPv4Network('127.0.0.0/8')
            server.lan_hostname = 'monai-camera.local'
            threading.Thread(target=server.serve_forever, daemon=True).start()

            def request(path='/', method='GET', **headers):
                client = http.client.HTTPConnection('127.0.0.1', server.server_port, timeout=3)
                try:
                    client.request(method, path, headers=headers)
                    response = client.getresponse()
                    return response.status, response.read()
                finally:
                    client.close()

            try:
                status, body = request()
                self.assertEqual(status, 200)
                self.assertIn(b'data-lan-view', body)
                self.assertNotIn(b'data-controls', next(line for line in body.splitlines() if line.startswith(b'<html ')))
                self.assertEqual(request('/api/settings')[0], 404)
                self.assertEqual(request('/api/recordings?month=2026-12')[0], 404)
                self.assertEqual(request('/api/quality')[0], 404)
                self.assertEqual(request('/api/detections')[0], 404)
                self.assertEqual(request('/api/control', 'POST')[0], 403)
                self.assertEqual(request('/api/settings', 'POST')[0], 403)
                self.assertEqual(request('/MonaiBabyCameraBrowser/whep', 'OPTIONS')[0], 403)
                self.assertEqual(request(Host=f'MONAI-CAMERA.local:{server.server_port}')[0], 200)
                self.assertEqual(request(Host=f'monai-camera.local:{server.server_port}', Forwarded='for=127.0.0.1')[0], 403)
                self.assertEqual(request(Host=f'other.local:{server.server_port}')[0], 403)
                self.assertEqual(request(Host=REMOTE_HOST)[0], 403)
                self.assertEqual(request(Forwarded='for=127.0.0.1')[0], 403)
                self.assertEqual(request(**{'Sec-Fetch-Site': 'cross-site'})[0], 403)
                server.lan_webrtc = True
                server.metadata = SimpleNamespace(read=lambda: {'online': False, 'boxes': []})
                status, body = request()
                self.assertEqual(status, 200)
                html = next(line for line in body.splitlines() if line.startswith(b'<html '))
                self.assertIn(b'data-lan-view', html)
                self.assertNotIn(b'data-buffered-only', html)
                self.assertNotIn(b'data-controls', html)
                self.assertEqual(request('/api/detections')[0], 200)
                self.assertEqual(request('/api/settings', 'POST')[0], 403)
                self.assertEqual(request('/api/control', 'POST')[0], 403)
                self.assertEqual(request('/OtherCamera/whep', 'POST')[0], 403)
                self.assertEqual(request('/MonaiBabyCameraBrowser/whep', 'POST', Origin='https://foreign.invalid')[0], 403)
                server.lan_hostname = 'monai-camera.home.arpa'
                home = {'Host': f'monai-camera.home.arpa:{server.server_port}'}
                self.assertEqual(request(**home)[0], 200)
                self.assertEqual(request('/api/control', 'POST', **home)[0], 403)
                self.assertEqual(request(Host=f'other.home.arpa:{server.server_port}')[0], 403)
                server.lan_network = ipaddress.IPv4Network('192.168.1.0/24')
                self.assertEqual(request(**home)[0], 403)
            finally:
                server.shutdown()

    def test_remote_controls_require_opt_in_assertion_and_same_origin(self):
        connection = http.client.HTTPConnection
        with ThreadingHTTPServer(('127.0.0.1', 0), Portal) as server:
            server.access = Mock()
            server.access.expiry.side_effect = lambda value: time.time() + 60 if value == 'approved' else 0
            server.control_lock = threading.Lock()
            threading.Thread(target=server.serve_forever, daemon=True).start()
            auth = {'Cf-Access-Jwt-Assertion': 'approved'}
            headers = {'Host': REMOTE_HOST, 'Content-Type': 'application/json',
                       'Origin': 'https://' + REMOTE_HOST, 'X-Monai-Control': 'local'}

            def send(action='left', **extra):
                client = connection('127.0.0.1', server.server_port, timeout=3)
                try:
                    client.request('POST', '/api/control', f'"{action}"', headers | extra)
                    return client.getresponse().status
                finally:
                    client.close()

            try:
                with patch('web_portal.http.client.HTTPConnection') as bridge:
                    self.assertEqual(send(**auth), 403)
                    server.access_controls = True
                    self.assertEqual(send(), 403)
                    self.assertEqual(send(**{'Cf-Access-Jwt-Assertion': 'expired'}), 403)
                    self.assertEqual(send(**auth, Origin='https://other.invalid'), 403)
                    self.assertEqual(send(**auth, **{'Sec-Fetch-Site': 'cross-site'}), 403)
                    bridge.assert_not_called()
                    bridge.return_value.getresponse.return_value.status = 204
                    self.assertEqual(send(**auth), 204)
                    self.assertEqual(bridge.return_value.request.call_args.args[1], '/nudge')
                    self.assertNotIn('Cf-Access-Jwt-Assertion', bridge.return_value.request.call_args.args[3])
                    self.assertEqual(send('calibrate'), 403)
                    bridge.return_value.getresponse.return_value.status = 202
                    self.assertEqual(send('calibrate', **auth), 202)
                    self.assertEqual(bridge.return_value.request.call_args.args[1:3],
                                     ('/calibrate', b'{"confirmed": true}'))
            finally:
                server.shutdown()

    def test_recording_calendar_requires_origin_authorization_and_filters_reply(self):
        connection = http.client.HTTPConnection
        with ThreadingHTTPServer(('127.0.0.1', 0), Portal) as server:
            server.access = Mock()
            server.access.expiry.side_effect = lambda value: time.time() + 30 if value == 'fixture' else 0
            threading.Thread(target=server.serve_forever, daemon=True).start()
            path = '/api/recordings?month=2026-02'

            def fetch(target, authorized=True):
                headers = {'Host': REMOTE_HOST}
                if authorized:
                    headers['Cf-Access-Jwt-Assertion'] = 'fixture'
                client = connection('127.0.0.1', server.server_port, timeout=3)
                try:
                    client.request('GET', target, headers=headers)
                    reply = client.getresponse()
                    return reply.status, reply.read()
                finally:
                    client.close()

            try:
                with patch('web_portal.http.client.HTTPConnection') as bridge:
                    self.assertEqual(fetch(path, authorized=False)[0], 403)
                    self.assertEqual(fetch(path)[0], 404)
                    server.access_controls = True
                    self.assertEqual(fetch(path + '&extra=1')[0], 400)
                    bridge.assert_not_called()
                    backend = bridge.return_value.getresponse.return_value
                    backend.status = 200
                    backend.read.return_value = b'{"month":"2026-02","days":[1,28],"private":"discard"}'
                    code, body = fetch(path)
                    self.assertEqual(code, 200)
                    self.assertEqual(body, b'{"month": "2026-02", "days": [1, 28]}')
                    bridge.return_value.request.assert_called_once_with(
                        'GET', '/recordings?month=2026-02', headers={'X-Monai-Control': 'desktop'})
                    backend.read.return_value = b'{"month":"2026-02","days":[1,29]}'
                    self.assertEqual(fetch(path)[0], 502)
                    day_path = '/api/recordings?day=2026-02-01'
                    self.assertEqual(fetch(day_path, authorized=False)[0], 403)
                    self.assertEqual(fetch('/api/recordings?day=2026-02-29')[0], 400)
                    backend.read.return_value = (
                        b'{"day":"2026-02-01","clips":[{"start":1769904000,"end":1769904030,"private":"omit"}]}'
                    )
                    self.assertEqual(fetch(day_path), (200, b'{"day": "2026-02-01", "clips": [{"start": 1769904000, "end": 1769904030}]}'))
                    backend.read.return_value = b'{"day":"2026-02-01","clips":[{"start":1769904030,"end":1769904000}]}'
                    self.assertEqual(fetch(day_path)[0], 502)
                    backend.status = 503
                    backend.read.reset_mock()
                    self.assertEqual(fetch(day_path)[0], 503)
                    backend.read.assert_not_called()
                    backend.status = 504
                    self.assertEqual(fetch(day_path)[0], 504)
                    bridge.return_value.getresponse.side_effect = TimeoutError
                    self.assertEqual(fetch(path)[0], 504)
            finally:
                server.shutdown()

    def test_expired_access_readback_does_not_return_camera_state(self):
        connection = http.client.HTTPConnection
        with ThreadingHTTPServer(('127.0.0.1', 0), Portal) as server:
            server.access = Mock()
            server.access.expiry.return_value = 150
            server.access_controls = True
            threading.Thread(target=server.serve_forever, daemon=True).start()
            headers = {'Host': REMOTE_HOST, 'Cf-Access-Jwt-Assertion': 'fixture'}
            clock = Mock()

            def fetch(path):
                client = connection('127.0.0.1', server.server_port, timeout=3)
                try:
                    client.request('GET', path, headers=headers)
                    reply = client.getresponse()
                    return reply.status, reply.read()
                finally:
                    client.close()

            fixtures = {
                '/api/settings': (b'{"at":"2026-01-01T00:00:00Z","values":{"indicator":true}}', b'indicator'),
                '/api/quality': (b'{"requestedClarity":4}', b'requestedClarity'),
            }
            try:
                with patch('web_portal.time', clock), patch('web_portal.http.client.HTTPConnection') as bridge:
                    backend = bridge.return_value.getresponse.return_value
                    backend.status = 200
                    for path, (payload, private_field) in fixtures.items():
                        with self.subTest(path=path):
                            clock.time.return_value = 100
                            backend.read.side_effect = None
                            backend.read.return_value = payload
                            status, body = fetch(path)
                            self.assertEqual(status, 200)
                            self.assertIn(private_field, body)

                            def delayed_read(_):
                                clock.time.return_value = 150
                                return payload

                            backend.read.side_effect = delayed_read
                            status, body = fetch(path)
                            self.assertEqual(status, 403)
                            self.assertNotIn(private_field, body)

                    timeline = Mock()
                    server.metadata = SimpleNamespace(views=SimpleNamespace(get=lambda view: timeline))
                    frames_path = '/api/frames/' + '1' * 32 + '?at=0'
                    clock.time.return_value = 100
                    timeline.window.return_value = ([[0, [[10, 20, 30, 40]]]], 0)
                    status, body = fetch(frames_path)
                    self.assertEqual(status, 200)
                    self.assertIn(b'"frames"', body)

                    def delayed_frames(_):
                        clock.time.return_value = 150
                        return timeline.window.return_value

                    timeline.window.side_effect = delayed_frames
                    status, body = fetch(frames_path)
                    self.assertEqual(status, 403)
                    self.assertNotIn(b'"frames"', body)
            finally:
                server.shutdown()

    def test_remote_command_response_requires_current_access_session(self):
        connection = http.client.HTTPConnection
        with ThreadingHTTPServer(('127.0.0.1', 0), Portal) as server:
            server.access = Mock()
            server.access.expiry.return_value = 150
            server.access_controls = True
            server.control_lock = threading.Lock()
            threading.Thread(target=server.serve_forever, daemon=True).start()
            headers = {'Host': REMOTE_HOST, 'Cf-Access-Jwt-Assertion': 'fixture',
                       'Origin': 'https://' + REMOTE_HOST, 'X-Monai-Control': 'local',
                       'Content-Type': 'application/json'}
            clock = Mock()

            def send(path, data):
                client = connection('127.0.0.1', server.server_port, timeout=3)
                try:
                    client.request('POST', path, data, headers)
                    reply = client.getresponse()
                    return reply.status, reply.read()
                finally:
                    client.close()

            try:
                with patch('web_portal.time', clock), patch('web_portal.http.client.HTTPConnection') as bridge:
                    backend = bridge.return_value.getresponse.return_value
                    backend.status = 200
                    settings = b'{"at":"2026-01-01T00:00:00Z","values":{"indicator":true}}'
                    edit = '{"field":"indicator","expected":false,"value":true}'

                    def delayed_read(_):
                        clock.time.return_value = 150
                        return settings

                    for data in (edit, '{}'):
                        clock.time.return_value = 100
                        backend.read.side_effect = delayed_read
                        sends_before = bridge.return_value.request.call_count
                        status, body = send('/api/settings', data)
                        self.assertEqual(status, 403)
                        self.assertNotIn(b'indicator', body)
                        self.assertEqual(send('/api/settings', data)[0], 403)
                        self.assertEqual(bridge.return_value.request.call_count, sends_before + 1)

                    backend.status = 204

                    def delayed_ack():
                        clock.time.return_value = 150
                        return backend

                    clock.time.return_value = 100
                    bridge.return_value.getresponse.side_effect = delayed_ack
                    sends_before = bridge.return_value.request.call_count
                    self.assertEqual(send('/api/control', '"left"')[0], 403)
                    self.assertEqual(bridge.return_value.request.call_count, sends_before + 1)

                    clock.time.return_value = 100
                    bridge.return_value.getresponse.side_effect = None
                    backend.status = 200
                    backend.read.side_effect = None
                    backend.read.return_value = settings
                    status, body = send('/api/settings', '{}')
                    self.assertEqual(status, 200)
                    self.assertIn(b'indicator', body)
            finally:
                server.shutdown()

    @unittest.skipUnless(jwt, 'Install optional Access requirements')
    def test_signed_access_assertions(self):
        access = Access('example', 'a' * 64)
        key = rsa.generate_private_key(public_exponent=65537, key_size=2048)
        access.keys = Mock()
        access.keys.get_signing_key_from_jwt.return_value.key = key.public_key()
        now = int(time.time())
        claims = dict(iss=access.issuer, aud=[access.audience], iat=now, exp=now + 60,
                      email='viewer@example.org', sub='viewer')

        def signed(**change):
            return jwt.encode(claims | change, key, algorithm='RS256')

        self.assertEqual(access.expiry(signed()), now + 60)
        for token in (None, 'invalid', signed(exp=now-60), signed(iss='https://example.org'),
                      signed(aud=['other']), signed(email='')):
            self.assertEqual(access.expiry(token), 0)
