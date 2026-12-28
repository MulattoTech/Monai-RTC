"""Timed camera detection tests require no camera, audio or Android session."""
import io
import json
import subprocess
import threading
import time
import unittest
from http.client import HTTPConnection
from unittest.mock import Mock, patch

from web_portal import Metadata, Portal, REMOTE_HOST, ThreadingHTTPServer, find_media_tool
from timed_frames import Timeline, command


class TimedFrames(unittest.TestCase):
    def test_only_known_boxes_follow_the_correct_timestamp(self):
        def pts(i):
            return f'[Parsed_showinfo_1 @ 1] n: {i} pts: {i*9000} pts_time:0.{i} duration: 0\n'.encode()

        def entry(data):
            return b'[Parsed_showinfo_1 @ 1] User Data=' + data.hex().encode() + b'\n'

        green = entry(b'0,3:1100,700;7200,8100\0')
        other = entry(b'7,4:500,30;400,800;100,400\0')
        unknown = entry(b'1,8:100,30;500,800\0')
        tracker = Timeline()
        # The first keyframe can carry a backlog from undecodable frames.
        tracker.consume(io.BytesIO(pts(0) + green * 3 + pts(1) + green + pts(2) + other +
                                  pts(3) + entry(b'\0') + pts(4) + green * 2 + pts(5) + unknown))
        self.assertEqual(tracker.at(0), [
            [0, []], [100, [[1100, 700, 7200, 8100]]], [200, [], [[100, 30, 500, 800, [[500, 30], [400, 800], [100, 400]]]]], [300, []],
            [400, [[1100, 700, 7200, 8100]] * 2], [500, []]])
        with patch('timed_frames.time.monotonic', return_value=time.monotonic()+3):
            self.assertEqual(tracker.at(0), [])
            self.assertEqual(tracker.window(0), ([], None))

    def test_empty_and_bounded(self):
        tracker = Timeline()
        self.assertEqual(tracker.at(0), [])
        lines = [f'[Parsed_showinfo_1 @ 1] n: {i} pts: {i*9000} pts_time:0\n'.encode() for i in range(2000)]
        tracker.consume(io.BytesIO(b''.join(lines)))
        self.assertEqual(tracker.at(0), [])
        self.assertLessEqual(len(tracker.at(199000)), 36)
        self.assertEqual(tracker.at(199000)[-1], [199900, []])
        self.assertEqual(tracker.window(0), ([], 199900))

    def test_encoder_preserves_video_time_and_skips_interpolated_frames(self):
        args = command('ffmpeg', 'rtsp://127.0.0.1:8554/test', 'MonaiBabyCamera480')
        for s in ('1/90000', 'vfr', 'pipe:1'):
            self.assertIn(s, args)
        self.assertIn(r'settb=1/90000,showinfo=checksum=0,scale=-2:trunc(min(480\,ih)/2)*2', args[args.index('-vf')+1])
        self.assertNotIn('scale', command('ffmpeg', 'loopback', 'MonaiBabyCameraBrowser')[args.index('-vf')+1])

    def test_timed_encoder_produces_random_access_points_after_startup(self):
        for encoder in ('h264_amf', 'libx264'):
            with self.subTest(encoder=encoder):
                self.check_timed_encoder(encoder)

    def test_quality_profiles_cap_height_without_upscaling(self):
        try:
            ffmpeg, ffprobe = (find_media_tool(tool) for tool in ('ffmpeg', 'ffprobe'))
        except FileNotFoundError:
            self.skipTest('Requires FFmpeg and FFprobe')
        cases = (
            ('MonaiBabyCamera1080', '2560x1440', (1920, 1080)),
            ('MonaiBabyCamera1080', '640x360', (640, 360)),
            ('MonaiBabyCamera480', '1920x1080', (854, 480)),
            ('MonaiBabyCamera480', '640x360', (640, 360)),
        )
        for variant, source, dimensions in cases:
            with self.subTest(variant=variant, source=source):
                args = command(ffmpeg, 'unused', variant, 'libx264')
                encoded = subprocess.check_output([
                    ffmpeg, '-v', 'error', '-f', 'lavfi', '-i', f'color=s={source}:r=10',
                    '-frames:v', '2', *args[args.index('-i') + 2:],
                ], timeout=15)
                result = subprocess.check_output([
                    ffprobe, '-v', 'error', '-select_streams', 'v:0',
                    '-show_entries', 'stream=width,height', '-of', 'json', 'pipe:0',
                ], input=encoded, timeout=10)
                stream = json.loads(result)['streams'][0]
                self.assertEqual((stream['width'], stream['height']), dimensions)

    def check_timed_encoder(self, encoder):
        try:
            ffmpeg, ffprobe = (find_media_tool(tool) for tool in ('ffmpeg', 'ffprobe'))
        except FileNotFoundError:
            self.skipTest('Requires FFmpeg and FFprobe')
        source = [ffmpeg, '-v', 'error', '-f', 'lavfi', '-i', 'color=s=320x180:r=20']
        support = subprocess.run(source + ['-frames:v', '1', '-c:v', encoder, '-f', 'null', '-'],
                                 capture_output=True, timeout=10)
        if support.returncode:
            self.skipTest(f'Requires a working {encoder} encoder')

        args = command(ffmpeg, 'unused', 'MonaiBabyCameraBrowser', encoder)
        media = subprocess.check_output(source + ['-t', '4'] + args[args.index('-i') + 2:], timeout=15)
        result = subprocess.check_output([
            ffprobe, '-v', 'error', '-select_streams', 'v:0', '-show_packets',
            '-show_entries', 'packet=pts_time,flags', '-of', 'json', 'pipe:0',
        ], input=media, timeout=10)
        packets = json.loads(result)['packets']
        self.assertEqual(len(packets), 80)
        key_times = [float(packet['pts_time']) for packet in packets if 'K' in packet['flags']]
        self.assertGreaterEqual(len(key_times), 4, key_times)
        self.assertLessEqual(max(right - left for left, right in zip(key_times, key_times[1:])), 1.1)

    def test_view_scoped_remote_access_and_cleanup(self):
        view = '1a'*16
        with ThreadingHTTPServer(('127.0.0.1', 0), Portal) as server:
            server.metadata = Metadata('unused')
            server.access = Mock()
            thread = threading.Thread(target=server.serve_forever, daemon=True)
            thread.start()

            def read(suffix):
                c = HTTPConnection('127.0.0.1', server.server_port, timeout=3)
                try:
                    c.request('GET', '/api/frames/' + suffix, headers={'Host': REMOTE_HOST, 'Cf-Access-Jwt-Assertion': 'fixture'})
                    r = c.getresponse()
                    return r.status, r.getheader('Cache-Control'), r.read()
                finally:
                    c.close()

            try:
                server.access.expiry.return_value = 0
                self.assertEqual(read(view + '?at=0')[0], 403)
                server.access.expiry.return_value = time.time() + 10
                self.assertEqual(read(view + '?at=0')[0], 404)
                self.assertIsNotNone(server.metadata.views.open(view))
                self.assertIsNone(server.metadata.views.open(view))
                status, cache, data = read(view + '?at=0')
                self.assertEqual(status, 200)
                self.assertIn('no-store', cache)
                self.assertEqual(json.loads(data), {'frames': [], 'latest': None})
                for wrong in ('../detections', view + '?at=-1', view + '?at=0&at=5',
                              view + '?at=1000000000000', 'a'*32+'?at=0'):
                    self.assertEqual(read(wrong)[0], 404)
                server.metadata.views.close(view)
                self.assertEqual(read(view + '?at=0')[0], 404)
            finally:
                server.shutdown()
                server.metadata.close()
