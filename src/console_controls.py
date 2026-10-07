# [AI-CONTRIBUTION]
# Agent / Persona: Codex
# Model: GPT-6
# Date: 2026-10-07
# Task / Issue: #6
# Objective: Run native controls without terminal popups and report real outcomes.
import json
import os
import subprocess
import threading
import time
import urllib.request

from PySide6.QtCore import QThread, Signal


def camera_environment():
    env = os.environ.copy()
    if os.name == 'nt' and not env.get('MONAI_CAMERA_LOCAL_KEY'):
        import winreg
        try:
            with winreg.OpenKey(winreg.HKEY_CURRENT_USER, 'Environment') as key:
                env['MONAI_CAMERA_LOCAL_KEY'] = winreg.QueryValueEx(key, 'MONAI_CAMERA_LOCAL_KEY')[0]
        except OSError:
            pass
    return env


class ControlWorker(QThread):
    completed = Signal(bool, str)

    def __init__(self, operation, value, binary='', camera_ip='', parent=None):
        super().__init__(parent)
        self.operation, self.value = operation, value
        self.binary, self.camera_ip = binary, camera_ip
        self.process = None
        self.released = threading.Event()

    def run(self):
        try:
            if self.isInterruptionRequested():
                return
            if self.operation == 'quality':
                request = urllib.request.Request(
                    'http://127.0.0.1:10001/quality',
                    json.dumps({'clarity': self.value}).encode(),
                    {'Content-Type': 'application/json', 'X-Monai-Control': 'desktop'}, method='POST')
                with urllib.request.urlopen(request, timeout=3) as response:
                    if response.status != 202:
                        raise RuntimeError('Bridge rejected the quality request')
                self.completed.emit(True, 'Camera quality requested; waiting for decoded resolution')
            else:
                direction = {'up': '0', 'right': '2', 'down': '4', 'left': '6'}[self.value]
                self.process = subprocess.Popen(
                    [self.binary, 'rtsp', 'ptz', '--camera-ip', self.camera_ip,
                     '--dp-id', '119', '--value', direction, '--duration', '1500ms', '--stop-on-stdin'],
                    env=camera_environment(), stdin=subprocess.PIPE, stdout=subprocess.PIPE, stderr=subprocess.PIPE,
                    creationflags=getattr(subprocess, 'CREATE_NO_WINDOW', 0), text=True)
                while self.process.poll() is None:
                    if (self.released.is_set() or self.isInterruptionRequested()) and self.process.stdin:
                        # EOF asks the native process to stop the motor before exit.
                        # Killing it here would skip that essential stop command.
                        self.process.stdin.close()
                        self.process.stdin = None
                    time.sleep(0.02)
                _, stderr = self.process.communicate()
                if self.process.returncode:
                    raise RuntimeError((stderr.strip().splitlines() or ['Native control failed'])[0][:220])
                self.completed.emit(True, f'Camera acknowledged PTZ {self.value} and STOP')
        except Exception as error:
            self.completed.emit(False, f'Control failed: {error}')

    def stop(self):
        self.released.set()
        self.requestInterruption()

    def release(self):
        self.released.set()
