"""Guardian regressions without opening ports, viewing footage, or starting processes."""
import io
import json
from pathlib import Path
import runpy
import tempfile
import unittest
from unittest.mock import Mock, patch


with patch("os.makedirs"):
    guardian_module = runpy.run_path(str(Path(__file__).resolve().parents[1] / "monai_guardian.pyw"))
    Guardian = guardian_module["CameraGuardian"]


class GuardianTest(unittest.TestCase):
    def test_cold_start_waits_for_rtsp_and_restarts_a_stalled_media_process(self):
        for slow_start, expected_restarts, expected_bridge_start in (
            (True, [], [16]),
            (False, [21], [27]),
        ):
            with self.subTest(slow_start=slow_start):
                guard = Guardian()
                guard.start_heartbeat_listener = Mock()
                guard.start_mdns_responder = Mock()
                clock = 0
                media_starts, restarts, bridge_starts = [], [], []

                def sleep(seconds):
                    nonlocal clock
                    clock += seconds
                    if clock >= 33:
                        guard.running = False

                def start_media():
                    media_starts.append(clock)
                    guard.mediamtx_started_at = clock
                    guard.p_mediamtx = Mock()
                    guard.p_mediamtx.poll.return_value = None

                def start_bridge():
                    bridge_starts.append(clock)
                    guard.p_bridge = Mock()
                    guard.p_bridge.poll.return_value = None

                def port_open(host, port, timeout=None):
                    if port != 8554:
                        return True
                    if slow_start:
                        return clock >= 12
                    return len(media_starts) > 1 and clock >= media_starts[-1] + 2

                guard.start_mediamtx = start_media
                guard.stop_mediamtx = lambda: restarts.append(clock)
                guard.start_bridge = start_bridge
                guard.is_port_open = port_open
                guard.check_stream_health = lambda: (True, clock)
                with patch.dict(guard.run.__globals__, {"log": Mock()}), patch("time.sleep", sleep), \
                        patch("time.monotonic", lambda: clock):
                    guard.run()
                self.assertEqual(restarts, expected_restarts)
                self.assertEqual(bridge_starts, expected_bridge_start)

    def test_bridge_logs_preserve_legacy_file_and_rotate_recent_output(self):
        with tempfile.TemporaryDirectory() as directory:
            path = Path(directory) / "bridge.log"
            legacy = b"previous outage\n" * 25
            path.write_bytes(legacy)
            handler = guardian_module["bridge_log_handler"](path, limit=90)
            try:
                pipe = io.BytesIO(b"".join(
                    f"line {i:03} from the bridge\r\n".encode() for i in range(32)
                ))
                guardian_module["drain_bridge_log"](pipe, handler)
                self.assertTrue(pipe.closed)
            finally:
                handler.close()
            archives = list(path.parent.glob("bridge.log.archive-*"))
            self.assertEqual(len(archives), 1)
            self.assertEqual(archives[0].read_bytes(), legacy)
            self.assertEqual(sorted(item.name for item in path.parent.iterdir() if item not in archives),
                             ["bridge.log", "bridge.log.1", "bridge.log.2"])
            self.assertTrue(all(item.stat().st_size <= 90 for item in path.parent.iterdir()
                                if item not in archives))
            self.assertIn("line 031 from the bridge", path.read_text(encoding="utf-8"))

    def supervise(self, samples):
        return len(self.supervisor_restart_samples(samples))

    def supervisor_restart_samples(self, samples):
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
        observed = 0
        restarts = []
        guard.stop_bridge.side_effect = lambda: restarts.append(observed)

        def next_sample():
            nonlocal observed
            i, result = next(data)
            observed = i
            if i == len(samples):
                guard.running = False
            return result

        guard.check_stream_health = next_sample
        with patch.dict(guard.run.__globals__, {"log": Mock()}), patch("time.sleep"):
            guard.run()
        guard.stop_mediamtx.assert_not_called()
        return restarts

    def test_counter_restarts_at_zero_or_lower_nonzero_after_reconnect(self):
        for reset in ([0], [11], [0, 0, 0, 0, 0]):
            samples = [(True, n) for n in [900000000, *reset, *range(100, 1300, 100)]]
            self.assertEqual(self.supervise(samples), 0)

    def test_real_stall_restarts_once_then_accepts_new_counter(self):
        samples = [(True, 900000000)] * 7 + [(True, n) for n in range(100, 1300, 100)]
        self.assertEqual(self.supervise(samples), 1)
        self.assertEqual(self.supervise([(False, 0)] * 6), 1)

    def test_sustained_outage_leaves_the_native_retry_loop_running_longer(self):
        self.assertEqual(
            self.supervisor_restart_samples([(False, 0)] * 66),
            [6, 18, 42, 66],
        )

    def test_stable_video_restores_fast_watchdog(self):
        offline = (False, 0)
        self.assertEqual(
            self.supervisor_restart_samples([offline] * 6 + [(True, 10), (True, 20), (True, 30)] + [offline] * 6),
            [6, 15],
        )
        self.assertEqual(
            self.supervisor_restart_samples([offline] * 6 + [(True, 10)] + [offline] * 12),
            [6, 19],
        )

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
