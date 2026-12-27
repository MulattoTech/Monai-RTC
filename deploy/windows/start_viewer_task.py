"""Run one Monai viewer under the current Windows user's scheduled task."""
import argparse
import ipaddress
import json
from pathlib import Path
import sys


def viewer_args(mode, root):
    config = json.loads((root / 'viewer-startup.json').read_text(encoding='utf-8-sig'))
    if mode == 'local':
        return ['--port', '8765', '--camera-ip', str(ipaddress.IPv4Address(config['cameraAddress']))]
    if mode == 'lan':
        address = str(ipaddress.IPv4Address(config['lanAddress']))
        network = str(ipaddress.IPv4Network(config['lanNetwork']))
        return ['--port', '8767', '--lan-address', address, '--lan-network', network]
    access = json.loads((root / 'web-access.json').read_text(encoding='utf-8-sig'))
    if type(config['remoteControls']) is not bool:
        raise ValueError('remoteControls must be a boolean.')
    args = ['--port', '8766', '--access-team', access['team'], '--access-audience', access['audience']]
    return args + (['--access-controls'] if config['remoteControls'] else [])


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('mode', choices=('local', 'remote', 'lan'))
    parser.add_argument('config_root', type=Path)
    parser.add_argument('--check', action='store_true')
    options = parser.parse_args()
    sys.path.insert(0, str(Path(__file__).resolve().parents[2] / 'src'))
    from web_portal import Access, LAN_RANGES, find_media_tool, main as serve

    args = viewer_args(options.mode, options.config_root)
    if options.mode == 'local' and not ipaddress.IPv4Address(args[3]).is_private:
        raise ValueError('Local controls require a private camera address.')
    if options.mode == 'lan':
        network = ipaddress.IPv4Network(args[5])
        if ipaddress.IPv4Address(args[3]) not in network or not any(network.subnet_of(block) for block in LAN_RANGES):
            raise ValueError('The LAN address must belong to the configured private subnet.')
    if options.mode == 'remote':
        Access(args[3], args[5])
    find_media_tool('ffmpeg')
    if not options.check:
        sys.argv[1:] = args
        serve()


if __name__ == '__main__':
    main()
