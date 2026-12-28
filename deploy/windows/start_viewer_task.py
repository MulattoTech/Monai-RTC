"""Run one Monai viewer under the current Windows user's scheduled task."""
import argparse
import ipaddress
import json
import socket
from pathlib import Path
import sys
import time


def select_lan_address(config, network, *, wait=0):
    auto = config.get('lanAutoAddress', False)
    if type(auto) is not bool:
        raise ValueError('lanAutoAddress must be a boolean.')
    if not auto:
        return ipaddress.IPv4Address(config['lanAddress'])
    deadline = time.monotonic() + wait
    hostname = socket.gethostname()
    while True:
        try:
            records = socket.getaddrinfo(hostname, None, socket.AF_INET)
        except socket.gaierror:
            records = []
        candidates = {ipaddress.IPv4Address(info[4][0]) for info in records}
        candidates = {address for address in candidates if address in network}
        if len(candidates) == 1:
            return candidates.pop()
        if len(candidates) > 1:
            raise ValueError('Automatic LAN binding found multiple addresses on the home subnet.')
        remaining = deadline - time.monotonic()
        if remaining <= 0:
            raise ValueError('Automatic LAN binding found no address on the home subnet.')
        time.sleep(min(1, remaining))


def viewer_args(mode, root, *, lan_wait=0, config=None):
    if config is None:
        config = json.loads((root / 'viewer-startup.json').read_text(encoding='utf-8-sig'))
    if mode == 'local':
        return ['--port', '8765', '--camera-ip', str(ipaddress.IPv4Address(config['cameraAddress']))]
    if mode == 'lan':
        network = ipaddress.IPv4Network(config['lanNetwork'])
        address = select_lan_address(config, network, wait=lan_wait)
        args = ['--port', '8767', '--lan-address', str(address), '--lan-network', str(network)]
        name = config.get('lanHostname')
        if name is not None:
            if not isinstance(name, str):
                raise ValueError('lanHostname must be a string.')
            args.extend(('--lan-hostname', name.lower()))
        advertise = config.get('lanAdvertise', False)
        if type(advertise) is not bool:
            raise ValueError('lanAdvertise must be a boolean.')
        if advertise:
            if not (name and name.lower().endswith('.local')):
                raise ValueError('LAN advertisement requires a .local hostname.')
            args.append('--lan-advertise')
        webrtc = config.get('lanWebRTC', False)
        if type(webrtc) is not bool:
            raise ValueError('lanWebRTC must be a boolean.')
        if webrtc:
            args.append('--lan-webrtc')
        return args
    access = json.loads((root / 'web-access.json').read_text(encoding='utf-8-sig'))
    if type(config['remoteControls']) is not bool:
        raise ValueError('remoteControls must be a boolean.')
    args = ['--port', '8766', '--access-team', access['team'], '--access-audience', access['audience']]
    return args + (['--access-controls'] if config['remoteControls'] else [])


def serve_automatic_lan(serve, args, config, *, interval=5):
    network = ipaddress.IPv4Network(config['lanNetwork'])
    next_check = time.monotonic()

    def poll_address():
        nonlocal next_check
        now = time.monotonic()
        if now < next_check:
            return None
        next_check = now + interval
        try:
            return select_lan_address(config, network)
        except ValueError:
            # During network renewal, keep the current bind until exactly one
            # address on the configured subnet is available.
            return None

    while (address := serve(args, poll_lan_address=poll_address)) is not None:
        args[args.index('--lan-address') + 1] = str(address)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('mode', choices=('local', 'remote', 'lan'))
    parser.add_argument('config_root', type=Path)
    parser.add_argument('--check', action='store_true')
    options = parser.parse_args()
    sys.path.insert(0, str(Path(__file__).resolve().parents[2] / 'src'))
    from web_portal import Access, LAN_HOSTNAME, LAN_RANGES, find_media_tool, main as serve

    config = json.loads((options.config_root / 'viewer-startup.json').read_text(encoding='utf-8-sig'))
    args = viewer_args(options.mode, options.config_root, lan_wait=0 if options.check else 30, config=config)
    if options.mode == 'local' and not ipaddress.IPv4Address(args[3]).is_private:
        raise ValueError('Local controls require a private camera address.')
    if options.mode == 'lan':
        network = ipaddress.IPv4Network(args[5])
        if ipaddress.IPv4Address(args[3]) not in network or not any(network.subnet_of(block) for block in LAN_RANGES):
            raise ValueError('The LAN address must belong to the configured private subnet.')
        if '--lan-hostname' in args and not LAN_HOSTNAME.fullmatch(args[args.index('--lan-hostname')+1]):
            raise ValueError('The LAN hostname must be a single computer name, .local name, or .home.arpa name.')
        if '--lan-advertise' in args:
            import zeroconf  # Validate the optional dependency before creating tasks.
    if options.mode == 'remote':
        Access(args[3], args[5])
    find_media_tool('ffmpeg')
    if not options.check:
        if options.mode == 'lan' and config.get('lanAutoAddress', False):
            serve_automatic_lan(serve, args, config)
        else:
            serve(args)


if __name__ == '__main__':
    main()
