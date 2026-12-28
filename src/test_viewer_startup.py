import ipaddress
import json
from pathlib import Path
import runpy
import socket
import unittest
from unittest.mock import patch


startup = runpy.run_path(str(Path(__file__).resolve().parents[1] / 'deploy/windows/start_viewer_task.py'))


class LanStartup(unittest.TestCase):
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
