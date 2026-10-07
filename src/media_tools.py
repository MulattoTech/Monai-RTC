# [AI-CONTRIBUTION] Agent: Codex; Model: GPT-6; Date: 2026-10-07
# Objective: Resolve installed media tools without relying on a stale GUI PATH.
import os
import shutil
from pathlib import Path


def find_media_tool(name):
    candidates = []
    if os.environ.get('MONAI_' + name.upper()):
        candidates.append(Path(os.environ['MONAI_' + name.upper()]))
    if os.environ.get('MONAI_FFMPEG'):
        candidates.append(Path(os.environ['MONAI_FFMPEG']).with_name(name + '.exe'))
    on_path = shutil.which(name)
    if on_path:
        candidates.append(Path(on_path))
    if os.environ.get('LOCALAPPDATA'):
        root = Path(os.environ['LOCALAPPDATA']) / 'Microsoft/WinGet/Packages'
        candidates.extend(sorted(root.glob(f'Gyan.FFmpeg*/*/bin/{name}.exe'), reverse=True))
    for candidate in candidates:
        if candidate.is_file():
            return str(candidate)
    raise FileNotFoundError(f'Install FFmpeg or configure MONAI_{name.upper()}')
