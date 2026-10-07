# [AI-CONTRIBUTION] Agent: Codex; Model: GPT-6; Date: 2026-10-07
# Objective: Play real camera PCM through selectable Qt audio devices with gain.
import subprocess
import threading
import numpy as np
from PySide6.QtCore import QObject, QThread, Signal, Slot, QSettings, QTimer
from PySide6.QtMultimedia import QMediaDevices, QAudioFormat, QAudioSink, QtAudio as QAudio
from PySide6.QtWidgets import QDialog, QFormLayout, QComboBox, QDialogButtonBox
from media_tools import find_media_tool


def pcm_format():
    fmt = QAudioFormat()
    fmt.setSampleRate(16000)
    fmt.setChannelCount(1)
    fmt.setSampleFormat(QAudioFormat.SampleFormat.Int16)
    return fmt


def selected_device(kind):
    settings = QSettings('Monai-RTC', 'Console')
    devices = QMediaDevices.audioInputs() if kind == 'microphone' else QMediaDevices.audioOutputs()
    wanted = settings.value(kind, '')
    for device in devices:
        if bytes(device.id()).hex() == wanted:
            return device
    return QMediaDevices.defaultAudioInput() if kind == 'microphone' else QMediaDevices.defaultAudioOutput()


def amplify_pcm(data, gain):
    samples = np.frombuffer(data, dtype='<i2').astype(np.float32)
    # A bounded soft limiter prevents amplified transients from wrapping or
    # hard clipping. There is no synthetic stereo or echo/reverb processing.
    limit = 32767 * 0.95
    return (limit * np.tanh(samples * gain / limit)).astype('<i2').tobytes()


class PCMQueue:
    def __init__(self):
        self.buffer = bytearray()

    def append(self, data):
        self.buffer.extend(data)

    def peek(self, capacity):
        count = min(len(self.buffer), max(0, capacity)) & ~1
        return bytes(self.buffer[:count])

    def consume(self, count):
        del self.buffer[:count]


class AudioDeviceDialog(QDialog):
    def __init__(self, parent=None):
        super().__init__(parent)
        self.setWindowTitle('Audio devices')
        layout = QFormLayout(self)
        self.selectors = {}
        for kind, label, devices in [('microphone', 'Microphone', QMediaDevices.audioInputs()),
                                     ('speaker', 'Listen output', QMediaDevices.audioOutputs())]:
            combo = QComboBox()
            combo.addItem('Windows default', '')
            for device in devices:
                combo.addItem(device.description(), bytes(device.id()).hex())
            index = combo.findData(QSettings('Monai-RTC', 'Console').value(kind, ''))
            combo.setCurrentIndex(max(0, index))
            self.selectors[kind] = combo
            layout.addRow(label, combo)
        buttons = QDialogButtonBox(QDialogButtonBox.StandardButton.Ok | QDialogButtonBox.StandardButton.Cancel)
        buttons.accepted.connect(self.accept)
        buttons.rejected.connect(self.reject)
        layout.addRow(buttons)

    def accept(self):
        settings = QSettings('Monai-RTC', 'Console')
        for kind, combo in self.selectors.items():
            settings.setValue(kind, combo.currentData())
        super().accept()


class AudioDecodeWorker(QThread):
    pcm = Signal(bytes)
    error = Signal(str)

    def __init__(self, url, parent=None):
        super().__init__(parent)
        self.url = url
        self.process = None
        self.stopping = threading.Event()

    def run(self):
        try:
            self.process = subprocess.Popen(
                [find_media_tool('ffmpeg'), '-nostdin', '-hide_banner', '-loglevel', 'error',
                 '-rtsp_transport', 'tcp', '-timeout', '3000000',
                 '-analyzeduration', '500000', '-probesize', '32768', '-i', self.url,
                 '-vn', '-map', '0:a:0', '-ar', '16000', '-ac', '1', '-f', 's16le', 'pipe:1'],
                stdout=subprocess.PIPE, stderr=subprocess.DEVNULL,
                creationflags=getattr(subprocess, 'CREATE_NO_WINDOW', 0))
            while not self.stopping.is_set():
                pcm = self.process.stdout.read(1024)
                if not pcm:
                    break
                self.pcm.emit(pcm)
            if not self.stopping.is_set():
                self.error.emit('Camera audio disconnected; turn listening on to reconnect')
        except Exception as error:
            self.error.emit(str(error))
        finally:
            if self.process:
                if self.process.poll() is None:
                    self.process.terminate()
                try:
                    self.process.wait(timeout=3)
                except subprocess.TimeoutExpired:
                    self.process.kill()
                    self.process.wait(timeout=1)

    def stop(self):
        self.stopping.set()
        if self.process and self.process.poll() is None:
            self.process.terminate()
        return self.wait(4000)


class AudioMonitor(QObject):
    state = Signal(bool, str)

    def __init__(self, url, parent=None):
        super().__init__(parent)
        self.url, self.worker, self.sink, self.output = url, None, None, None
        self.gain = 4.0
        self.active = False
        self.queue = PCMQueue()
        self.written_bytes = 0
        self.overruns = 0
        self.pump = QTimer(self)
        self.pump.setInterval(10)
        self.pump.timeout.connect(self.drain)

    def start(self):
        self.stop()
        device = selected_device('speaker')
        fmt = pcm_format()
        if device.isNull() or not device.isFormatSupported(fmt):
            raise RuntimeError('Choose an output device supporting 16 kHz mono PCM')
        self.sink = QAudioSink(device, fmt, self)
        # Read the current state in a no-argument slot: some PySide6 builds
        # retain a legacy QAudio::State signal type that cannot be converted.
        self.sink.stateChanged.connect(self.sink_state)
        self.sink.setBufferSize(6400)
        self.output = self.sink.start()
        if self.output is None:
            raise RuntimeError('Could not open the selected audio output')
        self.worker = AudioDecodeWorker(self.url, self)
        self.worker.pcm.connect(self.play)
        self.worker.error.connect(self.failed)
        self.worker.start()
        self.pump.start()
        self.state.emit(False, 'Opening camera audio…')

    def play(self, pcm):
        if self.output is None:
            return
        self.queue.append(amplify_pcm(pcm, self.gain))
        if len(self.queue.buffer) > 32000:
            # Bound latency on a broken/stalled output; this is an explicit
            # reported recovery, not a silent drop whenever a chunk won't fit.
            self.overruns += 1
            self.queue.consume(len(self.queue.buffer) - 6400)
            self.state.emit(False, 'Audio output fell behind; resynchronizing')
        self.drain()

    def drain(self):
        if self.output is None:
            return
        data = self.queue.peek(self.sink.bytesFree())
        if data:
            written = self.output.write(data)
            if written < 0:
                self.failed('The selected audio output rejected PCM data')
                return
            self.queue.consume(written)
            self.written_bytes += written
        if not self.active and self.written_bytes and self.sink.state() == QAudio.State.ActiveState:
            self.active = True
            self.state.emit(True, 'Listening to camera · PCM 16 kHz mono')

    @Slot()
    def sink_state(self):
        if self.output is not None and self.sink.state() == QAudio.State.StoppedState and self.sink.error() != QAudio.Error.NoError:
            self.failed(f'Audio output stopped: {self.sink.error().name}')

    def failed(self, message):
        try:
            self.stop()
        except RuntimeError as error:
            message += f'; {error}'
        self.state.emit(False, message)

    def stop(self):
        self.active = False
        self.pump.stop()
        self.output = None
        self.queue = PCMQueue()
        self.written_bytes = 0
        stopped = True
        if self.worker:
            stopped = self.worker.stop()
            if stopped:
                self.worker.deleteLater()
                self.worker = None
        if self.sink:
            self.sink.stop()
            self.sink.deleteLater()
            self.sink = None
        if not stopped:
            raise RuntimeError('Audio decoder did not stop')
