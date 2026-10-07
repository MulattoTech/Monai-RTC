# [AI-CONTRIBUTION]
# Agent / Persona: Codex
# Model: GPT-6
# Date: 2026-10-07
# Task / Issue: #6
# Objective: Verify quality dispatch and hidden PTZ process options.
import json
import subprocess
import unittest
from unittest.mock import patch, MagicMock
from console_controls import ControlWorker


class ControlsTests(unittest.TestCase):
    def test_quality_uses_real_local_bridge(self):
        response = MagicMock()
        response.__enter__.return_value.status = 202
        with patch('console_controls.urllib.request.urlopen', return_value=response) as call:
            worker = ControlWorker('quality', 2)
            worker.run()
            request = call.call_args.args[0]
            self.assertEqual(json.loads(request.data), {'clarity': 2})
            self.assertEqual(request.get_header('X-monai-control'), 'desktop')
            self.assertEqual(request.full_url, 'http://127.0.0.1:10001/quality')

    def test_ptz_is_hidden_and_inherits_camera_key(self):
        process = MagicMock()
        process.communicate.return_value = ('', '')
        process.returncode = 0
        process.poll.return_value = 0
        with patch('console_controls.camera_environment', return_value={'MONAI_CAMERA_LOCAL_KEY': 'synthetic'}), patch('console_controls.subprocess.Popen', return_value=process) as start:
            worker = ControlWorker('ptz', 'right', 'bridge.exe', '127.0.0.1')
            worker.run()
            self.assertEqual(start.call_args.kwargs['creationflags'], getattr(subprocess, 'CREATE_NO_WINDOW', 0))
            self.assertEqual(start.call_args.kwargs['env']['MONAI_CAMERA_LOCAL_KEY'], 'synthetic')
            args = start.call_args.args[0]
            self.assertEqual(args[args.index('--value') + 1], '2')
            self.assertIn('--stop-on-stdin', args)
            self.assertEqual(start.call_args.kwargs['stdin'], subprocess.PIPE)

    def test_release_stops_through_stdin_without_killing_motor_stop(self):
        process = MagicMock()
        process.poll.side_effect = [None, 0]
        process.communicate.return_value = ('', '')
        process.returncode = 0
        stdin = process.stdin
        with patch('console_controls.subprocess.Popen', return_value=process):
            worker = ControlWorker('ptz', 'up', 'bridge.exe', '127.0.0.1')
            worker.release()
            worker.run()
            stdin.close.assert_called_once()
            process.terminate.assert_not_called()


if __name__ == '__main__':
    unittest.main()
