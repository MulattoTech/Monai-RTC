# [AI-CONTRIBUTION]
# Agent / Persona: Codex
# Model: GPT-6
# Date: 2026-10-07
# Task / Issue: #6
# Objective: Verify truthful decoder state and bounded worker shutdown.
import threading
import unittest
from unittest.mock import patch

from monai_console import HeartbeatListenerThread, VideoThread
import monai_console


class ConsoleLifecycleTests(unittest.TestCase):
    def test_open_decoder_without_a_frame_never_reports_live(self):
        worker = VideoThread()
        states = []
        worker.connection_signal.connect(lambda connected, message: states.append(connected))

        class EmptyCapture:
            def set(self, *args):
                pass

            def isOpened(self):
                return True

            def read(self):
                worker._run_flag = False
                return False, None

            def release(self):
                pass

        with patch("monai_console.cv2.VideoCapture", return_value=EmptyCapture()) as open_capture, \
             patch.object(VideoThread, "check_rtsp_status", return_value="Initializing decoder"), \
             patch("monai_console.time.sleep"):
            worker.run()
        self.assertTrue(states)
        self.assertNotIn(True, states, "opening a decoder is not decoded video")
        open_capture.assert_called_once_with(
            monai_console.RTSP_URL, monai_console.cv2.CAP_FFMPEG,
            [monai_console.cv2.CAP_PROP_OPEN_TIMEOUT_MSEC, monai_console.DECODER_OPEN_TIMEOUT_MS,
             monai_console.cv2.CAP_PROP_READ_TIMEOUT_MSEC, monai_console.DECODER_READ_TIMEOUT_MS],
        )

    def test_failed_decoder_retry_is_interruptible(self):
        opening = threading.Event()

        class FailedCapture:
            def set(self, *args):
                pass

            def isOpened(self):
                opening.set()
                return False

            def release(self):
                pass

        worker = VideoThread()
        with patch("monai_console.cv2.VideoCapture", return_value=FailedCapture()), \
             patch.object(VideoThread, "check_rtsp_status", return_value="Ingest pending"):
            worker.start()
            try:
                self.assertTrue(opening.wait(2))
                worker.stop()
                self.assertFalse(worker.isRunning(), "retry sleep outlived the stop deadline")
            finally:
                worker.stop()
                worker.wait(3000)

    def test_discovery_stop_finishes_within_window_close_deadline(self):
        receiving = threading.Event()
        real_socket = monai_console.socket.socket

        class ObservedSocket:
            def __init__(self, *args, **kwargs):
                self.socket = real_socket(*args, **kwargs)

            def __getattr__(self, name):
                return getattr(self.socket, name)

            def recvfrom(self, size):
                receiving.set()
                return self.socket.recvfrom(size)

        worker = HeartbeatListenerThread(port=0)
        with patch("monai_console.socket.socket", ObservedSocket):
            worker.start()
            try:
                self.assertTrue(receiving.wait(2), "discovery never entered UDP receive")
                worker.stop()
                self.assertTrue(worker.wait(1000), "discovery outlived the window close deadline")
            finally:
                worker.stop()
                worker.wait(3000)


if __name__ == "__main__":
    unittest.main()
