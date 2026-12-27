import http.client
import threading
import time
import unittest
from unittest.mock import Mock

from web_portal import Access, Portal, REMOTE_HOST, ThreadingHTTPServer

try:
    import jwt
    from cryptography.hazmat.primitives.asymmetric import rsa
except ImportError:
    jwt = None


class OriginTests(unittest.TestCase):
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
                server.access = Mock()
                server.access.expiry.return_value = 0
                self.assertEqual(request('/', Host=REMOTE_HOST)[0], 403)
                server.access.expiry.return_value = time.time() + 30
                self.assertEqual(request('/')[0], 403)
                code, source = request('/', Host=REMOTE_HOST)
                self.assertEqual(code, 200)
                self.assertIn(b'data-local-gateway data-buffered-only>', source)
                self.assertNotIn(b'data-local-gateway data-controls>', source)
                for path in ('/api/detections', '/api/settings', '/qrcode.png', '/live/other.mp4'):
                    self.assertEqual(request(path, Host=REMOTE_HOST)[0], 404)
                self.assertEqual(request('/api/control', 'POST', Host=REMOTE_HOST)[0], 403)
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
