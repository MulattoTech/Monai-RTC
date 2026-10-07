# [AI-CONTRIBUTION] Agent: Codex; Model: GPT-6; Date: 2026-10-07
import os
import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch
from media_tools import find_media_tool

class MediaToolTests(unittest.TestCase):
    def test_ffplay_next_to_configured_ffmpeg(self):
        with tempfile.TemporaryDirectory() as root:
            play = Path(root) / 'ffplay.exe'
            play.touch()
            with patch.dict(os.environ, {'MONAI_FFMPEG': str(Path(root) / 'ffmpeg.exe')}, clear=True):
                self.assertEqual(find_media_tool('ffplay'), str(play))

    def test_winget_install_found_without_path(self):
        with tempfile.TemporaryDirectory() as root:
            play = Path(root) / 'Microsoft/WinGet/Packages/Gyan.FFmpeg_test/ffmpeg/bin/ffplay.exe'
            play.parent.mkdir(parents=True)
            play.touch()
            with patch.dict(os.environ, {'LOCALAPPDATA': root}, clear=True), patch('media_tools.shutil.which', return_value=None):
                self.assertEqual(find_media_tool('ffplay'), str(play))
