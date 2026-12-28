"""Build a local Windows x64 preview without packaging the development checkout."""

import argparse
import hashlib
import os
import subprocess
from pathlib import Path
from tempfile import TemporaryDirectory
from zipfile import ZIP_DEFLATED, ZipFile


ROOT = Path(__file__).resolve().parents[2]
BRIDGE = Path('bridge/tuya-ipc-terminal')
FILES = (
    'scripts/find_camera_address.ps1',
    'start_browser_relay.ps1',
    'src/media_tools.py', 'src/timed_frames.py', 'src/web_portal.py',
    'web/buffered.js', 'web/camera.html', 'web/detections.js', 'web/icon-192.png',
    'web/icon-512.png', 'web/manifest.json', 'web/reader.js', 'web/recording.js', 'web/viewer-sw.js',
    'bridge/tuya-ipc-terminal/LICENSE',
)
PREVIEW_FILES = (
    'README.md', 'start_camera.ps1', 'mediamtx.yml', 'web/index.html',
    'runtime-dependencies.json', 'runtime_paths.ps1', 'setup_runtime.ps1', 'start_runtime.ps1', 'setup_camera.ps1',
)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('output', type=Path)
    parser.add_argument('--go', default='go', help='Path to the Go build tool, if it is outside PATH')
    args = parser.parse_args()
    if args.output.suffix.lower() != '.zip' or args.output.exists():
        parser.error('Choose a new .zip output path.')
    checksum = args.output.with_suffix(args.output.suffix + '.sha256')
    if checksum.exists():
        parser.error('Choose an output path without an existing .zip.sha256 file.')
    with TemporaryDirectory(prefix='monai-preview-build-') as staging:
        binary = Path(staging) / 'tuya-ipc-terminal.exe'
        launcher = Path(staging) / 'monai-preview.exe'
        env = {**os.environ, 'GOOS': 'windows', 'GOARCH': 'amd64', 'CGO_ENABLED': '0'}
        for program, package_dir in ((binary, './cmd/preview-bridge'), (launcher, './cmd/preview-stack')):
            subprocess.run([args.go, 'build', '-trimpath', '-buildvcs=false', '-o', str(program), package_dir],
                           cwd=ROOT / BRIDGE, check=True, env=env)
        with ZipFile(args.output, 'x', compression=ZIP_DEFLATED) as package:
            for name in FILES:
                package.write(ROOT / name, name)
            for name in PREVIEW_FILES:
                package.write(ROOT / 'deploy/windows/preview' / name, name)
            package.write(binary, (BRIDGE / binary.name).as_posix())
            package.write(launcher, launcher.name)
    with args.output.open('rb') as archive:
        digest = hashlib.file_digest(archive, 'sha256').hexdigest()
    with checksum.open('x', encoding='ascii') as output:
        output.write(digest + '\n')


if __name__ == '__main__':
    main()
