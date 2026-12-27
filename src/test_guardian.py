"""Guardian regressions without opening ports, viewing footage, or starting processes."""
import json
from pathlib import Path
import runpy
import unittest
from unittest.mock import Mock, patch


with patch("os.makedirs"):
    Guardian = runpy.run_path(str(Path(__file__).resolve().parents[1] / "monai_guardian.pyw"))["CameraGuardian"]


class GuardianTest(unittest.TestCase):
    def supervise(self, samples):
        guard = Guardian()
        guard.start_heartbeat_listener = Mock()
        guard.start_mdns_responder = Mock()
        guard.start_mediamtx = Mock()
        guard.stop_mediamtx = Mock()
        guard.start_bridge = Mock()
        guard.stop_bridge = Mock()
        guard.is_port_open = Mock(return_value=True)
        guard.p_bridge = Mock()
        guard.p_bridge.poll.return_value = None
        guard.p_mediamtx = Mock()
        guard.p_mediamtx.poll.return_value = None
        data = iter(enumerate(samples, 1))

        def next_sample():
            i, result = next(data)
            if i == len(samples):
                guard.running = False
            return result

        guard.check_stream_health = next_sample
        with patch.dict(guard.run.__globals__, {"log": Mock()}), patch("time.sleep"):
            guard.run()
        guard.stop_mediamtx.assert_not_called()
        return guard.stop_bridge.call_count

    def test_counter_restarts_at_zero_or_lower_nonzero_after_reconnect(self):
        for reset in ([0], [11], [0, 0, 0, 0, 0]):
            samples = [(True, n) for n in [900000000, *reset, *range(100, 1300, 100)]]
            self.assertEqual(self.supervise(samples), 0)

    def test_real_stall_restarts_once_then_accepts_new_counter(self):
        samples = [(True, 900000000)] * 7 + [(True, n) for n in range(100, 1300, 100)]
        self.assertEqual(self.supervise(samples), 1)
        self.assertEqual(self.supervise([(False, 0)] * 6), 1)

    def test_missing_admin_api_is_not_evidence_of_a_stalled_camera(self):
        with patch("urllib.request.urlopen", side_effect=OSError):
            self.assertIsNone(Guardian().check_stream_health())
        self.assertEqual(self.supervise([(True, 500)] + [None] * 8 + [(True, 900)]), 0)

    def test_uses_ready_flag_instead_of_connected_ingest(self):
        with patch("urllib.request.urlopen") as opened:
            reply = opened.return_value.__enter__.return_value
            reply.status = 200
            for ready in (True, False):
                reply.read.return_value = json.dumps({"items": [
                    {"name": "MonaiBabyCamera", "online": True, "ready": ready, "bytesReceived": 87}
                ]}).encode()
                self.assertEqual(Guardian().check_stream_health(), (ready, 87))
