import io
import json
import http.client
import threading
import unittest
from unittest.mock import patch

from web_portal import Metadata, Portal, ThreadingHTTPServer, camera_ready, filter_snapshot, valid_setting_request, parse_boxes, prefix_units


def user_data(text):
    payload = bytes(range(16)) + text + b'\0'
    return bytes([5, len(payload)]) + payload


class PortalTests(unittest.TestCase):
    def test_camera_readiness_never_forwards_management_data(self):
        with patch('web_portal.http.client.HTTPConnection') as connection:
            result = connection.return_value.getresponse.return_value
            result.status = 200
            for ready in (True, False):
                result.read.return_value = json.dumps({
                    'name': 'MonaiBabyCamera', 'ready': ready, 'internal': 'omitted'
                }).encode()
                self.assertIs(camera_ready(), ready)
            for unexpected in (b'{}', b'[]', b'garbage', b' ' * 4097):
                result.read.return_value = unexpected
                self.assertIsNone(camera_ready())
            result.status = 403
            self.assertIsNone(camera_ready())

    def test_quality_readback_requires_controls_and_filters_bridge_reply(self):
        client_class = http.client.HTTPConnection
        with ThreadingHTTPServer(('127.0.0.1', 0), Portal) as server:
            threading.Thread(target=server.serve_forever, daemon=True).start()

            def read():
                client = client_class('127.0.0.1', server.server_port, timeout=3)
                try:
                    client.request('GET', '/api/quality')
                    reply = client.getresponse()
                    return reply.status, reply.read()
                finally:
                    client.close()

            try:
                with patch('web_portal.http.client.HTTPConnection') as connection:
                    self.assertEqual(read()[0], 403)
                    connection.assert_not_called()
                    server.camera_ip = '192.168.1.2'
                    upstream = connection.return_value.getresponse.return_value
                    upstream.status = 200
                    for value in (True, 1, '8', 8.5):
                        upstream.read.return_value = json.dumps({'requestedClarity': value}).encode()
                        self.assertEqual(read()[0], 503)
                    upstream.read.return_value = b'{"requestedClarity":8,"internal":"fixture"}'
                    status, payload = read()
                    self.assertEqual(status, 200)
                    self.assertEqual(json.loads(payload), {'requestedClarity': 8})
                    connection.return_value.request.assert_called_with('GET', '/quality')
            finally:
                server.shutdown()

    def test_settings_snapshot(self):
        client_class = http.client.HTTPConnection
        with ThreadingHTTPServer(('127.0.0.1', 0), Portal) as server:
            threading.Thread(target=server.serve_forever, daemon=True).start()

            def read():
                client = client_class('127.0.0.1', server.server_port, timeout=3)
                try:
                    client.request('GET', '/api/settings')
                    reply = client.getresponse()
                    return reply.status, reply.read()
                finally:
                    client.close()

            try:
                with patch('web_portal.http.client.HTTPConnection') as connection:
                    response = connection.return_value.getresponse.return_value
                    response.status = 404
                    self.assertEqual(read()[0], 204)
                    response.status = 200
                    response.read.return_value = b'{}'
                    self.assertEqual(read()[0], 502)
                    response.read.return_value = json.dumps({
                        'at': '2026-12-27T00:00:00Z',
                        'values': {'volume': 64, 'indicator': False, 'cry': 'untrusted', 'private': 1}
                    }).encode()
                    status, body = read()
                    self.assertEqual(status, 200)
                    self.assertEqual(json.loads(body)['values'], {'volume': 64, 'indicator': False})
                    connection.return_value.request.assert_called_with('GET', '/settings')
            finally:
                server.shutdown()

    def test_local_controls(self):
        client_class = http.client.HTTPConnection
        with ThreadingHTTPServer(('127.0.0.1', 0), Portal) as server:
            threading.Thread(target=server.serve_forever, daemon=True).start()
            server.binary = 'bridge.exe'
            server.control_lock = threading.Lock()
            headers = {'X-Monai-Control': 'local', 'Content-Type': 'application/json',
                       'Origin': f'http://127.0.0.1:{server.server_port}'}

            def post(body, **extra):
                client = client_class('127.0.0.1', server.server_port, timeout=3)
                try:
                    client.request('POST', '/api/control', body, headers | extra)
                    return client.getresponse().status
                finally:
                    client.close()

            try:
                with patch('web_portal.http.client.HTTPConnection') as connection:
                    self.assertEqual(post('"left"'), 403)
                    server.camera_ip = '192.168.1.2'
                    self.assertEqual(post('"left"', Origin='https://example.org'), 403)
                    self.assertEqual(post('"left"', **{'CF-Ray': 'fixture'}), 403)
                    self.assertEqual(post('"invalid"'), 400)
                    with server.control_lock:
                        self.assertEqual(post('"up"'), 409)
                    connection.assert_not_called()
                    bridge = connection.return_value
                    bridge.getresponse.return_value.status = 204
                    self.assertEqual(post('"left"'), 204)
                    method, path, body, forwarded_headers = bridge.request.call_args.args
                    self.assertEqual((method, path, json.loads(body)), ('POST', '/nudge', {'direction': 'left'}))
                    self.assertNotIn('Origin', forwarded_headers)
                    bridge.getresponse.return_value.status = 503
                    self.assertEqual(post('"up"'), 503)
                    bridge.getresponse.return_value.status = 202
                    self.assertEqual(post('"8"'), 202)
                    self.assertEqual(bridge.request.call_args.args[1:3], ('/quality', b'{"clarity": 8}'))
            finally:
                server.shutdown()

    def test_storage_fields_are_read_only_even_when_bridge_lists_them_as_editable(self):
        fields = {'cardStatus': 1, 'totalKB': 32000000, 'usedKB': 12000000, 'freeKB': 20000000}
        result = filter_snapshot(json.dumps({
            'at': '2026-12-27T00:00:00Z', 'connected': True,
            'editable': [*fields, 'cardRecording'],
            'values': fields | {'cardRecording': True, 'cardMode': 2},
        }))
        self.assertEqual(result['fields']['cardStatus']['choices']['1'], 'Ready')
        self.assertEqual(result['fields']['cardStatus']['choices']['7'], 'Waiting for card')
        self.assertEqual(result['values'], fields | {'cardRecording': True})
        self.assertTrue(result['fields']['cardRecording']['editable'])
        for name, value in fields.items():
            self.assertFalse(result['fields'][name]['editable'])
            self.assertFalse(valid_setting_request({'field': name, 'expected': value, 'value': value+1}))

    def test_storage_edits_require_usable_card_even_with_an_old_bridge(self):
        values = {'cardRecording': True, 'cardMode': '1'}
        capacity = {'totalKB': 32000000, 'usedKB': 12000000, 'freeKB': 20000000}
        for status in (1, 2, 3, 4, 5, 7, True, None):
            with self.subTest(status=status):
                current = values if status is None else values | {'cardStatus': status}
                result = filter_snapshot(json.dumps({
                    'at': '2026-12-27T00:00:00Z', 'connected': True,
                    'editable': list(values), 'values': current | capacity,
                }))
                allowed = type(status) is int and status in (1, 3)
                self.assertEqual(result['fields']['cardRecording']['editable'], allowed)
                self.assertEqual(result['fields']['cardMode']['editable'], allowed)
                self.assertEqual(set(capacity) & result['values'].keys(), set(capacity) if allowed or status is None else set())

    def test_only_verified_ai_settings_are_editable(self):
        reported = {'trackingActive': False, 'sleepDetection': True, 'covered': True,
                    'faceMode': 0, 'detectionOverlay': True, 'crySensitivity': 1}
        snapshot = filter_snapshot(json.dumps({'at': '2026-12-27T00:00:00Z', 'connected': True,
                                               'editable': list(reported), 'values': reported}))
        self.assertEqual(snapshot['values'], reported)
        self.assertEqual(snapshot['fields']['faceMode']['choices']['0'], 'After sleep')
        self.assertEqual(snapshot['fields']['crySensitivity']['choices']['1'], 'Medium')
        self.assertTrue(snapshot['fields']['crySensitivity']['numeric'])
        self.assertTrue(snapshot['fields']['detectionOverlay']['editable'])
        self.assertFalse(snapshot['fields']['trackingActive']['editable'])
        self.assertFalse(valid_setting_request({'field':'trackingActive', 'expected':False, 'value':True}))
        self.assertTrue(snapshot['fields']['covered']['editable'])
        self.assertTrue(snapshot['fields']['sleepDetection']['editable'])
        self.assertTrue(valid_setting_request({'field':'sleepDetection', 'expected':True, 'value':False}))
        self.assertTrue(snapshot['fields']['faceMode']['editable'])
        self.assertTrue(valid_setting_request({'field':'covered', 'expected':True, 'value':False}))
        self.assertFalse(valid_setting_request({'field':'covered', 'expected':1, 'value':0}))
        self.assertTrue(valid_setting_request({'field':'faceMode', 'expected':0, 'value':1}))
        self.assertFalse(valid_setting_request({'field':'faceMode', 'expected':False, 'value':True}))
        self.assertTrue(valid_setting_request({'field':'crySensitivity', 'expected':1, 'value':2}))
        self.assertFalse(valid_setting_request({'field':'crySensitivity', 'expected':1, 'value':'2'}))

    def test_tracking_confirmation_accepts_only_supported_prerequisites(self):
        edit = {'field': 'trackingTarget', 'expected': 0, 'value': 2}
        self.assertTrue(valid_setting_request(edit | {'disable': ['sleepDetection', 'covered']}))
        for invalid in ([], ['sleepDetection', 'sleepDetection'], ['watermark'], ['239'], None, 'covered'):
            self.assertFalse(valid_setting_request(edit | {'disable': invalid}))
        self.assertFalse(valid_setting_request({
            'field': 'rotate', 'expected': False, 'value': True, 'disable': ['covered'],
        }))

    def test_only_reported_infrared_and_status_light_controls_are_exposed(self):
        snapshot = filter_snapshot(json.dumps({
            'at': '2026-12-28T00:00:00Z', 'connected': True,
            'values': {'night': '0', 'indicator': False, 'whiteLight': True},
            'editable': ['night', 'indicator', 'whiteLight'],
        }))
        self.assertEqual(snapshot['fields']['night']['choices'], {'0': 'Automatic', '1': 'Off', '2': 'On'})
        self.assertTrue(snapshot['fields']['indicator']['editable'])
        self.assertNotIn('whiteLight', snapshot['fields'])
        self.assertFalse(valid_setting_request({'field': 'whiteLight', 'expected': False, 'value': True}))
        self.assertFalse(valid_setting_request({'field': 'night', 'expected': '0', 'value': '3'}))
        self.assertFalse(valid_setting_request({'field': 'night', 'expected': '0', 'value': 1}))

    def test_camera_speaker_volume_accepts_native_integer_range(self):
        change = {'field': 'volume', 'expected': 30}
        for value in (0, 100):
            self.assertTrue(valid_setting_request(change | {'value': value}))
        for value in (-1, 101, False, '0', 0.1):
            self.assertFalse(valid_setting_request(change | {'value': value}))

    def test_fence_sensitivity_requires_reported_integer_and_bridge_permission(self):
        payload = {'at': '2026-12-27T00:00:00Z', 'connected': True,
                   'editable': ['fenceSensitivity'], 'values': {'fenceSensitivity': 2, 'fenceEnabled': True}}
        snapshot = filter_snapshot(json.dumps(payload))
        field = snapshot['fields']['fenceSensitivity']
        self.assertTrue(field['editable'])
        self.assertEqual(set(field['choices']), {'1', '2', '3'})
        self.assertTrue(valid_setting_request({'field': 'fenceSensitivity', 'expected': 2, 'value': 3}))
        for invalid in (True, '3', 3.5, 0, 4):
            self.assertFalse(valid_setting_request({'field': 'fenceSensitivity', 'expected': 2, 'value': invalid}))
        payload['connected'] = False
        self.assertFalse(filter_snapshot(json.dumps(payload))['fields']['fenceSensitivity']['editable'])
        payload['values']['fenceSensitivity'] = '2'
        self.assertNotIn('fenceSensitivity', filter_snapshot(json.dumps(payload))['fields'])

    def test_fence_polygon_filters_invalid_coordinates_and_rejects_writes(self):
        polygon = [1200, 1000, 7700, 3000, 10000, 9200, 800, 8000]
        payload = {'at': '2026-12-27T00:00:00Z', 'connected': True,
                   'editable': ['fencePolygon'], 'values': {'fencePolygon': polygon, 'fenceEnabled': False}}
        view = filter_snapshot(json.dumps(payload))
        self.assertEqual(view['values']['fencePolygon'], polygon)
        self.assertFalse(view['fields']['fencePolygon']['editable'])
        self.assertFalse(valid_setting_request({'field': 'fencePolygon', 'expected': polygon, 'value': polygon}))
        for coords in ([0, 1]*2, [0, True]*3, [0, 10001]*3, [0, 1]*9):
            payload['values']['fencePolygon'] = coords
            self.assertNotIn('fencePolygon', filter_snapshot(json.dumps(payload))['values'])

    def test_fence_region_requires_complete_geometry_and_original_configuration(self):
        baseline = {'points': None, 'enabled': False, 'sensitivity': 2, 'rotate': False}
        next_region = baseline | {'points': [1000, 1000, 9000, 1000, 5000, 8000], 'enabled': True}
        edit = {'field': 'fenceRegion', 'expected': baseline, 'value': next_region}
        self.assertTrue(valid_setting_request(edit))
        for changed in ({'points': None}, {'points': [True, 0, 100, 0, 0, 100]},
                        {'rotate': True}, {'enabled': False}, {'sensitivity': 3}):
            self.assertFalse(valid_setting_request(edit | {'value': next_region | changed}))

    def test_schedule_requires_two_valid_clock_values(self):
        before = {'start': '20:00', 'end': '07:00'}
        after = {'start': '21:00', 'end': '08:30'}
        self.assertTrue(valid_setting_request({'field': 'sleepWindow', 'expected': before, 'value': after}))
        for bad in (before, {'start': '24:00', 'end': '08:30'}, {'start': '21:00'}, after | {'open': False}):
            self.assertFalse(valid_setting_request({'field': 'sleepWindow', 'expected': before, 'value': bad}))
        snapshot = filter_snapshot(json.dumps({'at': '2026-12-27T00:00:00Z', 'connected': True,
                                               'editable': ['sleepWindow'], 'values': {'sleepWindow': before}}))
        self.assertEqual(snapshot['fields']['sleepWindow']['type'], 'window')
        self.assertEqual(snapshot['values']['sleepWindow'], before)

    def test_writes_settings_only_after_camera_readback(self):
        client_class = http.client.HTTPConnection
        with ThreadingHTTPServer(('127.0.0.1', 0), Portal) as server:
            server.camera_ip = '192.168.1.2'
            server.control_lock = threading.Lock()
            threading.Thread(target=server.serve_forever, daemon=True).start()
            headers = {'Origin': f'http://127.0.0.1:{server.server_port}',
                       'Content-Type': 'application/json', 'X-Monai-Control': 'local'}
            change = {'field': 'watermark', 'expected': True, 'value': False}

            def save(data, **overrides):
                client = client_class('127.0.0.1', server.server_port, timeout=3)
                try:
                    client.request('POST', '/api/settings', json.dumps(data), headers | overrides)
                    reply = client.getresponse()
                    return reply.status, reply.read()
                finally:
                    client.close()

            try:
                with patch('web_portal.http.client.HTTPConnection') as connection:
                    response = connection.return_value.getresponse.return_value
                    self.assertEqual(save(change, Origin='https://other.invalid')[0], 403)
                    self.assertEqual(save(change | {'field': '104'})[0], 400)
                    self.assertEqual(save(change | {'field': 'privacy'})[0], 400)
                    self.assertEqual(save(change | {'value': 0})[0], 400)
                    connection.assert_not_called()
                    response.status = 409
                    self.assertEqual(save(change)[0], 409)
                    response.status = 200

                    def snapshot(value):
                        return json.dumps({
                            'at': '2026-12-27T00:00:00Z', 'connected': True,
                            'editable': ['watermark', 'unknown', 'privacy'],
                            'values': {'watermark': value, 'unknown': 1, 'privacy': False}
                        }).encode()

                    response.read.return_value = snapshot(True)
                    self.assertEqual(save(change)[0], 502)
                    response.read.return_value = snapshot(False)
                    status, payload = save(change)
                    self.assertEqual(status, 200)
                    settings = json.loads(payload)
                    self.assertEqual(settings['values'], {'watermark': False, 'privacy': False})
                    self.assertTrue(settings['fields']['watermark']['editable'])
                    self.assertFalse(settings['fields']['privacy']['editable'])
                    args = connection.return_value.request.call_args.args
                    self.assertEqual(args[:2], ('POST', '/settings'))
                    self.assertEqual(json.loads(args[2]), change)
                    tracking_edit = {'field': 'trackingTarget', 'expected': 0, 'value': 2,
                                     'disable': ['sleepDetection']}
                    tracking_result = {'at': '2026-12-27T00:00:00Z', 'connected': True,
                                       'trackingConfirmation': True, 'editable': ['trackingTarget'],
                                       'values': {'trackingTarget': 2, 'sleepDetection': True}}
                    response.read.return_value = json.dumps(tracking_result).encode()
                    self.assertEqual(save(tracking_edit)[0], 502)
                    tracking_result['values']['sleepDetection'] = False
                    response.read.return_value = json.dumps(tracking_result).encode()
                    status, payload = save(tracking_edit)
                    self.assertEqual(status, 200)
                    self.assertIs(json.loads(payload)['trackingConfirmation'], True)
            finally:
                server.shutdown()

    def test_sei_format_and_class_boundary(self):
        header = b'\x4e\x01'
        green = user_data(b'0,3:120,350;7000,6900')
        second = user_data(b'0,3:400,650;7200,8900')
        self.assertEqual(parse_boxes(header + green + second + b'\x80'),
                         [[120, 350, 7000, 6900], [400, 650, 7200, 8900]])
        for payload in (b'', b'1,3:120,350;7000,6900', b'0,3:400,350;400,500',
                        b'0,3:400,350;7500,10001', b'0,3:400,350;7500,'):
            self.assertEqual(parse_boxes(header + user_data(payload) + b'\x80'), [])
        self.assertEqual(parse_boxes(header + green[:-3] + b'\x80'), [])

    def test_multiple_people_and_palette_indices(self):
        from web_portal import parse_detections
        header = b'\x4e\x01'
        def decode(data):
            return parse_detections(header + user_data(data) + b'\x80')
        first = b'0,3:150,245;3150,4088'
        second = b'3,4:3300,200;8050,7850'
        alternate_blue = b'7,4:80,120;560,720'
        self.assertEqual(decode(first + b'|' + second), ([[150,245,3150,4088]], [[3300,200,8050,7850]]))
        self.assertEqual(decode(second + b'|' + alternate_blue), ([], [[3300,200,8050,7850], [80,120,560,720]]))
        self.assertEqual(decode(first + b'|7,3:80,120;560,720'), ([[150,245,3150,4088]], []))
        self.assertEqual(decode(first + b'|3,9:0,1;2,3'), ([[150,245,3150,4088]], []))
        self.assertEqual(decode(b'7,4:8050,7850;3300,200'), ([], [[3300,200,8050,7850]]))
        self.assertEqual(decode(b'3,4:1,4;1,10000'), ([], []))
        self.assertEqual(decode(b'3,4:1,4;10,10001'), ([], []))
        self.assertEqual(decode(b''), ([], []))
        self.assertEqual(decode(b'0,3:400,200;300,500;100,400'),
                         ([[100,200,400,500,[[400,200],[300,500],[100,400]]]], []))
        self.assertEqual(decode(b'3,4:100,200;400,500;300,10001'), ([], []))
        self.assertEqual(decode(b'3,4:' + b';'.join([b'100,200'] * 17)), ([], []))

    def test_fragmented_annex_b_and_clear(self):
        class ShortReads(io.BytesIO):
            def read1(self, size):
                return self.read(3)

        frame = b'\x4e\x01' + user_data(b'0,3:400,350;7500,8000') + b'\x80'
        clear = b'\x4e\x01' + user_data(b'') + b'\x80'
        pipe = ShortReads(b'\0\0\0\1' + frame + b'\0\0\1' + clear + b'\0\0\0\1')
        self.assertEqual([parse_boxes(nal) for nal in prefix_units(pipe)],
                         [[[400, 350, 7500, 8000]], []])

    def test_expiry(self):
        state = Metadata('unused')
        state.stopping.set()
        state.frame = (100, ([[400, 350, 7500, 8000]], [[800, 450, 8200, 8600]]))
        with patch('web_portal.time.monotonic', return_value=100.1):
            self.assertTrue(state.read()['boxes'])
            self.assertTrue(state.read()['people'])
        with patch('web_portal.time.monotonic', return_value=100.5):
            self.assertEqual(state.read(), {'online': False, 'boxes': [], 'people': [], 'ttl': 0})


if __name__ == '__main__':
    unittest.main()
