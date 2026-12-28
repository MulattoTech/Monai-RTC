import http.client
import json
import threading
import unittest
from unittest.mock import Mock

from phone_console import Companion, PhoneError, Screen, foreground, positions, switch_state
from web_portal import Portal, ThreadingHTTPServer


class PhoneBoundaries(unittest.TestCase):
    def test_receipt_and_exact_choices(self):
        phone = Mock(transport='usb1')
        phone.operate.return_value = {'target': 'off'}
        companion = Companion(lambda: phone)
        read = companion.handle({'group': 'tracking'})
        request = dict(group='tracking', field='target', value='all', receipt=read['receipt'])
        for bad in (dict(request, value=True), dict(request, value='unknown'),
                    dict(request, field='volume'), dict(request, tap=[3, 17]),
                    dict(request, field=['target']), dict(request, group='shell')):
            with self.assertRaises(PhoneError):
                companion.handle(bad)
        self.assertEqual(phone.operate.call_count, 1)
        phone.operate.return_value = {'target':'all'}
        self.assertEqual(companion.handle(request)['values'], {'target':'all'})
        phone.operate.assert_called_with('tracking', ({'target':'off'}, 'target', 'all'))
        with self.assertRaises(PhoneError):
            companion.handle(request)
        fresh = companion.handle({'group':'tracking'})
        phone.transport = 'usb2'
        with self.assertRaises(PhoneError):
            companion.handle(dict(request, receipt=fresh['receipt']))
        self.assertEqual(phone.operate.call_count, 3)

    def test_stale_invalid_and_busy(self):
        factory = Mock()
        companion = Companion(factory)
        companion.lock.acquire()
        with self.assertRaises(PhoneError):
            companion.handle({'group': 'detection'})
        companion.lock.release()
        companion.reads['detection'] = (0, 'old', 'usb', {'sleep':True})
        for invalid in (None, [], {'group':[]}, {'group':'detection','field':'sleep'},
                        dict(group='detection',field='sleep',value=1,receipt='old'),
                        dict(group='detection',field='sleep',value=True,receipt='old')):
            with self.assertRaises(PhoneError):
                companion.handle(invalid)
        factory.assert_not_called()

    def test_foreground_requires_unlocked_visible_app(self):
        sample = ('mCurrentFocus=Window{1d u0 com.monaibaby.app/com.dw.btime.MainHomeTabActivity}\n'
                  'Window #7 Window{1d u0 app}: ty=BASE_APPLICATION\n'
                  'mHasSurface=true isReadyForDisplay()=true\n'
                  'mTopFocusedDisplayId=0 isKeyguardShowing=false mScreenOnFully=true')
        self.assertEqual(foreground(sample), ('1d', 'MainHomeTabActivity', False))
        for invalid in ('com.monaibaby.app', 'isKeyguardShowing=false', 'mScreenOnFully=true',
                        'ty=BASE_APPLICATION', 'mTopFocusedDisplayId=0', 'mHasSurface=true'):
            with self.assertRaises(PhoneError):
                foreground(sample.replace(invalid, 'invalid'))
        with self.assertRaises(PhoneError):
            positions('ACTIVITY com.monaibaby.app/com.dw.btime.Other 1', 'MainHomeTabActivity')

    def test_hidden_rows_and_ambiguous_labels(self):
        dump = ('ACTIVITY com.monaibaby.app/com.dw.btime.MainHomeTabActivity 1\n'
                '  example.View{f V.ED..... ........ 2,3-22,43 app:id/box}\n'
                '  example.View{e G.ED..... ........ 0,0-200,200 app:id/hidden}\n'
                '    example.View{1 V.ED..... ........ 2,3-22,43 app:id/inner}')
        self.assertEqual(positions(dump, 'MainHomeTabActivity'), {'box':[(12,23)]})
        screen = Screen(('1d','AISettingsActivity',False), {}, [('off',31,500),('off',31,700)], None)
        with self.assertRaises(PhoneError):
            screen.line('off')
        image = Mock()
        image.crop.return_value.get_flattened_data.return_value = [(0, 0, 0)]*169
        with self.assertRaises(PhoneError):
            switch_state(image, 60, 50)

    def test_portal_has_no_phone_route_even_on_loopback(self):
        with ThreadingHTTPServer(('127.0.0.1', 0), Portal) as server:
            threading.Thread(target=server.serve_forever, daemon=True).start()
            def post(headers):
                client = http.client.HTTPConnection('127.0.0.1', server.server_port, timeout=3)
                try:
                    client.request('POST', '/api/phone', json.dumps({'group':'tracking'}), headers)
                    reply = client.getresponse()
                    return reply.status, reply.read()
                finally:
                    client.close()
            try:
                headers = {'Origin':f'http://127.0.0.1:{server.server_port}', 'Content-Type':'application/json',
                           'X-Monai-Control':'phone','Sec-Fetch-Site':'same-origin'}
                self.assertEqual(post(headers)[0], 403)
                server.camera_ip = '192.168.1.2'
                server.phone = Mock()
                server.phone.handle.return_value = {'values':{'target':'off'}}
                for key in headers:
                    self.assertEqual(post({**headers, key:'other'})[0], 403)
                self.assertEqual(post({**headers, 'CF-Ray':'test'})[0], 403)
                server.phone.handle.assert_not_called()
                self.assertEqual(post(headers)[0], 403)
                server.phone.handle.assert_not_called()
                c = http.client.HTTPConnection('127.0.0.1', server.server_port, timeout=3)
                c.request('GET', '/camera.html')
                html = c.getresponse().read()
                self.assertNotIn(b'/phone.js', html)
                self.assertNotIn(b'Read from phone', html)
                c.close()
                c = http.client.HTTPConnection('127.0.0.1', server.server_port, timeout=3)
                c.request('GET', '/phone.js')
                self.assertEqual(c.getresponse().status, 404)
                c.close()
            finally:
                server.shutdown()
