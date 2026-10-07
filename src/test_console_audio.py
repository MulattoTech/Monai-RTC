# [AI-CONTRIBUTION] Agent: Codex; Model: GPT-6; Date: 2026-10-07
import unittest
import numpy as np
from PySide6.QtMultimedia import QtAudio
from console_audio import QAudio
from console_audio import amplify_pcm, pcm_format, PCMQueue

class AudioTests(unittest.TestCase):
    def test_sink_state_uses_current_qt_audio_enum_namespace(self):
        # PySide6 exposes legacy QAudio enums that compare unequal to the
        # QtAudio enums returned by QAudioSink.state()/error().
        self.assertIs(QAudio.State, QtAudio.State)
        self.assertIs(QAudio.Error, QtAudio.Error)

    def test_pcm_queue_preserves_partial_writes_and_order(self):
        queue = PCMQueue()
        queue.append(b'1234')
        queue.append(b'5678')
        self.assertEqual(queue.peek(3), b'12')
        queue.consume(2)
        self.assertEqual(queue.peek(20), b'345678')
        self.assertEqual(queue.peek(0), b'')

    def test_gain_amplifies_quiet_signal_and_bounds_loud_samples(self):
        source = np.array([100,-100,32000,-32000], dtype='<i2').tobytes()
        out = np.frombuffer(amplify_pcm(source, 4), dtype='<i2')
        self.assertTrue(390 <= out[0] <= 400)
        self.assertTrue(-400 <= out[1] <= -390)
        self.assertTrue(0 < out[2] < 32767)
        self.assertTrue(-32768 < out[3] < 0)

    def test_pcm_format_matches_verified_camera(self):
        fmt = pcm_format()
        self.assertEqual((fmt.sampleRate(),fmt.channelCount(),fmt.bytesPerSample()),(16000,1,2))
