"""Pair the camera's HEVC detection messages with presentation times in a single HTTP stream."""
from collections import deque
import re
import threading
import time


# The paired Android renderer selects blue from palette index 4, independent
# of the first field. Only the observed 0,3 record qualifies as a baby target.
DETECTION = re.compile(rb'(0,3|\d{1,5},4):(\d{1,5},\d{1,5}(?:;\d{1,5},\d{1,5}){1,15})')
FRAME = re.compile(rb'\bn:\s*(\d{1,12})\s+pts:\s*(-?\d{1,15})\s')
USER_DATA = re.compile(rb'User Data=([a-fA-F0-9]{2,2048})\s*$')


def camera_detections(data):
    """Keep two-corner rectangles and preserve the app's closed point outlines."""
    green, blue = [], []
    if not data.endswith(bytes([0])) or len(data) > 1024:
        return green, blue
    for record in data[:-1].split(b'|')[:32]:
        match = DETECTION.fullmatch(record)
        if not match:
            continue
        label, coordinates = match.groups()
        points = [list(map(int, point.split(b','))) for point in coordinates.split(b';')]
        xs, ys = zip(*points)
        left, top, right, bottom = min(xs), min(ys), max(xs), max(ys)
        if not (0 <= left < right <= 10000 and 0 <= top < bottom <= 10000):
            continue
        outline = [left, top, right, bottom]
        if len(points) > 2:
            outline.append(points)
        (green if label == b'0,3' else blue).append(outline)
    return green, blue


def command(ffmpeg, stream, variant, encoder='h264_amf'):
    """No B-frames, duplicate frames or wall-clock offsets between metadata and MP4."""
    small = variant == 'MonaiBabyCamera480'
    rate = '1200k' if small else '6M'
    filters = 'settb=1/90000,showinfo=checksum=0'
    if small:
        filters += ',scale=-2:480:flags=fast_bilinear'
    elif variant == 'MonaiBabyCamera1080':
        rate = '4M'
        filters += r',scale=-2:trunc(min(1080\,ih)/2)*2:flags=fast_bilinear'
    encoder_args = {
        'h264_amf': ['-profile:v', 'constrained_baseline', '-usage', 'lowlatency', '-rc', 'cbr',
                     '-forced_idr', '1', '-header_spacing', '1', '-async_depth', '1'],
        'libx264': ['-profile:v', 'baseline', '-preset', 'veryfast', '-tune', 'zerolatency'],
    }
    return [
        ffmpeg, '-nostdin', '-hide_banner', '-nostats', '-v', 'info',
        '-rtsp_transport', 'tcp', '-timeout', '10000000', '-analyzeduration', '500000',
        '-probesize', '262144', '-i', stream, '-map', '0:v:0', '-map', '0:a:0?',
        '-vf', filters, '-c:v', encoder, '-pix_fmt', 'yuv420p',
        *encoder_args[encoder], '-g', '20',
        # AMF can ignore the GOP length in low-latency mode. Chromium needs a
        # subsequent random access point to retain playable frames when pruning.
        '-force_key_frames', 'expr:if(isnan(prev_forced_t),1,gte(t,prev_forced_t+1))',
        '-bf', '0', '-fps_mode', 'vfr', '-enc_time_base:v', '1/90000',
        '-b:v', rate, '-maxrate', rate, '-bufsize', '300k' if small else '1M',
        '-c:a', 'aac', '-ac', '1', '-ar', '48000', '-b:a', '96k',
        '-movflags', 'delay_moov+default_base_moof+frag_keyframe',
        '-frag_duration', '250000', '-f', 'mp4', 'pipe:1'
    ]


class Timeline:
    """Short, volatile ring of recognized rectangles. Never store FFmpeg diagnostics."""
    def __init__(self):
        self._lock = threading.Lock()
        self._frames = deque(maxlen=900)
        self._updated = 0

    def consume(self, pipe):
        current = None
        boxes, people = [], []
        records = 0

        def finish():
            if current is None:
                return
            index, ticks = current
            moment = round(ticks / 90)
            # FFmpeg can attach SEIs preceding the first keyframe in a single group.
            suppress = (not index and records > 1) or records > 16
            safe = [] if suppress else boxes
            with self._lock:
                if self._frames and moment <= self._frames[-1][0]:
                    self._frames.clear()
                while self._frames and self._frames[0][0] < moment - 30000:
                    self._frames.popleft()
                self._frames.append([moment, safe, people] if people and not suppress else [moment, safe])
                self._updated = time.monotonic()

        while line := pipe.readline(8192):
            if b'Parsed_showinfo_' not in line:
                continue
            if b'pts:' in line:
                finish()
                header = FRAME.search(line)
                current = tuple(map(int, header.groups())) if header else None
                boxes, people = [], []
                records = 0
            elif current and b'User Data=' in line:
                records += 1
                encoded = USER_DATA.search(line)
                if encoded and records <= 16 and len(encoded[1]) % 2 == 0:
                    green, blue = camera_detections(bytes.fromhex(encoded[1].decode('ascii')))
                    boxes.extend(green)
                    people.extend(blue)
        finish()

    def at(self, moment):
        return self.window(moment)[0]

    def window(self, moment):
        with self._lock:
            if not self._frames or time.monotonic() - self._updated > 1.5:
                return [], None
            frames = [f for f in self._frames if moment - 200 <= f[0] <= moment + 2000]
            return frames, self._frames[-1][0]


class Views:
    """One timeline per active video response, isolated to this listening origin."""
    def __init__(self):
        self._lock = threading.Lock()
        self._active = {}

    def open(self, view):
        with self._lock:
            if view in self._active:
                return None
            timeline = self._active[view] = Timeline()
            return timeline

    def get(self, view):
        with self._lock:
            return self._active.get(view)

    def close(self, view):
        with self._lock:
            self._active.pop(view, None)
