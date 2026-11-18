# [AI-CONTRIBUTION]
# Agent / Persona: Codex
# Model: GPT-6
# Date: 2026-10-07
# Task / Issue: #6
# Objective: Connect native camera quality/PTZ controls with visible outcomes.
import sys
import os
import time
import threading
import datetime
import subprocess
import socket
import json
import cv2
import numpy as np

from PySide6.QtCore import Qt, QThread, Signal, Slot, QTimer, QSize, QUrl
from PySide6.QtGui import QImage, QPixmap, QIcon, QFont, QColor, QPainter, QBrush, QPen, QDesktopServices
from PySide6.QtWidgets import (
    QApplication, QMainWindow, QWidget, QVBoxLayout, QHBoxLayout,
    QLabel, QPushButton, QSlider, QFrame, QGroupBox, QGridLayout,
    QStatusBar, QFileDialog, QMessageBox, QSizePolicy, QComboBox
)

# Target RTSP endpoint
RTSP_URL = "rtsp://127.0.0.1:8554/MonaiBabyCamera"
SNAPSHOT_DIR = r"C:\Users\Dylan\Pictures\MonaiSnapshots"
RECORDING_DIR = r"C:\Users\Dylan\Videos\MonaiRecordings"
CAMERA_IP = os.environ.get("MONAI_CAMERA_HOST", "192.168.1.209")
DECODER_OPEN_TIMEOUT_MS = int(os.environ.get("MONAI_DECODER_OPEN_TIMEOUT_MS", "5000"))
DECODER_READ_TIMEOUT_MS = int(os.environ.get("MONAI_DECODER_READ_TIMEOUT_MS", "5000"))
BRIDGE_EXE = os.environ.get(
    "MONAI_BRIDGE_EXE",
    os.path.join(os.path.dirname(os.path.dirname(os.path.abspath(__file__))), "bridge", "tuya-ipc-terminal", "tuya-ipc-terminal.exe"),
)
from console_status import format_status_badge
from console_controls import ControlWorker
from console_audio import AudioMonitor, AudioDeviceDialog

os.makedirs(SNAPSHOT_DIR, exist_ok=True)
os.makedirs(RECORDING_DIR, exist_ok=True)

# -------------------------------------------------------------
# Dynamic IP Discovery Thread (Listens for Camera Heartbeat UDP 50555)
# -------------------------------------------------------------
class HeartbeatListenerThread(QThread):
    camera_found_signal = Signal(str, str) # ip, dev_id

    def __init__(self, port=50555):
        super().__init__()
        self.port = port
        self._running = True

    def run(self):
        sock = socket.socket(socket.AF_INET, socket.SOCK_DGRAM)
        try:
            sock.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
            sock.setsockopt(socket.SOL_SOCKET, socket.SO_BROADCAST, 1)
            sock.bind(("", self.port))
            # closeEvent waits one second for this worker. Poll frequently
            # enough to observe stop() before the QThread can be destroyed.
            sock.settimeout(0.2)
        except Exception as e:
            print(f"[Discovery] Could not bind UDP {self.port}: {e}")
            sock.close()
            return

        while self._running:
            try:
                data, addr = sock.recvfrom(2048)
                if not data:
                    continue
                try:
                    payload = json.loads(data.decode("utf-8", errors="ignore"))
                    cam_ip = payload.get("ip") or addr[0]
                    dev_id = payload.get("devId", "MonaiBaby")
                    self.camera_found_signal.emit(cam_ip, dev_id)
                except Exception:
                    pass
            except socket.timeout:
                continue
            except Exception:
                time.sleep(1)
        try:
            sock.close()
        except Exception:
            pass

    def stop(self):
        self._running = False

# -------------------------------------------------------------
# Video Receiver Thread (Decodes H.264 asynchronously)
# -------------------------------------------------------------
# [AI-CONTRIBUTION]
# Agent / Persona: Codex
# Model: GPT-6
# Date: 2026-10-07
# Task / Issue: #6
# Objective: Report decoded video truthfully and bound decoder shutdown.
class VideoThread(QThread):
    change_pixmap_signal = Signal(QImage)
    stats_signal = Signal(float, int, int, float) # fps, width, height, average read wait ms
    connection_signal = Signal(bool, str)

    def __init__(self):
        super().__init__()
        self._run_flag = True
        self._stop_event = threading.Event()
        self.recording = False
        self.video_writer = None
        self.record_path = ""

    @staticmethod
    def check_rtsp_status():
        try:
            s = socket.socket(socket.AF_INET, socket.SOCK_STREAM)
            s.settimeout(1.0)
            s.connect(("127.0.0.1", 8554))
            req = (
                f"DESCRIBE {RTSP_URL} RTSP/1.0\r\n"
                "CSeq: 1\r\n"
                "Accept: application/sdp\r\n\r\n"
            )
            s.sendall(req.encode('ascii'))
            res = s.recv(1024).decode('latin1', errors='ignore')
            s.close()
            if "404 Not Found" in res:
                return "MediaMTX Online (8554) • Ingest Pending (404 Not Found: Start Bridge Daemon)"
            elif "200 OK" in res:
                return "Stream Active • Initializing Decoder..."
            elif res:
                first_line = res.split("\r\n")[0]
                return f"MediaMTX: {first_line}"
            return "MediaMTX Connected"
        except ConnectionRefusedError:
            return "MediaMTX Daemon Offline (Port 8554 Not Running)"
        except Exception as e:
            return f"MediaMTX Check: {e}"

    def run(self):
        while self._run_flag:
            diag = self.check_rtsp_status()
            self.connection_signal.emit(False, diag)
            if not self._run_flag:
                break
            cap = cv2.VideoCapture(
                RTSP_URL, cv2.CAP_FFMPEG,
                [cv2.CAP_PROP_OPEN_TIMEOUT_MSEC, DECODER_OPEN_TIMEOUT_MS,
                 cv2.CAP_PROP_READ_TIMEOUT_MSEC, DECODER_READ_TIMEOUT_MS],
            )
            cap.set(cv2.CAP_PROP_BUFFERSIZE, 1)

            if not cap.isOpened():
                cap.release()
                self._stop_event.wait(2)
                continue

            decoded_frame_seen = False
            fps_count = 0
            read_wait_ms = 0.0
            read_count = 0
            start_time = time.time()
            fps = 0.0

            while self._run_flag:
                read_start = time.perf_counter()
                ret, cv_img = cap.read()
                read_wait_ms += (time.perf_counter() - read_start) * 1000.0
                read_count += 1
                if not ret or cv_img is None:
                    self.connection_signal.emit(False, "Stream interrupted; waiting for decoded video")
                    break

                h, w, ch = cv_img.shape
                if not decoded_frame_seen:
                    self.connection_signal.emit(True, "Live Connected")
                    self.stats_signal.emit(0.0, w, h, read_wait_ms / max(read_count, 1))
                    decoded_frame_seen = True
                fps_count += 1
                now = time.time()
                if now - start_time >= 1.0:
                    fps = fps_count / (now - start_time)
                    average_read_wait_ms = read_wait_ms / max(read_count, 1)
                    fps_count = 0
                    read_wait_ms = 0.0
                    read_count = 0
                    start_time = now
                    self.stats_signal.emit(fps, w, h, average_read_wait_ms)

                # Recording handler
                if self.recording:
                    if self.video_writer is None:
                        fourcc = cv2.VideoWriter_fourcc(*'mp4v')
                        self.video_writer = cv2.VideoWriter(self.record_path, fourcc, 25.0, (w, h))
                    self.video_writer.write(cv_img)
                elif self.video_writer is not None:
                    self.video_writer.release()
                    self.video_writer = None

                # Convert BGR to RGB
                rgb_img = cv2.cvtColor(cv_img, cv2.COLOR_BGR2RGB)
                bytes_per_line = ch * w
                qt_img = QImage(rgb_img.data, w, h, bytes_per_line, QImage.Format_RGB888).copy()
                self.change_pixmap_signal.emit(qt_img)

            cap.release()
            if self.video_writer is not None:
                self.video_writer.release()
                self.video_writer = None
            if self._run_flag:
                self._stop_event.wait(1)

    def stop(self):
        self._run_flag = False
        self._stop_event.set()
        self.wait(1000)

    def start_recording(self, path):
        self.record_path = path
        self.recording = True

    def stop_recording(self):
        self.recording = False


# -------------------------------------------------------------
# Main Application Window (Native Qt 6)
# -------------------------------------------------------------
class MonaiConsole(QMainWindow):
    def __init__(self):
        super().__init__()
        self.setWindowTitle("Monai-RTC — Native Cybernetic Console (Qt 6)")
        self.resize(1240, 820)
        self.setMinimumSize(960, 640)

        self.latest_frame = None
        self.is_recording = False
        self.record_start_time = 0
        self.stream_connected = False
        self.stream_height = 0

        self.apply_theme()
        self.init_ui()

        # Start Video Ingestion Thread
        self.thread = VideoThread()
        self.thread.change_pixmap_signal.connect(self.update_image)
        self.thread.stats_signal.connect(self.update_stats)
        self.thread.connection_signal.connect(self.update_connection_status)
        self.thread.start()

        # Start Dynamic IP Auto-Discovery Thread (UDP :50555)
        self.current_camera_ip = None
        self.discovery_thread = HeartbeatListenerThread(port=50555)
        self.discovery_thread.camera_found_signal.connect(self.on_camera_discovered)
        self.discovery_thread.start()

        # Timer for live recording duration counter
        self.rec_timer = QTimer(self)
        self.rec_timer.timeout.connect(self.update_rec_timer)
        self.rec_timer.start(500)

    def apply_theme(self):
        self.setStyleSheet("""
            QMainWindow {
                background-color: #0b0f17;
            }
            QWidget {
                color: #e2e8f0;
                font-family: 'Segoe UI', 'SF Pro Display', Roboto, sans-serif;
            }
            QGroupBox {
                border: 1px solid #1e293b;
                border-radius: 10px;
                margin-top: 14px;
                padding-top: 14px;
                background-color: #111827;
                font-weight: 600;
                font-size: 13px;
                color: #38bdf8;
            }
            QGroupBox::title {
                subcontrol-origin: margin;
                left: 14px;
                padding: 0 6px 0 6px;
            }
            QPushButton {
                background: qlineargradient(x1:0, y1:0, x2:0, y2:1, stop:0 #1e293b, stop:1 #0f172a);
                border: 1px solid #334155;
                border-radius: 8px;
                padding: 8px 16px;
                font-size: 13px;
                font-weight: 600;
                color: #f1f5f9;
            }
            QPushButton:hover {
                background: qlineargradient(x1:0, y1:0, x2:0, y2:1, stop:0 #334155, stop:1 #1e293b);
                border-color: #38bdf8;
                color: #38bdf8;
            }
            QPushButton:pressed {
                background: #0284c7;
                border-color: #0284c7;
                color: #ffffff;
            }
            QPushButton#ptz_btn {
                font-size: 16px;
                font-weight: bold;
                padding: 12px;
                min-width: 50px;
                min-height: 50px;
            }
            QPushButton#rec_btn {
                background: #881337;
                border-color: #f43f5e;
                color: #fff;
            }
            QPushButton#rec_btn:hover {
                background: #e11d48;
                border-color: #fda4af;
            }
            QPushButton#snap_btn {
                background: #064e3b;
                border-color: #10b981;
                color: #fff;
            }
            QPushButton#snap_btn:hover {
                background: #059669;
                border-color: #6ee7b7;
            }
            QLabel {
                font-size: 13px;
            }
            QStatusBar {
                background: #090d16;
                border-top: 1px solid #1e293b;
                font-size: 12px;
                color: #94a3b8;
            }
        """)

    def init_ui(self):
        main_widget = QWidget()
        self.setCentralWidget(main_widget)
        main_layout = QHBoxLayout(main_widget)
        main_layout.setContentsMargins(16, 16, 16, 16)
        main_layout.setSpacing(16)

        # ---------------- Left Panel: Video Feed ----------------
        video_panel = QVBoxLayout()
        video_panel.setSpacing(10)

        # Header Bar
        header_layout = QHBoxLayout()
        title_label = QLabel("👶 Satele's Monai Monitor")
        title_label.setFont(QFont("Segoe UI", 16, QFont.Bold))
        title_label.setStyleSheet("color: #f8fafc;")

        self.status_badge = QLabel("● CONNECTING")
        self.status_badge.setStyleSheet("color: #eab308; font-weight: bold; font-size: 12px;")

        self.stream_info = QLabel("Waiting for decoded video")
        self.stream_info.setStyleSheet("color: #94a3b8; font-size: 12px;")

        header_layout.addWidget(title_label)
        header_layout.addWidget(self.status_badge)
        header_layout.addStretch()
        header_layout.addWidget(self.stream_info)
        video_panel.addLayout(header_layout)

        # Video Viewport
        self.video_label = QLabel("Initializing Hardware Pipeline...")
        self.video_label.setAlignment(Qt.AlignCenter)
        self.video_label.setStyleSheet("""
            background-color: #030712;
            border: 2px solid #1f2937;
            border-radius: 12px;
            color: #64748b;
            font-size: 15px;
        """)
        self.video_label.setSizePolicy(QSizePolicy.Expanding, QSizePolicy.Expanding)
        video_panel.addWidget(self.video_label, 1)

        # Floating Video Controls (under video)
        vid_ctrl_layout = QHBoxLayout()
        self.snap_button = QPushButton("📸 Take Snapshot")
        self.snap_button.setObjectName("snap_btn")
        self.snap_button.clicked.connect(self.take_snapshot)

        self.rec_button = QPushButton("🔴 Start Recording")
        self.rec_button.setObjectName("rec_btn")
        self.rec_button.clicked.connect(self.toggle_recording)

        self.rec_duration_label = QLabel("")
        self.rec_duration_label.setStyleSheet("color: #f43f5e; font-weight: bold;")

        vid_ctrl_layout.addWidget(self.snap_button)
        vid_ctrl_layout.addWidget(self.rec_button)
        vid_ctrl_layout.addWidget(self.rec_duration_label)
        vid_ctrl_layout.addStretch()

        self.hd_toggle = QComboBox()
        for label, clarity in [('480p camera', 2), ('1080p camera', 4), ('4K camera', 8)]:
            self.hd_toggle.addItem(label, clarity)
        self.hd_toggle.setCurrentIndex(2)
        self.hd_toggle.setToolTip('Changes the camera for every viewer. The LIVE badge shows the actual decoded resolution.')
        self.hd_toggle.currentIndexChanged.connect(self.toggle_resolution)
        vid_ctrl_layout.addWidget(self.hd_toggle)

        video_panel.addLayout(vid_ctrl_layout)
        main_layout.addLayout(video_panel, 7)

        # ---------------- Right Panel: Cybernetic Controls ----------------
        right_panel = QVBoxLayout()
        right_panel.setSpacing(14)

        # Group 1: PTZ Camera Control
        ptz_box = QGroupBox("PTZ Navigation")
        ptz_layout = QGridLayout()
        ptz_layout.setSpacing(8)

        self.btn_up = QPushButton("▲")
        self.btn_up.setObjectName("ptz_btn")
        self.btn_up.pressed.connect(lambda: self.send_ptz("up"))
        self.btn_up.released.connect(self.release_ptz)

        self.btn_down = QPushButton("▼")
        self.btn_down.setObjectName("ptz_btn")
        self.btn_down.pressed.connect(lambda: self.send_ptz("down"))
        self.btn_down.released.connect(self.release_ptz)

        self.btn_left = QPushButton("◀")
        self.btn_left.setObjectName("ptz_btn")
        self.btn_left.pressed.connect(lambda: self.send_ptz("left"))
        self.btn_left.released.connect(self.release_ptz)

        self.btn_right = QPushButton("▶")
        self.btn_right.setObjectName("ptz_btn")
        self.btn_right.pressed.connect(lambda: self.send_ptz("right"))
        self.btn_right.released.connect(self.release_ptz)

        self.btn_home = QPushButton("⌂")
        self.btn_home.setObjectName("ptz_btn")
        self.btn_home.setStyleSheet("background: #0369a1; border-color: #38bdf8;")
        self.btn_home.clicked.connect(lambda: self.send_ptz("home"))
        self.btn_home.setEnabled(False)
        self.btn_home.setToolTip("No verified home-position DP mapping is available.")

        ptz_layout.addWidget(self.btn_up, 0, 1)
        ptz_layout.addWidget(self.btn_left, 1, 0)
        ptz_layout.addWidget(self.btn_home, 1, 1)
        ptz_layout.addWidget(self.btn_right, 1, 2)
        ptz_layout.addWidget(self.btn_down, 2, 1)

        ptz_box.setLayout(ptz_layout)
        right_panel.addWidget(ptz_box)

        # Group 2: Audio & Monitoring
        audio_box = QGroupBox("Audio & Hardware")
        audio_layout = QVBoxLayout()

        self.audio_btn = QPushButton("🔇 Audio Listen: MUTE")
        self.audio_btn.clicked.connect(self.toggle_audio)
        audio_layout.addWidget(self.audio_btn)
        self.audio_monitor = AudioMonitor(RTSP_URL, self)
        self.audio_monitor.state.connect(self.audio_state)
        self.listen_gain = QSlider(Qt.Orientation.Horizontal)
        self.listen_gain.setRange(0, 24)
        self.listen_gain.setValue(12)
        self.listen_gain.setToolTip('Listening gain in dB, with a limiter')
        self.gain_label = QLabel('Listen gain: +12 dB')
        self.listen_gain.valueChanged.connect(self.set_listen_gain)
        audio_layout.addWidget(self.gain_label)
        audio_layout.addWidget(self.listen_gain)
        self.audio_settings_btn = QPushButton('Audio devices…')
        self.audio_settings_btn.clicked.connect(self.audio_settings)
        audio_layout.addWidget(self.audio_settings_btn)

        self.lullaby_btn = QPushButton("🎵 Lullabies · not available yet")
        self.lullaby_btn.setEnabled(False)
        self.lullaby_btn.setToolTip("Music selection and camera playback are not available yet.")
        self.lullaby_btn.clicked.connect(self.trigger_lullaby)
        audio_layout.addWidget(self.lullaby_btn)

        audio_box.setLayout(audio_layout)
        right_panel.addWidget(audio_box)

        # Group 3: Device Diagnostics
        diag_box = QGroupBox("Network Telemetry")
        diag_layout = QVBoxLayout()
        diag_layout.setSpacing(6)

        self.cam_ip_label = QLabel("<b>Camera Host:</b> <span style='color:#38bdf8;'>Auto-Discovering (UDP :50555)...</span>")
        diag_layout.addWidget(self.cam_ip_label)
        diag_layout.addWidget(QLabel("<b>Protocol:</b> Tuya WebRTC P2P (UDP)"))
        diag_layout.addWidget(QLabel("<b>RTSP Port:</b> 8554 (MediaMTX)"))
        diag_layout.addWidget(QLabel("<b>WebRTC Port:</b> 9889 (MediaMTX)"))

        self.latency_label = QLabel("<b>Frame Read Wait:</b> measuring…")
        diag_layout.addWidget(self.latency_label)

        open_web_btn = QPushButton("🌐 Open Web Portal")
        open_web_btn.clicked.connect(lambda: QDesktopServices.openUrl(QUrl("http://MulattoTechBox/camera.html")))
        diag_layout.addWidget(open_web_btn)

        diag_box.setLayout(diag_layout)
        right_panel.addWidget(diag_box)

        right_panel.addStretch()
        main_layout.addLayout(right_panel, 3)

        # Status Bar
        self.statusBar().showMessage("Ready — Monai Baby Camera Hardware Engine Active")

    @Slot(QImage)
    def update_image(self, qt_img):
        self.latest_frame = qt_img
        pixmap = QPixmap.fromImage(qt_img)
        # Scaled smoothly keeping aspect ratio
        scaled = pixmap.scaled(self.video_label.size(), Qt.KeepAspectRatio, Qt.SmoothTransformation)
        self.video_label.setPixmap(scaled)

    # [AI-CONTRIBUTION]
    # Agent / Persona: Codex
    # Model: gpt-6.1-sol
    # Date: 2026-10-06
    # Task / Issue: #6
    # Objective: Display live resolution and frame-read telemetry in the HUD.
    @Slot(float, int, int, float)
    def update_stats(self, fps, w, h, read_wait_ms):
        self.stream_height = h
        self.stream_info.setText(f"{w}x{h} • {fps:.1f} FPS")
        self.latency_label.setText(f"<b>Frame Read Wait:</b> {read_wait_ms:.1f} ms (glass-to-glass unmeasured)")
        if self.stream_connected:
            self.status_badge.setText(format_status_badge(True, h))

    @Slot(bool, str)
    def update_connection_status(self, is_connected, msg):
        self.stream_connected = is_connected
        if not is_connected:
            self.stream_height = 0
            self.video_label.setPixmap(QPixmap())
            self.video_label.setText(
                f"⚠️ {msg}\n\n"
                f"RTSP Target: {RTSP_URL}\n"
                "Ingest Pipeline: 127.0.0.1:10000 (HEVC RTP)\n\n"
                "To start the camera stream bridge in a separate terminal:\n"
                "  cd C:\\Tools\\Dev\\Monai-RTC\n"
                "  .\\start_bridge.ps1"
            )
        self.status_badge.setText(format_status_badge(is_connected, self.stream_height, msg))
        if is_connected:
            self.status_badge.setStyleSheet("color: #10b981; font-weight: bold; font-size: 12px;")
        else:
            self.status_badge.setStyleSheet("color: #eab308; font-weight: bold; font-size: 12px;")

    def take_snapshot(self):
        if self.latest_frame is None:
            return
        ts = datetime.datetime.now().strftime("%Y%m%d_%H%M%S")
        filename = os.path.join(SNAPSHOT_DIR, f"Monai_Snapshot_{ts}.png")
        self.latest_frame.save(filename, "PNG")
        self.statusBar().showMessage(f"Snapshot saved: {filename}", 4000)

    def toggle_recording(self):
        if not self.is_recording:
            ts = datetime.datetime.now().strftime("%Y%m%d_%H%M%S")
            filename = os.path.join(RECORDING_DIR, f"Monai_Recording_{ts}.mp4")
            self.thread.start_recording(filename)
            self.is_recording = True
            self.hd_toggle.setEnabled(False)
            self.record_start_time = time.time()
            self.rec_button.setText("⏹ Stop Recording")
            self.rec_button.setStyleSheet("background: #be123c; border-color: #fda4af;")
            self.statusBar().showMessage(f"Recording started: {filename}", 4000)
        else:
            self.thread.stop_recording()
            self.is_recording = False
            self.hd_toggle.setEnabled(True)
            self.rec_button.setText("🔴 Start Recording")
            self.rec_button.setStyleSheet("")
            self.rec_duration_label.setText("")
            self.statusBar().showMessage("Recording saved to disk", 4000)

    def update_rec_timer(self):
        if self.is_recording:
            elapsed = int(time.time() - self.record_start_time)
            mins = elapsed // 60
            secs = elapsed % 60
            self.rec_duration_label.setText(f"● REC {mins:02d}:{secs:02d}")

    # [AI-CONTRIBUTION]
    # Agent / Persona: Codex
    # Model: gpt-6.1-sol
    # Date: 2026-10-07
    # Task / Issue: #6
    # Objective: Send camera PTZ DP values directly over Tuya LAN without ADB.
    def start_control(self, operation, value):
        if getattr(self, 'control_worker', None) is not None and self.control_worker.isRunning():
            self.statusBar().showMessage('A camera command is still pending', 3000)
            return
        if operation == 'quality' and self.is_recording:
            self.statusBar().showMessage('Stop recording before changing camera resolution', 5000)
            return
        self.control_worker = ControlWorker(operation, value, BRIDGE_EXE, CAMERA_IP, self)
        self.control_worker.completed.connect(self.control_finished)
        self.hd_toggle.setEnabled(False)
        self.control_worker.start()
        self.statusBar().showMessage('Sending camera command…')

    @Slot(bool, str)
    def control_finished(self, success, message):
        self.hd_toggle.setEnabled(not self.is_recording)
        self.statusBar().showMessage(message, 8000)

    def send_ptz(self, direction):
        if direction not in ('up', 'right', 'down', 'left'):
            self.statusBar().showMessage('Home position is not yet mapped for this camera', 4000)
            return
        self.start_control('ptz', direction)

    def toggle_resolution(self, index=None):
        self.start_control('quality', self.hd_toggle.currentData())

    def release_ptz(self):
        worker = getattr(self, 'control_worker', None)
        if worker is not None and worker.operation == 'ptz':
            worker.release()

    def toggle_audio(self):
        try:
            if self.audio_monitor.worker is not None:
                self.audio_monitor.stop()
                self.audio_btn.setText('🔇 Audio Listen: MUTE')
            else:
                self.audio_btn.setText('Audio Listen: connecting…')
                self.audio_monitor.start()
        except Exception as error:
            self.statusBar().showMessage(f'Audio: {error}', 8000)

    @Slot(bool, str)
    def audio_state(self, active, message):
        self.audio_btn.setText('🔊 Audio Listen: ON' if active else '🔇 Audio Listen: MUTE')
        self.statusBar().showMessage(message, 6000)

    def set_listen_gain(self, db):
        self.audio_monitor.gain = 10 ** (db / 20)
        self.gain_label.setText(f'Listen gain: +{db} dB')

    def audio_settings(self):
        dialog = AudioDeviceDialog(self)
        if dialog.exec() and self.audio_monitor.worker is not None:
            self.audio_monitor.start()

    def trigger_lullaby(self):
        self.statusBar().showMessage("Lullaby DP 248 control is not implemented yet", 5000)

    @Slot(str, str)
    def on_camera_discovered(self, cam_ip, dev_id):
        if cam_ip != self.current_camera_ip:
            self.current_camera_ip = cam_ip
            self.cam_ip_label.setText(f"<b>Camera Host:</b> <span style='color:#10b981; font-weight:bold;'>{cam_ip} (Auto-Discovered)</span>")
            self.statusBar().showMessage(f"● Camera Auto-Discovered on LAN: {cam_ip} ({dev_id})", 8000)

    def closeEvent(self, event):
        if getattr(self, "control_worker", None) is not None:
            self.control_worker.stop()
            if not self.control_worker.wait(11000):
                self.statusBar().showMessage('Waiting for camera control to stop safely')
                event.ignore()
                return
        try:
            self.audio_monitor.stop()
        except RuntimeError as error:
            self.statusBar().showMessage(str(error), 8000)
            event.ignore()
            return
        self.thread.stop()
        if hasattr(self, 'discovery_thread'):
            self.discovery_thread.stop()
            self.discovery_thread.wait(1000)
        self.thread.wait(1000)
        event.accept()

def main():
    app = QApplication(sys.argv)
    app.setApplicationName("MonaiBabyConsole")
    window = MonaiConsole()
    window.show()
    sys.exit(app.exec())

if __name__ == "__main__":
    main()
