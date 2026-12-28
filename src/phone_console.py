"""Local, user-initiated settings for the foreground Monai Baby Android app.

This adapter targets the verified English portrait layout. It never accepts
external commands, coordinates, text input, app names or ADB addresses.
"""
import asyncio
import io
import re
import secrets
import shutil
import subprocess
import threading
import time
from dataclasses import dataclass


PACKAGE = 'com.monaibaby.app'
MAIN = 'MainHomeTabActivity'
DEVICE = 'DeviceSettingsActivity'
AI = 'AISettingsActivity'
CAMERA = 'CameraSettingsActivity'
CRY = 'CryDetectionActivity'
FACE = 'FaceDetectionActivity'
NOTIFY = 'NotificationSettingsActivity'
TRACKING = 'tracking'
SPEECH = 'VoiceAlertActivity'
SOOTHE = 'CrySoothingActivity'
FENCE = 'BTVirtualFenceActivity'
SLEEP = 'SleepModeActivity'

PAGES = {
    'tracking': (AI, 'auto tracking'),
    'detection': (AI, None),
    'cry': (CRY, 'cry detection'),
    'face': (FACE, 'face detection'),
    'camera': (CAMERA, None),
    'alerts': (NOTIFY, None),
    'soothing': (SOOTHE, 'cry soothing'),
    'voice': (SPEECH, 'ai voice alert'),
    'fence': (FENCE, 'virtual fence'),
}
# Values are limited to controls actually observed on this paired installation.
FIELDS = {
    'tracking': {'target': ('baby', 'all', 'off')},
    'detection': {'sleep': bool, 'overlay': bool},
    'cry': {'cry': bool, 'cooing': bool, 'sensitivity': ('high', 'medium', 'low')},
    'face': {'covered': bool, 'missing': bool, 'faceMode': ('always', 'sleep')},
    'camera': {'rotate': bool, 'watermark': bool, 'night': ('auto', 'day', 'night')},
    'alerts': {'sleepAlerts': bool, 'faceAlerts': bool, 'cryAlerts': bool, 'fenceAlerts': bool},
    'soothing': {'comfort': bool},
    'voice': {'voice': bool},
    'fence': {'fence': bool},
}
LABELS = {
    'sleep': 'sleep detection', 'overlay': 'ai detection overlay',
    'cry': 'crying detection', 'cooing': 'cooing detection',
    'covered': 'covered-face alert', 'missing': 'face missing alert',
    'rotate': 'rotate image', 'watermark': 'watermark',
    'sleepAlerts': 'sleep alerts', 'faceAlerts': 'face alerts',
    'cryAlerts': 'cry alerts', 'fenceAlerts': 'virtual fence alerts',
    'comfort': 'cry soothing', 'voice': 'ai voice alert',
    'fence': 'record videos and alert when',
}
RADIO_LABELS = {
    'target': ('only tracking the baby', 'tracking all (baby prioritized)', 'off'),
    'faceMode': ('24h', 'after sleep'),
    'sensitivity': ('high sensitivity', 'medium sensitivity', 'low sensitivity'),
    'night': ('switch automatically', 'day mode', 'night mode'),
}
READY = 'Leave Monai Baby open on Live or More, with the phone unlocked in portrait.'
MISMATCH = 'The app screen changed. No further taps were sent. Check the phone and read again.'


class PhoneError(Exception):
    """Only fixed, safe explanations may be returned to the viewer."""


def require(valid, message=MISMATCH):
    if not valid:
        raise PhoneError(message)


def adb(*args, timeout=7):
    try:
        result = subprocess.run([shutil.which('adb') or 'adb', *args], capture_output=True,
                                timeout=timeout, creationflags=getattr(subprocess, 'CREATE_NO_WINDOW', 0))
    except (OSError, subprocess.SubprocessError):
        raise PhoneError('ADB is unavailable or the connection timed out.') from None
    require(result.returncode == 0, 'The connected Android phone is unavailable.')
    return result.stdout


def connected():
    rows = adb('devices', '-l').decode(errors='replace').splitlines()
    ids = [m[1] for row in rows if (m := re.match(r'^\S+\s+device\s+.*transport_id:(\d+)', row))]
    require(len(ids) == 1, 'Connect exactly one authorized Android phone over ADB.')
    return ids[0]


def foreground(dump):
    match = re.search(r'mCurrentFocus=Window\{(\w+) u0 com\.monaibaby\.app/(com\.dw\.btime\.[\w.]+)\}', dump)
    require(match and 'isKeyguardShowing=false' in dump and 'mScreenOnFully=true' in dump
            and 'mTopFocusedDisplayId=0' in dump, READY)
    token, activity = match.groups()
    block = re.search(r'Window #\d+ Window\{' + token + r' .*?(?=\n\s*Window #\d+ Window|$)', dump, re.S)
    require(block and 'mHasSurface=true isReadyForDisplay()=true' in block[0], READY)
    kind = re.search(r'\bty=(\w+)', block[0])
    require(kind and kind[1] in ('APPLICATION', 'BASE_APPLICATION'), READY)
    return token, activity.split('.')[-1], kind[1] == 'APPLICATION'


def positions(dump, activity):
    parts = re.split(r'(?m)^\s*ACTIVITY com\.monaibaby\.app/', dump)
    require(len(parts) > 1 and parts[-1].split()[0].endswith('.' + activity))
    found, stack = {}, []
    for line in parts[-1].splitlines():
        view = re.match(r'^( +)[\w.$]+\{\w+ ([VIG]\S*) \S+ (-?\d+),(-?\d+)-(-?\d+),(-?\d+)', line)
        if not view:
            continue
        space, state, *coords = view.groups()
        while stack and stack[-1][0] >= len(space):
            stack.pop()
        px, py, shown = stack[-1][1:] if stack else (0, 0, True)
        x, y, right, bottom = map(int, coords)
        shown = shown and state.startswith('V')
        stack.append((len(space), px + x, py + y, shown))
        name = re.search(r'app:id/(\w+)', line)
        if shown and name and right > x and bottom > y:
            found.setdefault(name[1], []).append((px + (x + right)//2, py + (y + bottom)//2))
    return found


def normalize(text):
    return re.sub(r'\bal\b', 'ai', ' '.join(text.strip().lower().split()))


async def recognize(png):
    from winrt.windows.graphics.imaging import BitmapDecoder
    from winrt.windows.media.ocr import OcrEngine
    from winrt.windows.storage.streams import DataWriter, InMemoryRandomAccessStream
    engine = OcrEngine.try_create_from_user_profile_languages()
    require(engine is not None, 'An English Windows OCR language pack is needed.')
    stream = InMemoryRandomAccessStream()
    writer = DataWriter(stream)
    writer.write_bytes(png)
    await writer.store_async()
    writer.detach_stream()
    stream.seek(0)
    bitmap = await (await BitmapDecoder.create_async(stream)).get_software_bitmap_async()
    try:
        result = await engine.recognize_async(bitmap)
        return [(normalize(line.text), round(line.words[0].bounding_rect.x),
                 round(line.words[0].bounding_rect.y + line.words[0].bounding_rect.height / 2))
                for line in result.lines if line.words]
    finally:
        bitmap.close()
        stream.close()


def switch_state(image, x, y):
    # A turquoise track has its white thumb on the right in this app theme.
    def majority(cx, target):
        area = image.crop((cx-6, y-6, cx+7, y+7))
        return sum(max(abs(a-b) for a, b in zip(rgb, target)) < 18
                   for rgb in area.get_flattened_data()) > 120
    white = (255, 255, 255)
    if majority(x-29, (2, 194, 204)) and majority(x+29, white):
        return True
    if majority(x-29, white) and majority(x+29, (92, 100, 115)):
        return False
    raise PhoneError('The phone switch state could not be verified. Check the app theme and screen.')


def selected(image, x, y):
    area = image.crop((x-22, y-22, x+23, y+23))
    count = sum(r < 35 and 165 < g < 215 and 180 < b < 230 for r, g, b in area.get_flattened_data())
    return count > 850


@dataclass
class Screen:
    focus: tuple
    views: dict
    lines: list
    image: object

    @property
    def activity(self):
        return self.focus[1]

    def one(self, name):
        items = self.views.get(name, [])
        require(len(items) == 1)
        return items[0]

    def line(self, name, low=310, high=2300):
        matches = [(x, y) for text, x, y in self.lines
                   if low <= y <= high and (text == name or text.startswith(name + ' '))]
        require(len(matches) == 1)
        return matches[0]

    def cell(self, label):
        _, y = self.line(label)
        rows = [row for row in self.views.get('monai_cell_root', []) if abs(row[1]-y) < 80]
        require(len(rows) == 1)
        return rows[0]

    def tracking(self):
        require(self.activity == AI and self.focus[2])
        self.line('auto tracking', 1250, 1490)
        choices = [self.line(label, 1600, 2100) for label in RADIO_LABELS['target']]
        require(all(75 < x < 220 and abs(y-anchor) < 16 for (x, y), anchor in zip(choices, (1680,1847,2014))))
        self.line('cancel', 2160, 2260)
        self.line('confirm', 2160, 2260)
        return [(945, y) for _, y in choices]

    def read(self, group):
        require(self.activity == PAGES[group][0] and self.focus[2] == (group == TRACKING))
        result, points = {}, {}
        switches = self.views.get('monai_cell_switch', [])
        for field, values in FIELDS[group].items():
            if values is bool:
                _, label_y = self.line(LABELS[field])
                matches = [(x, y) for x, y in switches if abs(y-label_y) <= 84 and 900 < x < 1000]
                require(len(matches) == 1)
                points[field] = matches[0]
                result[field] = switch_state(self.image, *matches[0])
            else:
                if group == TRACKING:
                    radios = self.tracking()
                else:
                    radios = self.views.get('monai_cell_radio', [])
                    require(len(radios) == len(values))
                    for (x, y), label in zip(radios, RADIO_LABELS[field]):
                        require(900 < x < 1030 and abs(self.line(label)[1]-y) < 83)
                active = [value for point, value in zip(radios, values) if selected(self.image, *point)]
                require(len(active) == 1, 'The current choice could not be verified on the phone.')
                result[field] = active[0]
                points[field] = dict(zip(values, radios))
        return result, points


class Phone:
    """One guarded operation on the one attached, foreground English app."""
    def __init__(self):
        self.transport = connected()
        package = self.text('dumpsys', 'package', PACKAGE)
        require('versionName=1.0.5\n' in package and 'versionCode=1033 ' in package,
                'This companion only supports the verified Monai Baby 1.0.5 build.')
        self.return_to_live = False
        self.origin = None

    def run(self, *command):
        return adb('-t', self.transport, *command)

    def text(self, *command):
        return self.run('shell', *command).decode(errors='replace').replace('\r', '')

    def focus(self):
        return foreground(self.text('dumpsys', 'window'))

    def page(self, activity, *, dialog=False, scan=True):
        from PIL import Image
        state = self.focus()
        require(state[1:] == (activity, dialog), READY)
        views = positions(self.text('dumpsys', 'activity', PACKAGE), activity)
        require(views.get('action_bar_root') == [(540, 1212)], 'Use the verified portrait layout on the paired phone.')
        if not scan:
            return Screen(state, views, [], None)
        png = self.run('exec-out', 'screencap', '-p')
        require(self.focus() == state)
        image = Image.open(io.BytesIO(png)).convert('RGB')
        require(image.size == (1080, 2424))
        return Screen(state, views, asyncio.run(recognize(png)), image)

    def tap(self, screen, point):
        x, y = point
        require(25 <= x <= 1055 and 200 < y < 2300)
        require(self.focus() == screen.focus)
        self.run('shell', 'input', 'tap', str(x), str(y))
        time.sleep(.68)

    def back(self, expected):
        state = self.focus()
        require(state[1:] == (expected, False))
        self.run('shell', 'input', 'keyevent', '4')
        time.sleep(.5)

    def device(self):
        origin = self.focus()
        require(not origin[2] and origin[1] in (MAIN, DEVICE), READY)
        self.origin = origin[1]
        if origin[1] == MAIN:
            home = self.page(MAIN, scan=False)
            if 'hd_live_video_view' in home.views:
                more = home.one('more_tab')
                require(more == (945, 2230))
                self.tap(home, more)
                self.return_to_live = True
            menu = self.page(MAIN)
            require(menu.one('more_list_view') and len(menu.views.get('device_name', [])) == 1,
                    'Open More with only the paired monitor listed.')
            menu.line('privacy & security', 1930, 2120)
            entry = menu.one('device_name')
            require(900 < entry[1] < 1090)
            self.tap(menu, entry)
        device = self.page(DEVICE)
        device.cell('device info')
        device.cell('camera settings')
        device.cell('message notifications')
        return device

    def open(self, group, device):
        activity, label = PAGES[group]
        if activity in (CAMERA, NOTIFY):
            self.tap(device, device.cell('camera settings' if activity == CAMERA else 'message notifications'))
            return self.page(activity)
        self.tap(device, device.cell('ai features'))
        ai = self.page(AI)
        if label is None:
            return ai
        self.tap(ai, ai.cell(label))
        return self.page(activity, dialog=group == TRACKING)

    def close_page(self, group):
        activity = PAGES[group][0]
        if group == TRACKING:
            if self.focus()[2]:
                sheet = self.page(AI, dialog=True)
                sheet.tracking()
                self.tap(sheet, sheet.line('cancel', 2160, 2260))
        if activity not in (AI, CAMERA, NOTIFY):
            self.back(activity)
            self.back(AI)
        else:
            self.back(activity)

    def restore(self):
        if self.origin != MAIN:
            return
        self.back(DEVICE)
        if self.return_to_live:
            menu = self.page(MAIN, scan=False)
            require(menu.one('more_list_view') and menu.one('hd_tab') == (135, 2230))
            self.tap(menu, menu.one('hd_tab'))
            require('hd_live_video_view' in self.page(MAIN, scan=False).views)

    def operate(self, group, change=None):
        device = self.device()
        screen = self.open(group, device)
        values, points = screen.read(group)
        if change is not None:
            previous, field, value = change
            if previous != values:
                self.close_page(group)
                self.restore()
                raise PhoneError('The phone settings changed. Read again before applying.')
            if values[field] != value:
                point = points[field] if type(value) is bool else points[field][value]
                self.tap(screen, point)
                if group == TRACKING:
                    sheet = self.page(AI, dialog=True)
                    pending, _ = sheet.read(group)
                    require(pending[field] == value, 'The choice was not confirmed. Check the phone.')
                    self.tap(sheet, sheet.line('confirm', 2160, 2260))
                time.sleep(.9)
                self.close_page(group)
                screen = self.open(group, self.page(DEVICE))
                values, _ = screen.read(group)
        self.close_page(group)
        self.restore()
        if change is not None:
            require(values[field] == value, 'The official app did not retain that change. Read the settings again.')
        return values


class Companion:
    """Bounded requests only. A write consumes the latest read receipt for its group."""
    def __init__(self, phone_factory=Phone):
        self.factory = phone_factory
        self.lock = threading.Lock()
        self.reads = {}

    def handle(self, request):
        require(type(request) is dict, 'Invalid phone request.')
        group = request.get('group')
        require(type(group) is str and group in FIELDS, 'Unknown group.')
        require(set(request) in ({'group'}, {'group', 'field', 'value', 'receipt'}), 'Invalid fields.')
        require(self.lock.acquire(blocking=False), 'Another phone operation is in progress.')
        try:
            change = None
            if 'field' in request:
                field, value = request['field'], request['value']
                require(type(field) is str and field in FIELDS[group], 'Unknown setting.')
                allowed = FIELDS[group][field]
                require(type(value) is bool if allowed is bool else type(value) is str and value in allowed,
                        'Invalid choice.')
                last = self.reads.pop(group, None)
                require(last and time.monotonic() < last[0] and last[1] == request['receipt'],
                        'Read this group again before changing a setting.')
                change = (last[3], field, value)
            phone = self.factory()
            if change:
                require(last[2] == phone.transport, 'Phone changed. Read again.')
            values = phone.operate(group, change)
            receipt = secrets.token_urlsafe(18)
            self.reads[group] = (time.monotonic() + 300, receipt, phone.transport, values.copy())
            return {'values': values, 'receipt': receipt, 'group': group}
        finally:
            self.lock.release()
