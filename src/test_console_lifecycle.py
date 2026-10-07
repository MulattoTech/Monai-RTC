import threading
import unittest
from unittest.mock import patch

from monai_console import HeartbeatListenerThread
import monai_console


class ConsoleLifecycleTests(unittest.TestCase):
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
