import http.client
import ipaddress
import json
from pathlib import Path
import runpy
import socket
import threading
import unittest
from unittest.mock import Mock, patch

import web_portal


startup = runpy.run_path(str(Path(__file__).resolve().parents[1] / 'deploy/windows/start_viewer_task.py'))


class LanStartup(unittest.TestCase):
    def test_home_dns_name_is_explicit_and_not_advertised_over_mdns(self):
        config = {'lanNetwork': '192.168.1.0/24', 'lanAddress': '192.168.1.243',
                  'lanHostname': 'Monai-Camera.Home.Arpa'}
        args = startup['viewer_args']('lan', Path('.'), config=config)
        name = args[args.index('--lan-hostname') + 1]
        self.assertEqual(name, 'monai-camera.home.arpa')
        self.assertIsNotNone(web_portal.LAN_HOSTNAME.fullmatch(name))
        self.assertIsNone(web_portal.LAN_HOSTNAME.fullmatch('monai-camera.example.com'))
        self.assertIsNone(web_portal.LAN_HOSTNAME.fullmatch(name + '.example.com'))
        self.assertNotIn('--lan-advertise', args)
        with self.assertRaisesRegex(ValueError, 'requires a .local hostname'):
            startup['viewer_args']('lan', Path('.'), config=config | {'lanAdvertise': True})

    def test_automatic_start_waits_for_an_address_from_the_home_subnet(self):
        args = startup['viewer_args']
        network = '192.168.1.0/24'
        conf = {'lanAutoAddress': True, 'lanNetwork': network}

        def record(addr):
            return (socket.AF_INET, socket.SOCK_STREAM, 0, '', (addr, 0))

        with patch.object(Path, 'read_text', return_value=json.dumps(conf)), \
                patch('socket.getaddrinfo', side_effect=[
                    socket.gaierror(), [record('169.254.1.5')], [record('192.168.1.5')],
                ]), patch('time.monotonic', side_effect=[0, 0, 1]), patch('time.sleep') as sleep:
            self.assertEqual(args('lan', Path('.'), lan_wait=30)[3], '192.168.1.5')
            self.assertEqual([call.args for call in sleep.call_args_list], [(1,), (1,)])

        with patch.object(Path, 'read_text', return_value=json.dumps(conf)), \
                patch('socket.getaddrinfo', return_value=[]), \
                patch('time.monotonic', side_effect=[0, 0.5, 1.5]), patch('time.sleep') as sleep:
            with self.assertRaisesRegex(ValueError, 'no address'):
                args('lan', Path('.'), lan_wait=1.5)
            sleep.assert_called_once_with(1)

        with patch.object(Path, 'read_text', return_value=json.dumps(conf)), \
                patch('socket.getaddrinfo', return_value=[record('192.168.1.5'), record('192.168.1.6')]), \
                patch('time.sleep') as sleep:
            with self.assertRaisesRegex(ValueError, 'multiple addresses'):
                args('lan', Path('.'), lan_wait=30)
            sleep.assert_not_called()

    def test_lan_webrtc_requires_boolean_opt_in(self):
        args = startup['viewer_args']
        conf = {'lanNetwork': '192.168.1.0/24', 'lanAddress': '192.168.1.243'}
        with patch.object(Path, 'read_text', return_value=json.dumps(conf)) as read:
            self.assertNotIn('--lan-webrtc', args('lan', Path('.')))
            read.return_value = json.dumps(conf | {'lanWebRTC': True})
            self.assertIn('--lan-webrtc', args('lan', Path('.')))
            read.return_value = json.dumps(conf | {'lanWebRTC': 'true'})
            with self.assertRaises(ValueError):
                args('lan', Path('.'))

    def test_auto_binding_selects_only_unique_home_address(self):
        select = startup['select_lan_address']
        network = ipaddress.IPv4Network('192.168.1.0/24')
        conf = {'lanAutoAddress': True, 'lanAddress': '192.168.1.243'}
        def results(addresses):
            return [(socket.AF_INET, socket.SOCK_STREAM, 0, '', (addr, 0)) for addr in addresses]
        with patch('socket.getaddrinfo') as resolved:
            resolved.return_value = results(['100.119.103.89', '172.29.96.1', '192.168.1.5', '192.168.1.5'])
            self.assertEqual(str(select(conf, network)), '192.168.1.5')
            for bad in ([], ['100.119.103.89'], ['192.168.1.5', '192.168.1.6']):
                resolved.return_value = results(bad)
                with self.assertRaises(ValueError):
                    select(conf, network)
        self.assertEqual(str(select(conf | {'lanAutoAddress': False}, network)), '192.168.1.243')


    def test_running_lan_rebinds_to_the_new_address_and_keeps_viewer_only_access(self):
        old, new, other = '127.0.0.2', '127.0.0.3', '127.0.0.4'
        network = ipaddress.IPv4Network('127.0.0.0/24')
        name = 'monai-fixture.local'
        with socket.socket() as reservation:
            reservation.bind((old, 0))
            port = reservation.getsockname()[1]
        args = ['--port', str(port), '--lan-address', old, '--lan-network', str(network),
                '--lan-hostname', name, '--lan-advertise']
        config = {'lanAutoAddress': True, 'lanNetwork': str(network)}
        selected = [old]
        stop = threading.Event()
        bound = threading.Event()
        looked_up = threading.Event()
        advertisements = []
        errors = []

        real_resolve = socket.getaddrinfo

        def lookup(host, port, *rest, **kwargs):
            if host != socket.gethostname():
                return real_resolve(host, port, *rest, **kwargs)
            result = [(socket.AF_INET, socket.SOCK_STREAM, 0, '', (address, 0)) for address in selected]
            looked_up.set()
            return result

        def advertise(address, bound_port, hostname):
            publisher = Mock()
            advertisements.append((address, bound_port, hostname, publisher))
            bound.set()
            return publisher

        class Server(web_portal.ThreadingHTTPServer):
            def handle_request(self):
                if stop.is_set():
                    raise KeyboardInterrupt
                super().handle_request()

        def request(address, method='GET', path='/camera.html'):
            connection = http.client.HTTPConnection(address, port, timeout=2)
            try:
                connection.request(method, path, body='"up"' if method == 'POST' else None,
                                   headers={'Host': f'{name}:{port}', 'Content-Type': 'application/json',
                                            'X-Monai-Control': 'local', 'Origin': f'http://{name}:{port}'})
                response = connection.getresponse()
                return response.status, response.read()
            finally:
                connection.close()

        def run():
            try:
                startup['serve_automatic_lan'](web_portal.main, args, config, interval=0)
            except Exception as error:
                errors.append(error)
                bound.set()

        with patch.object(web_portal, 'LAN_RANGES', (network,)), \
                patch.object(web_portal, 'ThreadingHTTPServer', Server), \
                patch.object(web_portal, 'Metadata'), \
                patch.object(web_portal, 'find_media_tool', return_value='fixture'), \
                patch.object(web_portal, 'has_1080p_relay', return_value=False), \
                patch.object(web_portal, 'advertise_lan_view', side_effect=advertise), \
                patch.object(socket, 'getfqdn', side_effect=lambda host: host), \
                patch.object(socket, 'getaddrinfo', side_effect=lookup):
            worker = threading.Thread(target=run, daemon=True)
            worker.start()
            try:
                self.assertTrue(bound.wait(3))
                self.assertEqual(errors, [])
                for unavailable in ([], [new, other]):
                    selected[:] = unavailable
                    looked_up.clear()
                    self.assertEqual(request(old)[0], 200)
                    self.assertTrue(looked_up.wait(3))
                    self.assertEqual(len(advertisements), 1)
                bound.clear()
                selected[:] = [new]
                self.assertTrue(bound.wait(3))
                self.assertEqual(errors, [])
                self.assertEqual([(address, p, host) for address, p, host, _ in advertisements],
                                 [(old, port, name), (new, port, name)])
                advertisements[0][3].close.assert_called_once_with()
                status, page = request(new)
                self.assertEqual(status, 200)
                root = page.split(b'<html', 1)[1].split(b'>', 1)[0]
                self.assertIn(b'data-lan-view', root)
                self.assertNotIn(b'data-controls', root)
                self.assertEqual(request(new, 'POST', '/api/control')[0], 403)
                with self.assertRaises(OSError):
                    request(old)
            finally:
                stop.set()
                worker.join(timeout=3)
            self.assertFalse(worker.is_alive())
            self.assertEqual(errors, [])
            advertisements[1][3].close.assert_called_once_with()
