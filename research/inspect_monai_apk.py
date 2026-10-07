# [AI-CONTRIBUTION] Agent: Codex; Model: GPT-6; Date: 2026-10-07
# Objective: Reproduce scoped APK capability and native-symbol research.
"""Read-only inspection. Supply an APK you are authorized to inspect.

Examples:
  python inspect_monai_apk.py base.apk --class HDSootheDpHelper --method sendListenMusicDp --instructions
  python inspect_monai_apk.py base.apk --class CrySoothingActivity --method publishComfortToDP --instructions
  python inspect_monai_apk.py split_config.arm64_v8a.apk --library libThingCameraSDK.so --symbol QueryAudioInfo

Native offsets are tied to the printed APK SHA256. This tool does not extract
runtime credentials, authenticate, contact a camera, or modify an APK.
"""
import argparse
import hashlib
import io
import json
import re
import zipfile
from pathlib import Path


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('apk', type=Path)
    parser.add_argument('--class', dest='class_filter')
    parser.add_argument('--method', default='.')
    parser.add_argument('--instructions', action='store_true')
    parser.add_argument('--library')
    parser.add_argument('--symbol', default='.')
    args = parser.parse_args()
    if not args.class_filter and not args.library:
        parser.error('Choose a scoped --class or --library')
    print(json.dumps({'apk': args.apk.name, 'sha256': hashlib.file_digest(args.apk.open('rb'), 'sha256').hexdigest()}))
    with zipfile.ZipFile(args.apk) as archive:
        if args.library:
            from elftools.elf.elffile import ELFFile
            matches = [n for n in archive.namelist() if n.endswith('/' + args.library)]
            for name in matches:
                elf = ELFFile(io.BytesIO(archive.read(name)))
                symbols = elf.get_section_by_name('.dynsym')
                for symbol in symbols.iter_symbols():
                    if re.search(args.symbol, symbol.name):
                        print(json.dumps({'library': name, 'symbol': symbol.name,
                                          'address': hex(symbol['st_value']), 'size': symbol['st_size']}))
        else:
            from loguru import logger
            logger.remove()
            from androguard.core.dex import DEX
            for name in archive.namelist():
                if not re.fullmatch(r'classes\d*\.dex', name):
                    continue
                dex = DEX(archive.read(name), using_api=35)
                for cls in dex.get_classes():
                    if not re.search(args.class_filter, cls.get_name()):
                        continue
                    for method in cls.get_methods():
                        if not re.search(args.method, method.get_name()):
                            continue
                        print(json.dumps({'dex': name, 'class': cls.get_name(),
                                          'method': method.get_name(), 'signature': method.get_descriptor()}))
                        if args.instructions and method.get_code():
                            for ins in method.get_instructions():
                                print(' ', ins.get_name(), ins.get_output())


if __name__ == '__main__':
    main()
