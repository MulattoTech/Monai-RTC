"""Browser regression using only a generated canvas stream and synthetic rectangles."""
from datetime import datetime
import ipaddress
import json
import os
import subprocess
from pathlib import Path
from types import SimpleNamespace
import threading
import unittest
from unittest.mock import patch
from web_portal import Portal, ThreadingHTTPServer, filter_snapshot, find_media_tool, valid_setting_request

try:
    from playwright.sync_api import sync_playwright
except ImportError:
    sync_playwright = None

READER = """
window.MediaMTXWebRTCReader = class {
  constructor(options) {
    this.canvas = document.createElement('canvas');
    this.canvas.width = 640;
    this.canvas.height = 360;
    const ctx = this.canvas.getContext('2d');
    this.timer = setInterval(() => ctx.fillRect(0, 0, 640, 360), 50);
    this.stream = this.canvas.captureStream(20);
    options.onTrack({streams:[this.stream]});
  }
  close() {
    clearInterval(this.timer);
    this.stream.getTracks().forEach(track => track.stop());
  }
};
"""

def serve_ready_camera(page, reader=READER):
    page.route('**/api/stream-state', lambda route: route.fulfill(json={'ready': True}))
    page.route('**/reader.js', lambda route: route.fulfill(body=reader, content_type='text/javascript'))


@unittest.skipUnless(sync_playwright, 'Requires Playwright and Chrome')
class WebViews(unittest.TestCase):
    def test_calibration_confirmation_and_command_acknowledgment(self):
        with ThreadingHTTPServer(('127.0.0.1', 0), Portal) as server, sync_playwright() as pw:
            server.camera_ip = '192.168.1.2'
            server.metadata = SimpleNamespace(read=lambda: {'online': False, 'ttl': 0, 'boxes': []})
            threading.Thread(target=server.serve_forever, daemon=True).start()
            try:
                with pw.chromium.launch(channel='chrome', headless=True) as browser:
                    page = browser.new_page()
                    serve_ready_camera(page)
                    page.route('**/api/settings', lambda route: route.fulfill(json={
                        'calibrationAvailable': True, 'values': {'cameraPan': 10.5, 'cameraTilt': -2.5},
                    }))
                    requests, redirected = [], []
                    redirect_control = False
                    def control(route):
                        requests.append(route.request.post_data_json)
                        if redirect_control:
                            route.fulfill(status=307, headers={'Location': '/reauth-fixture'})
                        else:
                            route.fulfill(status=202)

                    def sign_in(route):
                        redirected.append(route.request.method)
                        route.fulfill(status=200)

                    page.route('**/api/control', control)
                    page.route('**/reauth-fixture', sign_in)
                    page.goto(f'http://127.0.0.1:{server.server_port}/camera.html')
                    page.locator('[data-panel="camera"]').click()
                    calibrate = page.get_by_role('button', name='Calibrate camera')
                    self.assertFalse(calibrate.is_visible())
                    page.get_by_role('button', name='Read camera position').click()
                    calibrate.wait_for()
                    page.once('dialog', lambda dialog: dialog.dismiss())
                    calibrate.click()
                    self.assertEqual(requests, [])
                    page.once('dialog', lambda dialog: dialog.accept())
                    calibrate.click()
                    page.get_by_text('Camera acknowledged calibration. Check the live view for completion.').wait_for()
                    self.assertEqual(requests, ['calibrate'])
                    redirect_control = True
                    page.once('dialog', lambda dialog: dialog.accept())
                    calibrate.click()
                    page.get_by_text('Camera control unconfirmed. Sign in again and check the live view.').wait_for()
                    self.assertEqual(requests, ['calibrate', 'calibrate'])
                    self.assertEqual(redirected, [])
            finally:
                server.shutdown()

    def test_recovery_preserves_deliberate_pause_until_viewer_presses_play(self):
        with ThreadingHTTPServer(('127.0.0.1', 0), Portal) as server, sync_playwright() as pw:
            server.metadata = SimpleNamespace(read=lambda: {'online': False, 'ttl': 0, 'boxes': []})
            threading.Thread(target=server.serve_forever, daemon=True).start()
            try:
                with pw.chromium.launch(channel='chrome', headless=True) as browser:
                    page = browser.new_page(viewport={'width': 390, 'height': 844})
                    reader = READER.replace("this.canvas =",
                        "window.readerSessions = (window.readerSessions || 0) + 1; this.canvas =")
                    serve_ready_camera(page, reader=reader)
                    ready = True
                    page.route('**/api/stream-state', lambda route: route.fulfill(json={'ready': ready}))
                    page.goto(f'http://127.0.0.1:{server.server_port}/camera.html')
                    live = page.get_by_text('LIVE', exact=True)
                    live.wait_for()
                    toggle = page.locator('#playback-btn')
                    toggle.click()
                    page.get_by_text('PAUSED', exact=True).wait_for()
                    ready = False
                    page.get_by_text('The bridge is waiting for the camera.', exact=False).wait_for()
                    ready = True
                    page.evaluate("window.dispatchEvent(new Event('online'))")
                    page.wait_for_function("""() => document.querySelector('#status').textContent === 'LIVE' ||
                      document.body.innerText.includes('Tap play to resume live video.')""", timeout=5000)
                    self.assertEqual(page.evaluate('readerSessions'), 1)
                    self.assertTrue(toggle.is_enabled())
                    toggle.click()
                    live.wait_for()
                    self.assertEqual(page.evaluate('readerSessions'), 2)

                    # Native media controls can also pause without using the portal button.
                    page.locator('#camera-video').evaluate('(video) => video.pause()')
                    page.get_by_text('PAUSED', exact=True).wait_for()
                    page.evaluate("""() => {
                      window.dispatchEvent(new PageTransitionEvent('pagehide', {persisted:true}));
                      window.dispatchEvent(new PageTransitionEvent('pageshow', {persisted:true}));
                    }""")
                    page.wait_for_function("""() => document.querySelector('#status').textContent === 'LIVE' ||
                      document.body.innerText.includes('Tap play to resume live video.')""", timeout=5000)
                    self.assertTrue(page.locator('#camera-video').evaluate('(video) => video.paused'))
                    self.assertEqual(page.evaluate('readerSessions'), 2)
                    toggle.click()
                    live.wait_for()
                    self.assertEqual(page.evaluate('readerSessions'), 3)
                    page.evaluate("""() => {
                      window.pauseWhileHidden = async floating => {
                        const video = document.querySelector('#camera-video');
                        Object.defineProperty(document, 'hidden', {configurable:true, value:true});
                        if (floating) Object.defineProperty(document, 'pictureInPictureElement',
                          {configurable:true, value:video});
                        document.dispatchEvent(new Event('visibilitychange'));
                        const paused = new Promise(resolve => video.addEventListener('pause', resolve, {once:true}));
                        video.pause();
                        await paused;
                        delete document.hidden;
                        delete document.pictureInPictureElement;
                        document.dispatchEvent(new Event('visibilitychange'));
                      };
                    }""")
                    page.evaluate('pauseWhileHidden(false)')
                    live.wait_for(timeout=5000)
                    self.assertEqual(page.evaluate('readerSessions'), 4)
                    page.evaluate('pauseWhileHidden(true)')
                    page.get_by_text('PAUSED', exact=True).wait_for()
                    self.assertEqual(page.evaluate('readerSessions'), 4)
                    self.assertTrue(page.locator('#camera-video').evaluate('video => video.paused'))
            finally:
                server.shutdown()

    def test_webrtc_recovers_sustained_playout_delay_without_reopen_loop(self):
        with ThreadingHTTPServer(('127.0.0.1', 0), Portal) as server, sync_playwright() as pw:
            server.metadata = SimpleNamespace(read=lambda: {'online': False, 'ttl': 0, 'boxes': []})
            threading.Thread(target=server.serve_forever, daemon=True).start()
            try:
                with pw.chromium.launch(channel='chrome', headless=True) as browser:
                    page = browser.new_page()
                    page.set_default_timeout(5000)
                    page.add_init_script("""
                      const interval = window.setInterval;
                      window.setInterval = (fn, delay, ...args) => interval(fn, delay === 1500 ? 125 : delay, ...args);
                      window.inboundDelay = 0.04;
                      window.statsReads = 0;
                      window.viewCount = 0;
                    """)
                    reader = READER.replace('options.onTrack({streams:[this.stream]});', """
                      window.viewCount++;
                      let count = 0, total = 0;
                      options.onTrack({
                        streams:[this.stream], track:this.stream.getVideoTracks()[0],
                        receiver:{getStats: async () => {
                          window.statsReads++;
                          count += 4;
                          total += 4 * window.inboundDelay;
                          const report = {id:'video', kind:'video', type:'inbound-rtp',
                                          jitterBufferDelay:total, jitterBufferEmittedCount:count};
                          return new Map([['video', report]]);
                        }}
                      });
                    """)
                    serve_ready_camera(page, reader)
                    page.goto(f'http://127.0.0.1:{server.server_port}/camera.html')
                    page.wait_for_function('window.statsReads >= 4')
                    self.assertEqual(page.evaluate('window.viewCount'), 1)
                    page.evaluate("""
                      document.querySelector('video').pause();
                      window.inboundDelay = 9;
                    """)
                    page.wait_for_timeout(650)
                    self.assertEqual(page.evaluate('window.viewCount'), 1)
                    page.evaluate("document.querySelector('video').play()")
                    page.wait_for_function('window.viewCount === 2')
                    reads = page.evaluate('window.statsReads')
                    page.wait_for_function('before => window.statsReads >= before + 5', arg=reads)
                    self.assertEqual(page.evaluate('window.viewCount'), 2)
                    page.evaluate('window.inboundDelay = 0.04')
                    page.wait_for_function('before => window.statsReads >= before + 8', arg=reads)
                    page.evaluate('window.inboundDelay = 9')
                    page.wait_for_function('window.viewCount === 3')
                    self.assertEqual(page.locator('#transport').input_value(), 'rtc')
            finally:
                server.shutdown()

    def test_confirmed_rotation_refreshes_video_and_preserves_pause(self):
        with ThreadingHTTPServer(('127.0.0.1', 0), Portal) as server, sync_playwright() as pw:
            server.camera_ip = '192.168.1.2'
            server.metadata = SimpleNamespace(read=lambda: {'online': False, 'ttl': 0, 'boxes': []})
            threading.Thread(target=server.serve_forever, daemon=True).start()
            try:
                with pw.chromium.launch(channel='chrome', headless=True) as browser:
                    page = browser.new_page()
                    page.set_default_timeout(5000)
                    serve_ready_camera(page, READER.replace('this.canvas =',
                        'window.rotationViews = (window.rotationViews || 0) + 1; this.canvas ='))
                    rotated, reject = False, True

                    def settings(route):
                        nonlocal rotated
                        edit = route.request.post_data_json
                        if edit:
                            if reject:
                                route.fulfill(status=409)
                                return
                            rotated = edit['value']
                        route.fulfill(json={'at':'2026-02-02T10:00:00Z', 'values':{'rotate':rotated},
                            'fields':{'rotate':{'label':'Rotate image','type':'boolean','editable':True}}})

                    page.route('**/api/settings', settings)
                    page.route('**/api/quality', lambda route: route.fulfill(json={'requestedClarity':4}))
                    page.goto(f'http://127.0.0.1:{server.server_port}/camera.html')
                    page.get_by_text('LIVE', exact=True).wait_for()
                    page.locator('[data-panel="camera"]').click()
                    page.locator('#device-summary > summary').click()
                    rotation = page.get_by_role('checkbox', name='Rotate image')
                    save = page.locator('#setting-rotate + dd').get_by_role('button', name='Save')
                    rotation.check()
                    save.click()
                    page.locator('#reported-at').get_by_text('Save rejected. Current camera settings are shown.').wait_for()
                    self.assertEqual(page.evaluate('window.rotationViews'), 1)

                    reject = False
                    rotation.check()
                    save.click()
                    page.wait_for_function('window.rotationViews === 2 && video.currentTime > 0')
                    self.assertTrue(rotation.is_checked())
                    page.locator('#playback-btn').click()
                    rotation.uncheck()
                    save.click()
                    page.wait_for_function('!video.srcObject && video.paused')
                    self.assertFalse(rotation.is_checked())
                    self.assertEqual(page.evaluate('window.rotationViews'), 2)
            finally:
                server.shutdown()

    def test_1080p_is_a_viewer_preference_and_requires_the_relay(self):
        available, ready = True, True
        with ThreadingHTTPServer(('127.0.0.1', 0), Portal) as server, sync_playwright() as pw, \
                patch('web_portal.camera_ready', side_effect=lambda: ready):
            server.metadata = SimpleNamespace(read=lambda: {'online': False, 'ttl': 0, 'boxes': []})
            server.check_1080p = lambda: available
            threading.Thread(target=server.serve_forever, daemon=True).start()
            try:
                with pw.chromium.launch(channel='chrome', args=['--mute-audio']) as browser:
                    page = browser.new_page()
                    controls = []
                    reader = READER.replace('this.canvas =', 'window.relayURL = options.url; this.canvas =')
                    page.route('**/reader.js', lambda route: route.fulfill(body=reader, content_type='text/javascript'))

                    def capture_control(route):
                        controls.append(route.request.method)
                        route.fulfill(status=204)

                    page.route('**/api/control', capture_control)
                    page.goto(f'http://127.0.0.1:{server.server_port}/camera.html')
                    quality = page.locator('#quality')
                    quality.select_option('MonaiBabyCamera1080')
                    page.wait_for_function("window.relayURL?.endsWith('/MonaiBabyCamera1080/whep')")
                    available = False
                    page.evaluate('reloadStream()')
                    page.wait_for_function("window.relayURL?.endsWith('/MonaiBabyCamera480/whep')", timeout=4000)
                    self.assertEqual(quality.input_value(), 'MonaiBabyCamera480')
                    self.assertEqual(quality.locator('option[value="MonaiBabyCamera1080"]').count(), 0)
                    self.assertEqual(page.evaluate("localStorage.getItem('monai-view-quality')"), 'MonaiBabyCamera1080')
                    self.assertTrue(page.get_by_text('1080p is unavailable. Using 480p.', exact=True).is_visible())

                    # Startup during an ingest outage also needs to discover the
                    # restored relay without replacing the document.
                    ready = False
                    page.reload()
                    page.get_by_text('The bridge is waiting for the camera.', exact=False).wait_for()
                    page.evaluate("window.samePage = true")
                    ready = available = True
                    page.evaluate("window.dispatchEvent(new Event('online'))")
                    page.wait_for_function("window.relayURL?.endsWith('/MonaiBabyCamera1080/whep')")
                    self.assertTrue(page.evaluate('window.samePage'))
                    self.assertEqual(quality.input_value(), 'MonaiBabyCamera1080')
                    self.assertTrue(page.get_by_text('1080p is unavailable. Using 480p.', exact=True).is_hidden())
                    self.assertEqual(controls, [])
            finally:
                server.shutdown()

    def test_settings_reconnect_ignores_old_save_reply_and_reads_again(self):
        with ThreadingHTTPServer(('127.0.0.1', 0), Portal) as server, sync_playwright() as pw:
            server.camera_ip = '192.168.1.2'
            server.metadata = SimpleNamespace(read=lambda: {'online': False, 'ttl': 0, 'boxes': []})
            threading.Thread(target=server.serve_forever, daemon=True).start()
            try:
                with pw.chromium.launch(channel='chrome') as browser:
                    page = browser.new_page()
                    serve_ready_camera(page)
                    ready = True
                    reads = []
                    snapshot = {'at':'2026-02-02T10:00:00Z', 'values':{'indicator':False},
                                'fields':{'indicator':{'label':'Status light', 'type':'boolean', 'editable':True}}}
                    page.route('**/api/stream-state', lambda route: route.fulfill(json={'ready':ready}))
                    page.route('**/api/quality', lambda route: route.fulfill(json={'requestedClarity':4}))

                    def settings(route):
                        reads.append(route.request.post_data_json)
                        route.fulfill(json=snapshot)

                    page.route('**/api/settings', settings)
                    page.add_init_script("""(() => {
                        const original = window.fetch;
                        window.settingWrites = [];
                        window.fetch = (url, options) => {
                            if (url === '/api/settings' && JSON.parse(options.body || '{}').field) {
                                settingWrites.push(JSON.parse(options.body));
                                return new Promise(resolve => { window.resolveOldSave = resolve; });
                            }
                            return original.call(window, url, options);
                        };
                    })();""")
                    page.goto(f'http://127.0.0.1:{server.server_port}/camera.html')
                    page.locator('[data-panel="camera"]').click()
                    page.locator('#device-summary > summary').click()
                    light = page.get_by_role('checkbox', name='Status light')
                    light.check()
                    page.locator('#reported-values').get_by_role('button', name='Save', exact=True).click()
                    self.assertEqual(page.evaluate('settingWrites.length'), 1)
                    ready = False
                    page.get_by_role('button', name='Reconnect', exact=True).click()
                    page.wait_for_function("document.querySelector('#reported-at').textContent === 'Save unconfirmed. Waiting for the camera to reconnect.'", timeout=4000)
                    ready = True
                    page.get_by_role('button', name='Reconnect', exact=True).click()
                    page.evaluate('snapshot => resolveOldSave(Response.json(snapshot))',
                                  {**snapshot, 'values':{'indicator':True}})
                    page.wait_for_function("document.querySelector('#reported-at').textContent === 'Save unconfirmed. Current camera settings are shown.'", timeout=6000)
                    self.assertFalse(light.is_checked())
                    self.assertEqual(reads, [{}, {}])
                    self.assertEqual(page.evaluate('settingWrites'), [{'field':'indicator', 'expected':False, 'value':True}])
                    ready = False
                    page.get_by_role('button', name='Reconnect', exact=True).click()
                    page.get_by_text('The bridge is waiting for the camera.', exact=False).wait_for()
                    self.assertEqual(light.count(), 0)
                    read_button = page.get_by_role('button', name='Read camera', exact=True)
                    self.assertTrue(read_button.is_enabled())
                    read_button.click()
                    light.wait_for()
                    self.assertFalse(light.is_checked())
                    self.assertEqual(reads, [{}, {}, {}])
                    self.assertEqual(page.evaluate('settingWrites.length'), 1)
            finally:
                server.shutdown()

    def test_sd_calendar_respects_the_latest_reported_card_state(self):
        with ThreadingHTTPServer(('127.0.0.1', 0), Portal) as server, sync_playwright() as pw:
            server.camera_ip = '192.168.1.2'
            server.metadata = SimpleNamespace(read=lambda: {'online': False, 'ttl': 0, 'boxes': []})
            threading.Thread(target=server.serve_forever, daemon=True).start()
            try:
                with pw.chromium.launch(channel='chrome') as browser:
                    page = browser.new_page(locale='en-US', timezone_id='UTC')
                    serve_ready_camera(page)
                    page.route('**/api/quality', lambda route: route.fulfill(json={'requestedClarity':4}))
                    states = {'1':'Ready', '3':'Low space', '5':'No card'}
                    status = 1

                    def settings(route):
                        self.assertEqual(route.request.post_data_json, {})
                        if status is None:
                            route.fulfill(status=503)
                        else:
                            route.fulfill(json={
                                'at':'2026-02-02T10:00:00Z', 'values':{'cardStatus':status},
                                'fields':{'cardStatus':{'label':'SD card status', 'type':'choice', 'choices':states}}
                            })

                    page.route('**/api/settings', settings)
                    page.route('**/api/recordings?*', lambda route: route.fulfill(
                        json={'month': route.request.url.rsplit('=', 1)[1], 'days': []}))
                    page.route('**/api/recordings?month=2026-02', lambda route: route.fulfill(json={'month':'2026-02','days':[1]}))
                    page.goto(f'http://127.0.0.1:{server.server_port}/camera.html')
                    page.locator('[data-panel="camera"]').click()
                    page.get_by_text('SD card calendar', exact=True).click()
                    page.get_by_text('Card status · Ready', exact=True).wait_for(timeout=3000)
                    page.locator('#recording-month').fill('2026-02')
                    page.get_by_role('button', name='Read dates').click()
                    page.get_by_role('button', name='Feb 1, 2026').wait_for()
                    status = 5
                    page.get_by_role('button', name='Read card status').click()
                    page.get_by_text('Card status · No card', exact=True).wait_for()
                    self.assertTrue(page.get_by_role('button', name='Read dates').is_disabled())
                    self.assertEqual(page.locator('#recording-dates li').count(), 0)
                    status = None
                    page.get_by_role('button', name='Read card status').click()
                    page.get_by_text('Card status unavailable. Read again before browsing recordings.', exact=True).wait_for()
                    self.assertTrue(page.get_by_role('button', name='Read dates').is_disabled())
                    self.assertEqual(page.locator('#recording-dates li').count(), 0)
                    status = 3
                    page.get_by_role('button', name='Read card status').click()
                    page.get_by_text('Card status · Low space', exact=True).wait_for()
                    page.get_by_role('button', name='Feb 1, 2026').wait_for()
                    self.assertTrue(page.get_by_role('button', name='Read dates').is_enabled())
                    status = None
                    page.get_by_role('button', name='Read card status').click()
                    page.get_by_text('Card status unavailable.', exact=True).wait_for()
                    self.assertTrue(page.get_by_role('button', name='Read dates').is_enabled())
            finally:
                server.shutdown()

    def test_calendar_cancel_and_timeout_ignore_obsolete_replies(self):
        with ThreadingHTTPServer(('127.0.0.1', 0), Portal) as server, sync_playwright() as pw:
            server.camera_ip = '192.168.1.2'
            server.metadata = SimpleNamespace(read=lambda: {'online': False, 'ttl': 0, 'boxes': []})
            threading.Thread(target=server.serve_forever, daemon=True).start()
            try:
                with pw.chromium.launch(channel='chrome') as browser:
                    page = browser.new_page(locale='en-US', timezone_id='UTC')
                    page.add_init_script("""(() => {
                        const request = window.fetch;
                        const timer = window.setTimeout;
                        window.setTimeout = (fn, ms, ...args) => timer(fn, ms === 12000 && window.forceCalendarTimeout ? 100 : ms, ...args);
                        window.fetch = (url, options) => {
                            if (String(url) === '/api/recordings?day=2026-02-01') {
                                return new Promise(resolve => {
                                    window.lateCalendarReply = () => resolve(Response.json({day:'2026-02-01', clips:[]}));
                                });
                            }
                            return request.call(window, url, options);
                        };
                    })();""")
                    serve_ready_camera(page)
                    page.route('**/api/settings', lambda route: route.fulfill(status=503))
                    page.route('**/api/recordings?month=2026-02', lambda route: route.fulfill(json={'month':'2026-02', 'days':[1, 2]}))
                    page.route('**/api/recordings?day=2026-02-02', lambda route: route.fulfill(
                        json={'day':'2026-02-02', 'clips':[{'start':1769990400, 'end':1769990460}]}))
                    page.goto(f'http://127.0.0.1:{server.server_port}/camera.html')
                    page.locator('[data-panel="camera"]').click()
                    page.get_by_text('SD card calendar', exact=True).click()
                    page.locator('#recording-month').fill('2026-02')
                    page.get_by_role('button', name='Read dates').click()
                    page.get_by_role('button', name='Feb 1, 2026').click()
                    page.get_by_role('button', name='Cancel read').click(timeout=3000)
                    page.get_by_text('Stopped waiting for the camera reply.').wait_for()
                    page.get_by_role('button', name='Feb 2, 2026').click()
                    current = page.get_by_text('Feb 2, 2026 · 1 clip returned', exact=False)
                    current.wait_for()
                    page.evaluate('lateCalendarReply()')
                    self.assertTrue(current.is_visible())
                    self.assertEqual(page.locator('#recording-clips li').count(), 1)
                    page.evaluate('window.forceCalendarTimeout = true')
                    page.get_by_role('button', name='Feb 1, 2026').click()
                    page.get_by_text('The camera did not reply in time. Try again.').wait_for()
                    self.assertTrue(page.get_by_role('button', name='Read dates').is_enabled())
                    self.assertEqual(page.locator('#recording-clips li').count(), 0)
            finally:
                server.shutdown()

    def test_touch_pinch_applies_a_fractional_crop_and_saves_it(self):
        with ThreadingHTTPServer(('127.0.0.1', 0), Portal) as server, sync_playwright() as pw:
            server.metadata = SimpleNamespace(read=lambda: {'online': False, 'ttl': 0, 'boxes': []})
            threading.Thread(target=server.serve_forever, daemon=True).start()
            try:
                with pw.chromium.launch(channel='chrome') as browser:
                    page = browser.new_page(has_touch=True, is_mobile=True, viewport={'width': 390, 'height': 844})
                    page.set_default_timeout(5000)
                    page.add_init_script("""(() => {
                      Object.defineProperty(document, 'fullscreenEnabled', {value:false});
                      if (!localStorage.getItem('monai-views')) {
                        localStorage.setItem('monai-views', JSON.stringify([{name:'Legacy view', zoom:2, x:0.1, y:0.1}]));
                      }
                    })();""")
                    serve_ready_camera(page)
                    page.goto(f'http://127.0.0.1:{server.server_port}/camera.html')
                    page.wait_for_function("document.querySelector('#camera-video').currentTime > 0.2", timeout=5000)
                    box = page.locator('.video-wrapper').bounding_box()
                    x, y = box['x'] + box['width'] / 2, box['y'] + box['height'] / 3
                    cdp = page.context.new_cdp_session(page)

                    def touch(kind, spread=None):
                        points = [] if spread is None else [
                            {'x': x + direction * spread, 'y': y, 'id': i}
                            for i, direction in enumerate((-1, 1))
                        ]
                        cdp.send('Input.dispatchTouchEvent', {'type': kind, 'touchPoints': points})

                    touch('touchStart', 50)
                    touch('touchMove', 80)
                    touch('touchEnd')
                    zoom = page.locator('#zoom-btn')
                    page.wait_for_function("document.querySelector('#zoom-btn').textContent === 'Zoom 1.6×'", timeout=3000)
                    transform_y = """() => {
                      const plane = document.querySelector('.camera-plane');
                      return new DOMMatrixReadOnly(getComputedStyle(plane).transform).f;
                    }"""
                    original_y = page.evaluate(transform_y)
                    self.assertGreater(original_y, 10)
                    page.once('dialog', lambda dialog: dialog.accept('Pinched view'))
                    page.locator('#save-view').click()
                    page.get_by_role('button', name='Fullscreen', exact=True).click()
                    page.wait_for_function(f'() => Math.abs(({transform_y})()) < 1')
                    page.get_by_role('button', name='Exit fullscreen', exact=True).click()
                    page.wait_for_function("!document.querySelector('.player-container').hasAttribute('data-expanded')", timeout=5000)
                    page.wait_for_function(f'y => Math.abs(({transform_y})() - y) < 1', arg=original_y, timeout=5000)
                    page.reload()
                    page.wait_for_function("document.querySelector('#camera-video').currentTime > 0.2", timeout=5000)
                    page.get_by_role('button', name='Pinched view · 1.6×').click()
                    self.assertEqual(zoom.text_content(), 'Zoom 1.6×')
                    self.assertAlmostEqual(page.evaluate(transform_y), original_y, delta=1)
                    page.get_by_role('button', name='Legacy view · 2×').click()
                    plane_height = page.locator('.camera-plane').evaluate('plane => plane.clientHeight')
                    self.assertAlmostEqual(page.evaluate(transform_y), plane_height * .1, delta=1)
            finally:
                server.shutdown()

    def test_screen_wake_lock_recovers_after_a_quick_tab_return(self):
        with ThreadingHTTPServer(('127.0.0.1', 0), Portal) as server, sync_playwright() as pw:
            server.metadata = SimpleNamespace(read=lambda: {'online': False, 'ttl': 0, 'boxes': []})
            threading.Thread(target=server.serve_forever, daemon=True).start()
            try:
                with pw.chromium.launch(channel='chrome') as browser:
                    page = browser.new_page()
                    page.add_init_script("""(() => {
                        let hidden = false;
                        Object.defineProperty(document, 'hidden', {get: () => hidden});
                        window.setWakeVisibility = value => {
                            hidden = value;
                            document.dispatchEvent(new Event('visibilitychange'));
                        };
                        window.wakeRequests = [];
                        Object.defineProperty(navigator, 'wakeLock', {value: {
                            request() {
                                const lock = new EventTarget();
                                lock.released = false;
                                lock.release = async () => { lock.released = true; };
                                return new Promise((resolve, reject) => {
                                    wakeRequests.push({lock, grant: () => resolve(lock), reject});
                                });
                            }
                        }});
                    })();""")
                    serve_ready_camera(page)
                    page.goto(f'http://127.0.0.1:{server.server_port}/camera.html')
                    button = page.locator('#awake-btn')
                    button.click()
                    page.evaluate('wakeRequests[0].grant()')
                    page.get_by_role('button', name='Staying awake').wait_for()
                    page.evaluate('setWakeVisibility(true); setWakeVisibility(false)')
                    page.wait_for_function('wakeRequests[0].lock.released && wakeRequests.length === 2', timeout=3000)
                    page.evaluate("wakeRequests[1].grant(); wakeRequests[0].lock.dispatchEvent(new Event('release'))")
                    page.get_by_role('button', name='Staying awake').wait_for()
                    page.evaluate("wakeRequests[1].lock.released = true; wakeRequests[1].lock.dispatchEvent(new Event('release'))")
                    self.assertEqual(button.get_attribute('aria-pressed'), 'false')
                    self.assertEqual(page.evaluate('wakeRequests.length'), 2)
                    button.click()
                    page.evaluate('setWakeVisibility(true); setWakeVisibility(false); wakeRequests[2].grant()')
                    page.wait_for_function('wakeRequests[2].lock.released && wakeRequests.length === 4', timeout=3000)
                    page.evaluate("wakeRequests[3].reject(new DOMException('Denied','NotAllowedError'))")
                    page.get_by_text('The device declined the screen wake lock.').wait_for()
                    self.assertEqual(button.get_attribute('aria-pressed'), 'false')
                    button.click()
                    page.evaluate('wakeRequests[4].grant()')
                    page.get_by_role('button', name='Staying awake').wait_for()
                    page.evaluate("window.dispatchEvent(new Event('pagehide')); window.dispatchEvent(new Event('pageshow'))")
                    page.wait_for_function('wakeRequests[4].lock.released && wakeRequests.length === 6', timeout=3000)
                    page.evaluate('wakeRequests[5].grant()')
                    page.get_by_role('button', name='Staying awake').click()
                    self.assertTrue(page.evaluate('wakeRequests[5].lock.released'))
                    self.assertEqual(button.get_attribute('aria-pressed'), 'false')

                    button.click()
                    self.assertTrue(button.is_enabled())
                    page.get_by_role('button', name='Cancel wake request').click()
                    page.evaluate('wakeRequests[6].grant()')
                    page.wait_for_function('wakeRequests[6].lock.released', timeout=3000)
                    self.assertEqual(page.evaluate('wakeRequests.length'), 7)
                    self.assertEqual(button.get_attribute('aria-pressed'), 'false')

                    button.click()
                    page.evaluate('wakeRequests[7].grant()')
                    page.get_by_role('button', name='Staying awake').wait_for()
                    button.click()
                    self.assertTrue(page.evaluate('wakeRequests[7].lock.released'))
            finally:
                server.shutdown()

    def test_fixed_media_volume_uses_device_volume_and_keeps_mute(self):
        with ThreadingHTTPServer(('127.0.0.1', 0), Portal) as server, sync_playwright() as pw:
            server.metadata = SimpleNamespace(read=lambda: {'online': False, 'ttl': 0, 'boxes': []})
            threading.Thread(target=server.serve_forever, daemon=True).start()
            try:
                with pw.chromium.launch(channel='chrome', args=['--mute-audio']) as browser:
                    page = browser.new_page(viewport={'width': 390, 'height': 844})
                    page.add_init_script("""Object.defineProperty(HTMLMediaElement.prototype, 'volume', {
                        get() { return 1; }, set(value) {}, configurable: true,
                    });""")
                    serve_ready_camera(page)
                    page.goto(f'http://127.0.0.1:{server.server_port}/camera.html')
                    page.wait_for_function("document.querySelector('#camera-video').currentTime > 0.2", timeout=5000)
                    page.get_by_text('Use your device volume controls.').wait_for(timeout=3000)
                    page.get_by_text('No audio track in this stream.', exact=True).wait_for(timeout=3000)
                    self.assertTrue(page.locator('#listen-level-row').is_hidden())
                    self.assertTrue(page.evaluate("document.querySelector('#camera-video').muted"))
                    page.get_by_role('button', name='Unmute', exact=True).click()
                    self.assertFalse(page.evaluate("document.querySelector('#camera-video').muted"))
                    self.assertFalse(page.locator('#camera-video').evaluate('video => video.paused'))
                    page.get_by_role('button', name='Mute', exact=True).click()
                    self.assertTrue(page.evaluate("document.querySelector('#camera-video').muted"))
                    page.get_by_role('button', name='Close-up', exact=True).click()
                    self.assertEqual(page.locator('#camera-video').evaluate(
                        'video => getComputedStyle(video).pointerEvents'), 'none')
                    page.get_by_role('button', name='Pause', exact=True).click(timeout=5000)
                    page.get_by_role('button', name='Play', exact=True).wait_for(timeout=5000)
                    self.assertTrue(page.locator('#camera-video').evaluate('video => video.paused'))
                    page.get_by_role('button', name='Unmute', exact=True).click()
                    self.assertTrue(page.locator('#camera-video').evaluate('video => video.paused && !video.muted'))
                    page.get_by_role('button', name='Play', exact=True).click()
                    page.wait_for_function("!document.querySelector('#camera-video').paused", timeout=5000)
                    self.assertFalse(page.locator('#camera-video').evaluate('video => video.muted'))
                    self.assertTrue(page.locator('#closeup').evaluate("button => button.getAttribute('aria-pressed') === 'true'"))
            finally:
                server.shutdown()

    def test_standalone_lan_viewer_keeps_navigation_local(self):
        with ThreadingHTTPServer(('127.0.0.1', 0), Portal) as server, sync_playwright() as pw:
            server.lan_network = ipaddress.IPv4Network('127.0.0.0/8')
            threading.Thread(target=server.serve_forever, daemon=True).start()
            try:
                with pw.chromium.launch(channel='chrome', headless=True) as browser:
                    page = browser.new_page(service_workers='block')
                    page.route('**/api/stream-state', lambda route: route.fulfill(json={'ready': False}))
                    url = f'http://127.0.0.1:{server.server_port}/camera.html'
                    page.goto(url)
                    sign_in = page.get_by_role('link', name='Sign in', exact=True)
                    self.assertEqual(sign_in.get_attribute('href'), 'https://babycam.m-techlabs.com/')
                    server.lan_standalone = True
                    page.reload()
                    self.assertFalse(sign_in.is_visible())
                    self.assertEqual(page.get_by_role('link', name='Portal', exact=True).get_attribute('href'), '/')
                    page.get_by_role('button', name='Camera', exact=True).click()
                    self.assertTrue(page.get_by_text('Use the viewer on the Monai-RTC host for camera controls.').is_visible())
                    self.assertEqual(page.request.get(url.replace('/camera.html', '/api/settings')).status, 404)
            finally:
                server.shutdown()

    def test_playback_preferences_work_without_browser_storage(self):
        with ThreadingHTTPServer(('127.0.0.1', 0), Portal) as server, sync_playwright() as pw:
            server.metadata = SimpleNamespace(read=lambda: {'online': False, 'ttl': 0, 'boxes': []})
            threading.Thread(target=server.serve_forever, daemon=True).start()
            try:
                with pw.chromium.launch(channel='chrome') as browser:
                    page = browser.new_page()
                    page.add_init_script("""Object.defineProperty(window, 'localStorage', {get() {
                        throw new DOMException('Storage disabled', 'SecurityError');
                    }});""")
                    serve_ready_camera(page)
                    page.route('**/reader.js', lambda route: route.fulfill(
                        content_type='text/javascript', body=READER + """
                        window.readerURLs = [];
                        const Reader = window.MediaMTXWebRTCReader;
                        window.MediaMTXWebRTCReader = class extends Reader {
                            constructor(options) { super(options); readerURLs.push(options.url); }
                        };
                        """))
                    page.route('**/live/**', lambda route: route.abort())
                    page.goto(f'http://127.0.0.1:{server.server_port}/camera.html')
                    page.wait_for_function("document.querySelector('#camera-video').currentTime > 0.2", timeout=5000)
                    page.select_option('#quality', 'MonaiBabyCamera480')
                    page.wait_for_function("readerURLs.at(-1)?.endsWith('/MonaiBabyCamera480/whep')", timeout=5000)
                    with page.expect_request('**/live/MonaiBabyCamera480.mp4*', timeout=5000):
                        page.select_option('#transport', 'http')
            finally:
                server.shutdown()

    def test_webrtc_releases_a_session_created_after_reader_closed(self):
        with sync_playwright() as pw, pw.chromium.launch(channel='chrome') as browser:
            page = browser.new_page()
            page.route('http://127.0.0.1:9/test', lambda route: route.fulfill(body='<html></html>'))
            page.goto('http://127.0.0.1:9/test')
            page.add_script_tag(path=str(Path(__file__).resolve().parents[1] / 'web' / 'reader.js'))
            page.evaluate("""() => {
                window.releases = [];
                window.fetch = (url, init) => {
                    if (init.method === 'OPTIONS') return Promise.resolve(new Response(null));
                    if (init.method === 'POST') return new Promise(resolve => { window.answer = resolve; });
                    if (init.method === 'DELETE') releases.push([new URL(url).pathname, init.keepalive]);
                    return Promise.resolve(new Response(null, {status: 204}));
                };
                window.reader = new MediaMTXWebRTCReader({url: location.origin + '/camera/whep'});
            }""")
            page.wait_for_function('typeof window.answer === "function"')
            page.evaluate("""() => {
                reader.close();
                answer(new Response('', {status:201, headers:{Location:'/camera/whep/late-session'}}));
            }""")
            page.wait_for_function('releases.length === 1', timeout=4000)
            page.evaluate('reader.close()')
            self.assertEqual(page.evaluate('releases'), [['/camera/whep/late-session', True]])

    def test_recording_calendar_switches_months_and_clears_stale_clips(self):
        with ThreadingHTTPServer(('127.0.0.1', 0), Portal) as server, sync_playwright() as pw:
            server.camera_ip = '192.168.1.2'
            server.metadata = SimpleNamespace(read=lambda: {'online': False, 'ttl': 0, 'boxes': []})
            threading.Thread(target=server.serve_forever, daemon=True).start()
            try:
                with pw.chromium.launch(channel='chrome', headless=True) as browser:
                    page = browser.new_page(locale='en-US', timezone_id='America/Los_Angeles',
                                            viewport={'width': 390, 'height': 844})
                    serve_ready_camera(page)
                    ready = True
                    page.route('**/api/stream-state', lambda route: route.fulfill(json={'ready': ready}))
                    page.route('**/api/settings', lambda route: route.fulfill(status=503))
                    page.route('**/api/quality', lambda route: route.fulfill(json={'requestedClarity': 4}))
                    start = int(datetime.fromisoformat('2026-02-02T07:59:00+00:00').timestamp())
                    clock_change = int(datetime.fromisoformat('2026-11-01T09:00:00+00:00').timestamp())
                    timed_out = False
                    calendar_requests = []
                    first_month = None

                    def calendar(route):
                        query = route.request.url.split('?', 1)[1]
                        calendar_requests.append(query)
                        if query == 'day=2026-02-01':
                            if timed_out:
                                route.fulfill(status=504)
                            else:
                                route.fulfill(json={'day': '2026-02-01', 'clips': [{'start': start, 'end': start + 120}]})
                        elif query == 'month=2026-02':
                            route.fulfill(json={'month': '2026-02', 'days': [1]})
                        elif query == 'month=2026-11':
                            route.fulfill(json={'month': '2026-11', 'days': [1]})
                        elif query == 'day=2026-11-01':
                            route.fulfill(json={'day': '2026-11-01', 'clips': [
                                {'start': clock_change - 1800, 'end': clock_change - 1740},
                                {'start': clock_change - 120, 'end': clock_change + 120},
                                {'start': clock_change + 1800, 'end': clock_change + 1860},
                            ]})
                        elif query == 'month=2025-12':
                            route.fulfill(status=502)
                        elif query == 'month=' + first_month and first_month != '2026-01':
                            route.fulfill(json={'month': first_month, 'days': []})
                        else:
                            self.assertEqual(query, 'month=2026-01')
                            route.fulfill(json={'month': '2026-01', 'days': []})

                    page.route('**/api/recordings?*', calendar)
                    page.goto(f'http://127.0.0.1:{server.server_port}/camera.html')
                    page.locator('[data-panel="camera"]').click()
                    month = page.locator('#recording-month')
                    first_month = month.input_value()
                    with page.expect_response(lambda reply: f'/api/recordings?month={first_month}' in reply.url):
                        page.get_by_text('SD card calendar', exact=True).click()
                    self.assertEqual(calendar_requests, ['month=' + first_month])
                    month.fill('2026-02')
                    page.get_by_role('button', name='Read dates').click()
                    date = page.get_by_role('button', name='Feb 1, 2026')
                    date.wait_for()
                    self.assertEqual(page.locator('#recording-dates li').count(), 28)
                    self.assertEqual(page.locator('#recording-dates button').count(), 1)
                    self.assertEqual(page.locator('#recording-dates time[datetime="2026-02-02"]').inner_text(), '2')
                    self.assertEqual(page.locator('#recording-weekdays').inner_text().split(), [
                        'Sun', 'Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat'])
                    page.set_viewport_size({'width': 320, 'height': 744})
                    self.assertTrue(page.evaluate('document.documentElement.scrollWidth === innerWidth'))
                    date.click()
                    self.assertEqual(date.get_attribute('aria-pressed'), 'true')
                    clip = page.locator('#recording-clips li')
                    timeline = page.locator('#recording-timeline')
                    spans = timeline.locator('.recording-spans span')
                    clip.wait_for()
                    self.assertTrue(timeline.is_visible())
                    self.assertEqual(spans.count(), 1)
                    self.assertIn('Feb 2', timeline.inner_text())
                    self.assertIn('Feb 1', clip.text_content())
                    self.assertIn('Feb 2', clip.text_content())
                    self.assertIn('America/Los_Angeles', page.locator('#recording-clips-status').text_content())

                    ready = False
                    page.evaluate('reloadStream()')
                    page.get_by_text('The bridge is waiting for the camera.', exact=False).wait_for()
                    self.assertEqual(page.locator('#recording-dates li, #recording-clips li').count(), 0)
                    self.assertTrue(page.get_by_role('button', name='Read dates').is_disabled())
                    self.assertTrue(page.get_by_role('button', name='Next month').is_disabled())
                    self.assertEqual(month.input_value(), '2026-02')

                    ready = True
                    reads_before_reconnect = len(calendar_requests)
                    page.evaluate('reloadStream()')
                    date.wait_for()
                    self.assertEqual(calendar_requests[reads_before_reconnect:], ['month=2026-02'])
                    page.evaluate("""() => {
                      const fetchResponse = window.fetch;
                      window.fetch = async (url, options) => {
                        const response = await fetchResponse(url, options);
                        if (!String(url).startsWith('/api/recordings?day=')) return response;
                        const clips = await response.json();
                        return {ok: response.ok, status: response.status, json: () => new Promise(resolve => {
                          window.finishOldDay = () => {
                            window.fetch = fetchResponse;
                            resolve(clips);
                          };
                        })};
                      };
                    }""")
                    date.click()
                    page.wait_for_function("typeof window.finishOldDay === 'function'")
                    ready = False
                    page.evaluate('reloadStream()')
                    self.assertTrue(page.get_by_role('button', name='Cancel read').is_hidden())
                    ready = True
                    page.evaluate("""async () => {
                      await reloadStream();
                      window.finishOldDay();
                    }""")
                    self.assertEqual(clip.count(), 0)
                    date.click()
                    clip.wait_for()
                    timed_out = True
                    date.click()
                    page.get_by_text('The camera did not reply in time. Try again.', exact=True).wait_for()
                    self.assertEqual(clip.count(), 0)
                    self.assertTrue(timeline.is_hidden())
                    self.assertEqual(spans.count(), 0)
                    self.assertTrue(date.is_enabled())

                    month.fill('2026-01')
                    self.assertEqual(clip.count(), 0)
                    self.assertEqual(date.count(), 0)
                    page.get_by_role('button', name='Previous month').click()
                    page.get_by_text('The camera calendar is unavailable.', exact=False).wait_for()
                    self.assertEqual(month.input_value(), '2025-12')
                    self.assertEqual(page.locator('#recording-dates li, #recording-clips li').count(), 0)

                    page.get_by_role('button', name='Next month').click()
                    page.get_by_text('No recordings this month.').wait_for()
                    self.assertEqual(month.input_value(), '2026-01')
                    self.assertEqual(page.locator('#recording-dates li').count(), 31)
                    self.assertEqual(page.locator('#recording-dates li').first.evaluate(
                        'day => getComputedStyle(day).gridColumnStart'), '5')
                    self.assertEqual(page.locator('#recording-dates button').count(), 0)
                    page.get_by_role('button', name='Next month').click()
                    date.wait_for()
                    self.assertEqual(month.input_value(), '2026-02')
                    self.assertEqual(clip.count(), 0)

                    month.fill('2026-11')
                    page.get_by_role('button', name='Read dates').click()
                    page.get_by_role('button', name='Nov 1, 2026').click()
                    clip.last.wait_for()
                    first, crossing, last = clip.all_text_contents()
                    self.assertIn('GMT-7', first)
                    self.assertIn('GMT-8', last)
                    self.assertIn('GMT-7', crossing)
                    self.assertIn('GMT-8', crossing)
                    self.assertEqual(spans.count(), 3)
                    middle = spans.nth(1)
                    # The local day contains 25 hours. The middle clip starts 118 minutes in.
                    self.assertAlmostEqual(middle.evaluate('(span) => parseFloat(span.style.left)'), 118 / 1500 * 100, places=3)
                    self.assertAlmostEqual(middle.evaluate('(span) => parseFloat(span.style.width)'), 4 / 1500 * 100, places=3)
                    requests_before = list(calendar_requests)
                    page.get_by_label('Clip time zone').select_option('UTC')
                    self.assertIn('8:58', clip.nth(1).inner_text())
                    self.assertIn('9:02', clip.nth(1).inner_text())
                    self.assertIn('UTC', page.locator('#recording-clips-status').inner_text())
                    self.assertAlmostEqual(middle.evaluate('(span) => parseFloat(span.style.left)'), 538 / 1440 * 100, places=3)
                    self.assertAlmostEqual(middle.evaluate('(span) => parseFloat(span.style.width)'), 4 / 1440 * 100, places=3)
                    self.assertEqual(calendar_requests, requests_before)
                    month.fill('2026-12')
                    self.assertEqual(clip.count(), 0)
                    self.assertFalse(page.get_by_label('Clip time zone').is_visible())
                    self.assertTrue(timeline.is_hidden())
            finally:
                server.shutdown()

    def test_secure_viewer_offline_launch_and_retry(self):
        class Viewer(Portal):
            def do_GET(self):
                if self.path == '/camera.html':
                    if self.server.access_status == 403:
                        self.send_error(403)
                        return
                    if self.server.access_status == 302:
                        self.send_response(302)
                        self.send_header('Location', '/manifest.json')
                        self.end_headers()
                        return
                super().do_GET()

        with ThreadingHTTPServer(('127.0.0.1', 0), Viewer) as server, sync_playwright() as pw:
            server.access_status = 200
            server.metadata = SimpleNamespace(read=lambda: {'online': False, 'ttl': 0, 'boxes': []})
            threading.Thread(target=server.serve_forever, daemon=True).start()
            try:
                with pw.chromium.launch(channel='chrome', headless=True) as browser:
                    context = browser.new_context()
                    page = context.new_page()
                    page.set_default_timeout(6000)
                    serve_ready_camera(page)
                    url = f'http://127.0.0.1:{server.server_port}/camera.html'
                    page.goto(url)
                    page.wait_for_function('Boolean(navigator.serviceWorker.controller)')

                    context.set_offline(True)
                    self.assertEqual(page.reload().status, 503)
                    self.assertTrue(page.get_by_role('heading', name='Can’t reach Monai').is_visible())
                    self.assertEqual(page.locator('video').count(), 0)
                    self.assertEqual(page.evaluate('caches.keys()'), [])
                    self.assertTrue(page.evaluate("fetch('/api/detections').then(() => false, () => true)"))

                    context.set_offline(False)
                    with page.expect_navigation() as response:
                        page.get_by_role('link', name='Try again').click()
                    self.assertEqual(response.value.status, 200)
                    self.assertEqual(page.locator('#camera-video').count(), 1)

                    server.access_status = 403
                    self.assertEqual(page.reload().status, 403)
                    self.assertEqual(page.get_by_role('heading', name='Can’t reach Monai').count(), 0)

                    server.access_status = 302
                    redirected = page.reload()
                    self.assertEqual(redirected.status, 200)
                    self.assertTrue(redirected.url.endswith('/manifest.json'))
            finally:
                server.shutdown()

    def test_holding_camera_direction_repeats_bounded_steps_and_stops_on_release_or_blur(self):
        with ThreadingHTTPServer(('127.0.0.1', 0), Portal) as server, sync_playwright() as pw:
            server.metadata = SimpleNamespace(read=lambda: {'online': False, 'ttl': 0, 'boxes': []})
            server.camera_ip = '192.168.1.2'
            threading.Thread(target=server.serve_forever, daemon=True).start()
            try:
                with pw.chromium.launch(channel='chrome', headless=True) as browser:
                    page = browser.new_page(has_touch=True)
                    page.set_default_timeout(6000)
                    moves = []
                    serve_ready_camera(page)
                    page.route('**/api/quality', lambda route: route.fulfill(json={'requestedClarity': 4}))
                    page.route('**/api/settings', lambda route: route.fulfill(json={'values': {'cameraPan': 0.2, 'cameraTilt': 1}}))

                    def nudge(route):
                        moves.append(route.request.post_data_json)
                        route.fulfill(status=204)

                    page.route('**/api/control', nudge)
                    page.goto(f'http://127.0.0.1:{server.server_port}/camera.html')
                    page.get_by_role('button', name='Camera', exact=True).click()
                    left = page.get_by_role('button', name='Pan left')
                    left.click()
                    page.get_by_text('Camera acknowledged movement and stop.').wait_for()
                    self.assertEqual(moves, ['left'])
                    left.focus()
                    page.keyboard.press('Enter')
                    page.get_by_text('Camera acknowledged movement and stop.').wait_for()
                    self.assertEqual(moves, ['left', 'left'])

                    left.focus()
                    page.keyboard.down('Enter')
                    page.get_by_text('Camera acknowledged movement and stop.').wait_for()
                    self.assertEqual(moves, ['left', 'left', 'left'])
                    # Exercise repeat even on browsers that drop focus during a disabled state.
                    left.focus()
                    page.keyboard.down('Enter')
                    page.keyboard.up('Enter')
                    page.wait_for_timeout(250)
                    self.assertEqual(moves, ['left', 'left', 'left'])

                    left.hover()
                    page.mouse.down()
                    page.wait_for_timeout(410)
                    self.assertGreaterEqual(len(moves), 4)
                    page.mouse.up()
                    page.get_by_text('Camera acknowledged movement and stop.').wait_for()
                    count = len(moves)
                    page.wait_for_timeout(300)
                    self.assertEqual(len(moves), count)
                    self.assertEqual(set(moves), {'left'})

                    left.hover()
                    page.mouse.down()
                    page.wait_for_timeout(250)
                    page.evaluate("window.dispatchEvent(new Event('blur'))")
                    page.get_by_text('Camera acknowledged movement and stop.').wait_for()
                    count = len(moves)
                    page.wait_for_timeout(300)
                    self.assertEqual(len(moves), count)
                    page.mouse.up()
                    page.wait_for_timeout(200)
                    self.assertEqual(len(moves), count)
                    target = left.bounding_box()
                    page.touchscreen.tap(target['x']+target['width']/2, target['y']+target['height']/2)
                    page.get_by_text('Camera acknowledged movement and stop.').wait_for()
                    self.assertEqual(len(moves), count+1)

                    for interrupt in ('drag', 'reconnect', 'resize'):
                        left.hover()
                        page.mouse.down()
                        page.wait_for_timeout(250)
                        if interrupt == 'drag':
                            page.mouse.move(1, 1)
                        elif interrupt == 'reconnect':
                            page.evaluate("document.querySelector('#camera-video').dispatchEvent("
                                          "new Event('monai-reset'))")
                        else:
                            page.set_viewport_size({'width': 844, 'height': 390})
                        page.wait_for_timeout(150)
                        stopped = len(moves)
                        left.hover()
                        page.wait_for_timeout(300)
                        self.assertEqual(len(moves), stopped, interrupt)
                        page.mouse.up()
                        page.get_by_text('Camera acknowledged movement and stop.').wait_for()

                    page.evaluate("""() => {
                      window.stallControlPath = '/api/control';
                      window.stalledRequests = 0;
                      const fetchNormally = window.fetch;
                      const timeoutNormally = AbortSignal.timeout.bind(AbortSignal);
                      AbortSignal.timeout = ms => timeoutNormally(ms === 12000 ? 150 : ms);
                      window.fetch = (url, options) => {
                        if (url !== window.stallControlPath) return fetchNormally(url, options);
                        window.stalledRequests++;
                        return new Promise((resolve, reject) => {
                          options?.signal?.addEventListener('abort', () => reject(options.signal.reason), {once:true});
                        });
                      };
                    }""")
                    left.hover()
                    page.mouse.down()
                    try:
                        page.get_by_text('Camera control unconfirmed. Check the live view.').wait_for(timeout=3000)
                        self.assertTrue(page.get_by_role('button', name='Pan right').is_enabled())
                        page.wait_for_timeout(300)
                        self.assertEqual(page.evaluate('window.stalledRequests'), 1)
                    finally:
                        page.mouse.up()

                    count = len(moves)
                    page.evaluate("window.stallControlPath = '/api/settings'")
                    left.click()
                    page.get_by_text('Camera position unavailable. Try reading it again.').wait_for(timeout=3000)
                    self.assertTrue(page.get_by_role('button', name='Pan right').is_enabled())
                    self.assertEqual(len(moves), count + 1)
            finally:
                server.shutdown()

    def test_standalone_viewer_retries_only_its_own_gateway(self):
        root = Path(__file__).resolve().parents[1] / 'web'
        origin = 'http://monai-preview.test'
        gateway = origin + ':9889/reader.js'
        with sync_playwright() as pw, pw.chromium.launch(channel='chrome', headless=True) as browser:
            page = browser.new_page()
            ready = False
            attempts = []

            def fixture(route):
                url = route.request.url
                if url == origin + '/camera.html':
                    route.fulfill(path=root / 'camera.html', content_type='text/html; charset=utf-8')
                elif url in [origin + '/' + name for name in ('buffered.js', 'detections.js', 'recording.js')]:
                    route.fulfill(path=root / url.rsplit('/', 1)[1], content_type='text/javascript')
                elif url.endswith(':9889/reader.js'):
                    attempts.append(url)
                    if ready and url == gateway:
                        route.fulfill(body=READER, content_type='text/javascript')
                    else:
                        route.fulfill(status=503)
                else:
                    route.fulfill(status=404)

            page.route('**/*', fixture)
            page.goto(origin + '/camera.html')
            page.get_by_text('Camera gateway unavailable. Check bridge.').wait_for(timeout=5000)
            self.assertEqual(attempts, [gateway])
            ready = True
            page.get_by_role('button', name='Reconnect').click(timeout=5000)
            page.wait_for_function("document.querySelector('#camera-video').currentTime > 0.2", timeout=5000)
            self.assertEqual(attempts, [gateway, gateway])

    def test_webrtc_waits_for_camera_feed_then_recovers(self):
        with ThreadingHTTPServer(('127.0.0.1', 0), Portal) as server, sync_playwright() as pw:
            server.metadata = SimpleNamespace(read=lambda: {'online': False, 'ttl': 0, 'boxes': []})
            threading.Thread(target=server.serve_forever, daemon=True).start()
            try:
                with pw.chromium.launch(channel='chrome', headless=True) as browser:
                    page = browser.new_page()
                    page.set_default_timeout(8000)
                    ready, checks = False, []

                    def stream_state(route):
                        checks.append(ready)
                        route.fulfill(json={'ready': ready})

                    page.route('**/api/stream-state', stream_state)
                    page.route('**/reader.js', lambda route: route.fulfill(
                        content_type='text/javascript', body=READER + """
                        const Reader = window.MediaMTXWebRTCReader;
                        window.readerAttempts = 0;
                        window.MediaMTXWebRTCReader = class {
                          constructor(options) {
                            ++window.readerAttempts;
                            this.reader = new Reader(options);
                          }
                          close() { this.reader?.close(); }
                        };
                        """))
                    page.goto(f'http://127.0.0.1:{server.server_port}/camera.html')
                    page.get_by_text('The bridge is waiting for the camera.', exact=False).wait_for()
                    page.wait_for_timeout(1800)
                    self.assertGreaterEqual(len(checks), 2)
                    self.assertEqual(page.evaluate('window.readerAttempts'), 0)
                    ready = True
                    page.wait_for_function("document.querySelector('#camera-video').currentTime > 0.2")
                    self.assertEqual(page.locator('#status').text_content(), 'LIVE')
                    self.assertEqual(page.evaluate('window.readerAttempts'), 1)
                    page.locator('#camera-video').evaluate('video => video.pause()')
                    page.get_by_text('Tap play to resume.').wait_for()
                    ready = False
                    page.get_by_text('The bridge is waiting for the camera.', exact=False).wait_for()
                    self.assertTrue(page.locator('#camera-video').evaluate(
                        'video => video.srcObject === null && !video.hasAttribute("src")'))
                    self.assertEqual(page.evaluate('window.readerAttempts'), 1)
                    ready = True
                    page.get_by_text('Tap play to resume live video.', exact=True).wait_for()
                    self.assertEqual(page.evaluate('window.readerAttempts'), 1)
                    page.locator('#playback-btn').click()
                    page.wait_for_function("document.querySelector('#camera-video').currentTime > 0.2")
                    self.assertEqual(page.locator('#status').text_content(), 'LIVE')
                    self.assertEqual(page.evaluate('window.readerAttempts'), 2)
            finally:
                server.shutdown()

    def test_playing_view_clears_on_confirmed_feed_loss_and_recovers(self):
        with ThreadingHTTPServer(('127.0.0.1', 0), Portal) as server, sync_playwright() as pw:
            server.metadata = SimpleNamespace(read=lambda: {'online': False, 'ttl': 0, 'boxes': []})
            threading.Thread(target=server.serve_forever, daemon=True).start()
            try:
                with pw.chromium.launch(channel='chrome', headless=True) as browser:
                    page = browser.new_page()
                    ready, checks = True, []
                    reader = READER.replace('this.canvas =',
                        'window.readerStarts = (window.readerStarts || 0) + 1; this.canvas =')
                    serve_ready_camera(page, reader)

                    def stream_state(route):
                        checks.append(ready)
                        route.fulfill(json={'ready': ready})

                    page.route('**/api/stream-state', stream_state)
                    page.route('**/api/detections', lambda route: route.fulfill(json={
                        'online': True, 'ttl': 450, 'boxes': [[1000, 1500, 2500, 4600]], 'people': []
                    }))
                    page.goto(f'http://127.0.0.1:{server.server_port}/camera.html')
                    baby = page.locator('.baby-outline')
                    baby.wait_for()
                    player = page.locator('#camera-video')
                    previous = player.evaluate('video => video.currentTime')
                    ready = None
                    with page.expect_response(lambda res: '/api/stream-state' in res.url):
                        page.evaluate("document.dispatchEvent(new Event('visibilitychange'))")
                    page.wait_for_function('start => document.querySelector("#camera-video").currentTime > start + 0.3', arg=previous)
                    self.assertEqual(page.evaluate('readerStarts'), 1)
                    self.assertTrue(baby.is_visible())

                    ready = False
                    page.get_by_text('The bridge is waiting for the camera.', exact=False).wait_for(timeout=6000)
                    self.assertTrue(player.evaluate("video => video.srcObject === null && !video.hasAttribute('src')"))
                    self.assertEqual(baby.count(), 0)
                    self.assertEqual(page.evaluate('readerStarts'), 1)

                    ready = True
                    page.evaluate("window.dispatchEvent(new Event('online'))")
                    baby.wait_for(timeout=5000)
                    self.assertTrue(player.evaluate('video => !video.paused && video.srcObject.active'))
                    self.assertEqual(page.evaluate('readerStarts'), 2)
                    self.assertIn(None, checks)
                    self.assertIn(False, checks)
            finally:
                server.shutdown()

    def test_access_denial_prompts_for_sign_in_instead_of_retrying_media(self):
        checks, media_requests = [], []
        status = 403

        class AccessFixture(Portal):
            def do_GET(self):
                if self.path != '/api/stream-state':
                    return super().do_GET()
                checks.append(self.headers.get('X-Requested-With'))
                self.send_response(status or 200)
                if status == 302:
                    self.send_header('Location', '/fixture-login')
                if not status:
                    self.send_header('Content-Type', 'application/json')
                self.end_headers()
                if not status:
                    self.wfile.write(b'{"ready":false}')

        with ThreadingHTTPServer(('127.0.0.1', 0), AccessFixture) as server, sync_playwright() as pw:
            threading.Thread(target=server.serve_forever, daemon=True).start()
            try:
                with pw.chromium.launch(channel='chrome', headless=True) as browser:
                    page = browser.new_page(service_workers='block')
                    page.set_default_timeout(5000)

                    def access_page(route):
                        response = route.fetch()
                        source = response.text().replace('data-local-gateway', 'data-local-gateway data-buffered-only', 1)
                        if ' data-controls>' not in source:
                            source = source.replace('data-buffered-only', 'data-buffered-only data-controls', 1)
                        route.fulfill(body=source, content_type='text/html; charset=utf-8')

                    def no_media(route):
                        media_requests.append(route.request.url)
                        route.abort()

                    page.route('**/camera.html', access_page)
                    page.route('**/fixture-login', no_media)
                    page.route('**/live/**', no_media)
                    url = f'http://127.0.0.1:{server.server_port}/camera.html'
                    sign_in = page.get_by_role('link', name='Sign in again')
                    for status in (403, 302, 401):
                        with self.subTest(status=status):
                            before = len(checks)
                            page.goto(url)
                            sign_in.wait_for()
                            self.assertFalse(page.get_by_role('button', name='Reconnect').is_visible())
                            self.assertEqual(checks[before:], ['XMLHttpRequest'])
                            self.assertTrue(page.locator('#camera-video').evaluate(
                                'video => video.srcObject === null && !video.hasAttribute("src")'))
                    status = 0
                    sign_in.click()
                    page.get_by_text('The bridge is waiting for the camera.', exact=False).wait_for()
                    self.assertFalse(sign_in.is_visible())
                    self.assertEqual(media_requests, [])

                    denied = []

                    def deny_control(route):
                        denied.append(route.request.url.rsplit('/', 1)[-1])
                        if denied[-1] == 'control':
                            route.fulfill(status=302, headers={'Location': '/fixture-login'})
                        else:
                            route.fulfill(status=403)

                    page.route('**/api/settings', deny_control)
                    page.route('**/api/control', deny_control)
                    page.route('**/api/quality', lambda route: route.fulfill(json={'requestedClarity': 2}))
                    for label, endpoint in (('Read camera position', 'settings'), ('480p', 'control')):
                        with self.subTest(control=endpoint):
                            page.get_by_role('button', name='Camera', exact=True).click()
                            page.evaluate("""
                                const player = document.querySelector('#camera-video');
                                player.srcObject = new MediaStream();
                                player.dataset.view = 'fixture-view';
                            """)
                            before = len(checks)
                            page.get_by_role('button', name=label, exact=True).click()
                            sign_in.wait_for()
                            self.assertFalse(page.get_by_role('button', name='Reconnect').is_visible())
                            self.assertTrue(page.locator('#camera-video').evaluate(
                                'video => video.srcObject === null && !video.dataset.view'))
                            page.evaluate("document.dispatchEvent(new Event('visibilitychange'))")
                            self.assertEqual(checks[before:], [])
                            self.assertEqual(denied[-1], endpoint)
                            sign_in.click()
                            page.get_by_text('The bridge is waiting for the camera.', exact=False).wait_for()
                    self.assertEqual(denied, ['settings', 'control'])
                    self.assertEqual(media_requests, [])
            finally:
                server.shutdown()

    def test_expired_access_clears_recording_dates_and_requests_sign_in(self):
        with ThreadingHTTPServer(('127.0.0.1', 0), Portal) as server, sync_playwright() as pw:
            server.metadata = SimpleNamespace(read=lambda: {'online': False, 'ttl': 0, 'boxes': []})
            threading.Thread(target=server.serve_forever, daemon=True).start()
            try:
                with pw.chromium.launch(channel='chrome', headless=True) as browser:
                    page = browser.new_page(service_workers='block')
                    serve_ready_camera(page)
                    dates = []
                    redirects = []
                    page.route('**/buffered.js', lambda route: route.fulfill(
                        body='window.MonaiBufferedPlayback = () => () => {};', content_type='text/javascript'))

                    def access_page(route):
                        response = route.fetch()
                        source = response.text().replace('data-local-gateway', 'data-local-gateway data-buffered-only', 1)
                        if ' data-controls>' not in source:
                            source = source.replace('data-buffered-only', 'data-buffered-only data-controls', 1)
                        route.fulfill(body=source, content_type='text/html; charset=utf-8')

                    def calendar(route):
                        query = route.request.url.split('?', 1)[1]
                        field, value = query.split('=')
                        dates.append(field)
                        if field == 'month':
                            route.fulfill(json={'month': value, 'days': [1]})
                        else:
                            route.fulfill(status=302, headers={'Location': '/fixture-login'})

                    def redirected(route):
                        redirects.append(route.request.url)
                        route.abort()

                    page.route('**/camera.html', access_page)
                    page.route('**/api/settings', lambda route: route.fulfill(json={'values': {}}))
                    page.route('**/api/recordings?*', calendar)
                    page.route('**/fixture-login', redirected)
                    page.goto(f'http://127.0.0.1:{server.server_port}/camera.html')
                    page.get_by_role('button', name='Camera', exact=True).click()
                    page.get_by_text('SD card calendar', exact=True).click()
                    page.locator('#recording-dates button').click()
                    page.get_by_role('link', name='Sign in again').wait_for(timeout=3000)
                    self.assertEqual(page.locator('#recording-dates li, #recording-clips li').count(), 0)
                    self.assertTrue(page.get_by_role('button', name='Read dates').is_disabled())
                    self.assertEqual(dates, ['month', 'day'])
                    self.assertEqual(redirects, [])
            finally:
                server.shutdown()

    def test_webrtc_retries_when_no_first_frame_arrives(self):
        with ThreadingHTTPServer(('127.0.0.1', 0), Portal) as server, sync_playwright() as pw:
            threading.Thread(target=server.serve_forever, daemon=True).start()
            try:
                with pw.chromium.launch(channel='chrome', headless=True) as browser:
                    page = browser.new_page()
                    page.add_init_script("""(() => {
                      const now = Date.now;
                      let elapsed = 0;
                      Date.now = () => now() + elapsed;
                      window.advanceStartupClock = () => { elapsed += 20000; };
                    })();""")
                    serve_ready_camera(page, READER + """
                      const PlayingReader = window.MediaMTXWebRTCReader;
                      window.readerAttempts = 0;
                      window.closedReaders = 0;
                      window.MediaMTXWebRTCReader = class {
                        constructor(options) {
                          if (++window.readerAttempts > 1) this.reader = new PlayingReader(options);
                        }
                        close() {
                          window.closedReaders++;
                          this.reader?.close();
                        }
                      };
                    """)
                    page.route('**/api/detections', lambda route: route.fulfill(
                        json={'online': True, 'ttl': 0, 'boxes': []}))
                    page.goto(f'http://127.0.0.1:{server.server_port}/camera.html')
                    page.wait_for_function('window.readerAttempts === 1')
                    page.evaluate('advanceStartupClock()')
                    page.get_by_text('No video frames arrived.', exact=False).wait_for(timeout=4000)
                    page.wait_for_function("window.readerAttempts === 2 && document.querySelector('video').currentTime > .1")
                    self.assertEqual(page.evaluate('window.closedReaders'), 1)

                    page.evaluate("""() => {
                      const video = document.querySelector('video');
                      video.removeAttribute('autoplay');
                      video.play = () => Promise.reject(new DOMException('Autoplay blocked', 'NotAllowedError'));
                      reloadStream();
                    }""")
                    page.get_by_text('Tap play to start video', exact=True).wait_for()
                    page.evaluate('advanceStartupClock()')
                    page.wait_for_timeout(1750)
                    self.assertEqual(page.evaluate('window.readerAttempts'), 3)
                    self.assertEqual(page.locator('#status').text_content(), 'PAUSED')
            finally:
                server.shutdown()

    def test_direct_mp4_retries_when_no_first_frame_arrives_but_waits_for_autoplay_permission(self):
        try:
            ffmpeg = find_media_tool('ffmpeg')
        except FileNotFoundError:
            self.skipTest('Requires FFmpeg')
        clip = subprocess.check_output([
            ffmpeg, '-v', 'error', '-f', 'lavfi', '-i', 'color=s=160x90:r=15',
            '-t', '6', '-c:v', 'libx264', '-pix_fmt', 'yuv420p',
            '-movflags', 'empty_moov+default_base_moof+frag_keyframe',
            '-frag_duration', '250000', '-f', 'mp4', 'pipe:1',
        ], timeout=10)
        requests = []
        release = threading.Event()
        started = threading.Event()

        class Viewer(Portal):
            def stream_mp4(self, variant, view=None):
                if view not in requests:
                    requests.append(view)
                self.send_response(200)
                self.send_header('Content-Type', 'video/mp4')
                if len(requests) == 2:
                    self.send_header('Content-Length', str(len(clip)))
                    self.end_headers()
                    self.wfile.write(clip)
                    return
                self.end_headers()
                self.wfile.flush()
                started.set()
                release.wait(timeout=15)

        with ThreadingHTTPServer(('127.0.0.1', 0), Viewer) as server, sync_playwright() as pw:
            server.lan_network = ipaddress.IPv4Network('127.0.0.0/8')
            server.metadata = SimpleNamespace(views={})
            threading.Thread(target=server.serve_forever, daemon=True).start()
            try:
                with pw.chromium.launch(channel='chrome', headless=True) as browser:
                    page = browser.new_page()
                    page.add_init_script("""(() => {
                      window.MediaSource = window.ManagedMediaSource = undefined;
                      const now = Date.now;
                      let elapsed = 0;
                      Date.now = () => now() + elapsed;
                      window.advanceStartupClock = () => { elapsed += 20000; };
                    })();""")
                    serve_ready_camera(page)
                    page.goto(f'http://127.0.0.1:{server.server_port}/camera.html', wait_until='domcontentloaded')
                    page.wait_for_function("document.querySelector('#camera-video').src.includes('/live/')")
                    self.assertTrue(started.wait(timeout=3))
                    video = page.locator('#camera-video')
                    first = video.get_attribute('data-view')
                    self.assertEqual(requests, [first])
                    page.evaluate('advanceStartupClock()')
                    page.get_by_text('No video frames arrived.', exact=False).wait_for(timeout=4000)
                    self.assertFalse(video.get_attribute('src'))
                    page.wait_for_function("""old => {
                      const video = document.querySelector('#camera-video');
                      return video.dataset.view !== old && video.currentTime > 0.1;
                    }""", arg=first, timeout=6000)
                    self.assertEqual(len(requests), 2)

                    page.evaluate("""() => {
                      const video = document.querySelector('#camera-video');
                      video.removeAttribute('autoplay');
                      video.play = () => Promise.reject(new DOMException('Autoplay blocked', 'NotAllowedError'));
                      reloadStream();
                    }""")
                    page.get_by_text('Tap play to start video.', exact=True).wait_for()
                    page.wait_for_function("document.querySelector('#camera-video').src.includes('/live/')")
                    blocked = video.get_attribute('data-view')
                    page.evaluate('advanceStartupClock()')
                    page.wait_for_timeout(1900)
                    self.assertEqual(video.get_attribute('data-view'), blocked)
                    self.assertEqual(page.locator('#status').text_content(), 'PAUSED')
            finally:
                release.set()
                server.shutdown()

    def test_managed_media_source_only_uses_timed_buffer_and_restores_direct_fallback(self):
        try:
            ffmpeg = find_media_tool('ffmpeg')
        except FileNotFoundError:
            self.skipTest('Requires FFmpeg')
        clip = subprocess.check_output([
            ffmpeg, '-v', 'error', '-f', 'lavfi', '-i', 'color=s=160x90:r=15',
            '-f', 'lavfi', '-i', 'anullsrc=r=48000:cl=mono', '-t', '6',
            '-c:v', 'libx264', '-pix_fmt', 'yuv420p', '-c:a', 'aac',
            '-movflags', 'empty_moov+default_base_moof+frag_keyframe',
            '-frag_duration', '250000', '-f', 'mp4', 'pipe:1',
        ], timeout=10)
        with ThreadingHTTPServer(('127.0.0.1', 0), Portal) as server, sync_playwright() as pw:
            server.lan_network = ipaddress.IPv4Network('127.0.0.0/8')
            server.metadata = object()
            threading.Thread(target=server.serve_forever, daemon=True).start()
            try:
                with pw.chromium.launch(channel='chrome', headless=True) as browser:
                    page = browser.new_page(viewport={'width': 390, 'height': 844})
                    page.add_init_script("""(() => {
                      const NativeSource = window.MediaSource;
                      window.MediaSource = undefined;
                      window.ManagedMediaSource = class extends NativeSource {
                        static isTypeSupported(codec) {
                          return !window.rejectManagedSource && NativeSource.isTypeSupported(codec);
                        }
                      };
                    })();""")
                    serve_ready_camera(page)

                    def frames(route):
                        position = int(route.request.url.rsplit('=', 1)[1])
                        rendered = [[round(i * 1000 / 15), [[1000, 1500, 3400, 5100]], []] for i in range(90)]
                        route.fulfill(json={'frames': rendered, 'latest': position + 1000})

                    requests = []

                    def media(route):
                        requests.append(route.request.resource_type)
                        route.fulfill(body=clip, content_type='video/mp4')

                    page.route('**/api/frames/**', frames)
                    page.route('**/live/*.mp4?*', media)
                    page.goto(f'http://127.0.0.1:{server.server_port}/camera.html')
                    video = page.locator('#camera-video')
                    page.wait_for_function("""() => {
                      const video = document.querySelector('#camera-video');
                      return video.currentTime > 0.15 && document.querySelector('.baby-outline');
                    }""", timeout=7000)
                    self.assertEqual(requests, ['fetch'])
                    self.assertTrue(video.evaluate('video => video.src.startsWith("blob:") && video.disableRemotePlayback'))
                    previous_view = video.get_attribute('data-view')
                    page.evaluate('window.rejectManagedSource = true; reloadStream()')
                    page.wait_for_function("""old => {
                      const video = document.querySelector('#camera-video');
                      return video.dataset.view && video.dataset.view !== old && !video.src.startsWith('blob:') &&
                        video.currentTime > 0.15 && !video.disableRemotePlayback && document.querySelector('.baby-outline');
                    }""", arg=previous_view, timeout=7000)
                    self.assertEqual(requests[:2], ['fetch', 'fetch'])
                    self.assertIn('media', requests[2:])
            finally:
                server.shutdown()

    def test_buffered_viewer_preserves_overlays_after_ingest_recovers(self):
        try:
            ffmpeg = find_media_tool('ffmpeg')
        except FileNotFoundError:
            self.skipTest('Requires FFmpeg')
        def media(*audio_input):
            return subprocess.check_output([
                ffmpeg, '-v', 'error', '-f', 'lavfi', '-i', 'color=s=160x90:r=15', *audio_input,
                '-t', '6', '-c:v', 'libx264', '-pix_fmt', 'yuv420p',
                '-movflags', 'empty_moov+default_base_moof+frag_keyframe',
                '-frag_duration', '250000', '-f', 'mp4', 'pipe:1',
            ], timeout=10)

        video = media()
        video_with_audio = media('-f', 'lavfi', '-i', 'anullsrc=r=48000:cl=mono')
        with ThreadingHTTPServer(('127.0.0.1', 0), Portal) as server, sync_playwright() as pw:
            server.metadata = SimpleNamespace(read=lambda: {'online': False, 'ttl': 0, 'boxes': []})
            server.lan_network = ipaddress.IPv4Network('127.0.0.0/8')
            server.metadata = object()  # Playback and metadata responses are intercepted below.
            threading.Thread(target=server.serve_forever, daemon=True).start()
            try:
                with pw.chromium.launch(channel='chrome', headless=True) as browser:
                    page = browser.new_page()
                    page.set_default_timeout(6000)
                    ready, drift, requests = False, False, []
                    fail_mse = fail_metadata = audio_present = False
                    page.add_init_script("""(() => {
                      Object.defineProperty(document, 'pictureInPictureEnabled', {value:false});
                      const video = HTMLVideoElement.prototype;
                      video.webkitSupportsPresentationMode = function (mode) {
                        return this.readyState > 0 && mode === 'picture-in-picture';
                      };
                      video.webkitSetPresentationMode = function (mode) {
                        this.webkitPresentationMode = mode;
                        this.dispatchEvent(new Event('webkitpresentationmodechanged'));
                      };
                    })();""")
                    page.route('**/api/stream-state', lambda route: route.fulfill(json={'ready': ready}))

                    def detections(route):
                        if fail_metadata:
                            route.fulfill(status=503)
                            return
                        position = int(route.request.url.rsplit('=', 1)[1])
                        gap = 20000 if drift and len(requests) == 1 else 1500
                        moments = (round(frame * 1000 / 15) for frame in range(90))
                        frames = [[moment, [[1000, 2000, 3000, 5000]], [[6000, 2000, 8000, 8000]]]
                                  for moment in moments if position - 200 <= moment <= position + 2000]
                        route.fulfill(json={'frames': frames, 'latest': position + gap})

                    page.route('**/api/frames/**', detections)

                    def stream(route):
                        requests.append(route.request.url)
                        if fail_mse and route.request.resource_type == 'fetch':
                            route.fulfill(body=b'invalid init', content_type='video/mp4')
                        else:
                            route.fulfill(body=video_with_audio if audio_present else video, content_type='video/mp4')

                    page.route('**/live/**', stream)
                    page.goto(f'http://127.0.0.1:{server.server_port}/')
                    page.get_by_text('The bridge is waiting for the camera.', exact=False).wait_for()
                    self.assertEqual(requests, [])
                    self.assertFalse(page.locator('#float-btn').is_visible())
                    ready = True
                    page.wait_for_function("document.querySelector('video').currentTime > 0.2")
                    self.assertTrue(page.locator('#camera-video').evaluate("video => video.src.startsWith('blob:')"))
                    audio_status = page.get_by_text('No audio track in this stream.', exact=True)
                    audio_status.wait_for()
                    self.assertIn('?view=', requests[0])
                    self.assertTrue(page.locator('#show-person').is_enabled())
                    baby, person = page.locator('.baby-outline'), page.locator('.person-outline')
                    baby.wait_for()
                    person.wait_for()
                    with page.expect_response(lambda response: '/api/frames/' in response.url and response.status == 503):
                        fail_metadata = True
                    page.wait_for_timeout(100)
                    self.assertEqual((baby.count(), person.count()), (1, 1))
                    baby.wait_for(state='detached', timeout=1700)
                    self.assertEqual(person.count(), 0)
                    fail_metadata = False
                    baby.wait_for()
                    person.wait_for()
                    page.get_by_role('button', name='Float video').click()
                    self.assertTrue(page.get_by_role('button', name='Return video').is_visible())
                    stayed_floating = page.evaluate("""() => {
                      const video = document.querySelector('#camera-video');
                      const previous = video.dataset.view, clock = Date.now;
                      const started = clock(), mediaStart = video.currentTime;
                      let hidden = true, current = mediaStart;
                      Object.defineProperty(document, 'hidden', {configurable:true, get:() => hidden});
                      Object.defineProperty(video, 'currentTime', {configurable:true, get:() => current});
                      Object.defineProperty(video, 'buffered', {configurable:true,
                        get:() => ({length:1, start:() => 0, end:() => current + 0.5})});
                      try {
                        document.dispatchEvent(new Event('visibilitychange'));
                        hidden = false;
                        current += 9;
                        Date.now = () => started + 9000;
                        document.dispatchEvent(new Event('visibilitychange'));
                        return video.dataset.view === previous;
                      } finally {
                        Date.now = clock;
                        delete document.hidden;
                        delete video.currentTime;
                        delete video.buffered;
                      }
                    }""")
                    self.assertTrue(stayed_floating)
                    page.get_by_role('button', name='Return video').click()
                    self.assertTrue(page.get_by_role('button', name='Float video').is_visible())
                    baseline = page.locator('#listen-level-row').bounding_box()['y']
                    shifted = page.evaluate("""() => {
                      const status = document.querySelector('#box-state');
                      status.textContent = 'Detection data unavailable';
                      return document.querySelector('#listen-level-row').getBoundingClientRect().top;
                    }""")
                    self.assertAlmostEqual(baseline, shifted, delta=1)
                    page.locator('#show-baby').uncheck()
                    page.locator('#show-person').uncheck()
                    audio_present = True
                    drift = True
                    view = requests[0].split('view=')[1]
                    page.wait_for_function("""old => {
                      const video = document.querySelector('video');
                      return video.dataset.view && video.dataset.view !== old && video.currentTime > 0.2;
                    }""", arg=view, timeout=8000)
                    self.assertEqual(len(requests), 2)
                    self.assertFalse(page.locator('#show-person').is_checked())
                    self.assertFalse(audio_status.is_visible())
                    self.assertTrue(page.locator('#camera-video').evaluate('video => video.muted'))

                    drift = False
                    fail_mse = True
                    requests.clear()
                    page.reload(wait_until='domcontentloaded')
                    page.wait_for_function("""() => {
                      const video = document.querySelector('video');
                      return video.currentTime > 0.2 && video.src.includes('/live/') && !!video.dataset.view;
                    }""", timeout=8000)
                    self.assertEqual(len(requests), 2)
                    self.assertNotEqual(requests[0], requests[1])

                    fail_mse = False
                    requests.clear()
                    page.add_init_script("""(() => {
                      const fetchMedia = window.fetch;
                      let held = false;
                      window.fetch = async (url, options) => {
                        const response = await fetchMedia(url, options);
                        if (held || !url.startsWith('/live/') || !response.ok) return response;
                        held = true;
                        const media = new Uint8Array(await response.arrayBuffer());
                        return new Response(new ReadableStream({start(controller) {
                          controller.enqueue(media);
                          window.interruptMedia = () => controller.error(new TypeError('Connection lost'));
                        }}));
                      };
                    })();""")
                    page.reload(wait_until='domcontentloaded')
                    page.wait_for_function("document.querySelector('video').currentTime > 0.2")
                    previous = page.locator('#camera-video').get_attribute('data-view')
                    page.unroute('**/api/stream-state')
                    page.route('**/api/stream-state', lambda route: route.abort())
                    page.evaluate('window.interruptMedia()')
                    page.get_by_text('The camera portal is unreachable.', exact=False).wait_for()
                    self.assertEqual(len(requests), 1)
                    page.unroute('**/api/stream-state')
                    page.route('**/api/stream-state', lambda route: route.fulfill(json={'ready': True}))
                    page.evaluate("window.dispatchEvent(new Event('online'))")
                    page.wait_for_function("""old => {
                      const video = document.querySelector('video');
                      return video.dataset.view && video.dataset.view !== old &&
                             video.src.startsWith('blob:') && video.currentTime > 0.2;
                    }""", arg=previous)
                    self.assertTrue(page.locator('#show-person').is_enabled())

                    page.reload(wait_until='domcontentloaded')
                    page.wait_for_function("document.querySelector('video').currentTime > 0.2")
                    previous = page.locator('#camera-video').get_attribute('data-view')
                    page.evaluate("""() => {
                      Object.defineProperty(document, 'hidden', {configurable:true, get:() => true});
                      document.dispatchEvent(new Event('visibilitychange'));
                      window.interruptMedia();
                    }""")
                    page.get_by_text('The camera video connection was interrupted.', exact=False).wait_for()
                    page.wait_for_timeout(1800)
                    self.assertEqual(page.locator('#camera-video').get_attribute('data-view'), previous)
                    page.evaluate("""() => {
                      delete document.hidden;
                      document.dispatchEvent(new Event('visibilitychange'));
                    }""")
                    page.wait_for_function("""old => {
                      const video = document.querySelector('video');
                      return video.dataset.view && video.dataset.view !== old && video.currentTime > 0.2;
                    }""", arg=previous, timeout=2200)

                    page.add_init_script("""(() => {
                      const media = HTMLMediaElement.prototype;
                      const src = Object.getOwnPropertyDescriptor(media, 'src');
                      Object.defineProperty(media, 'src', {...src, set(value) {
                        if (value.startsWith('blob:')) this.removeAttribute('autoplay');
                        src.set.call(this, value);
                      }});
                      const play = media.play, timer = window.setTimeout;
                      media.play = function () {
                        if (!this.src.startsWith('blob:')) return play.call(this);
                        if (sessionStorage.getItem('denied')) {
                          return Promise.reject(new DOMException('Autoplay denied', 'NotAllowedError'));
                        }
                        if (!sessionStorage.getItem('play-allowed')) return new Promise(() => {});
                        return play.call(this);
                      };
                      window.setTimeout = (callback, delay, ...args) =>
                        timer(callback, delay === 15000 ? 1500 : delay, ...args);
                    })();""")
                    page.reload(wait_until='domcontentloaded')
                    page.wait_for_function("""() => {
                      const video = document.querySelector('#camera-video');
                      return video.src.startsWith('blob:') && video.buffered.length && video.currentTime === 0;
                    }""")
                    page.wait_for_function("document.querySelector('#camera-video').src.includes('/live/')",
                                           timeout=4500)

                    page.evaluate("sessionStorage.setItem('denied', '1')")
                    page.reload(wait_until='domcontentloaded')
                    page.get_by_text('Tap play to start video.', exact=True).wait_for()
                    page.wait_for_timeout(1750)
                    self.assertTrue(page.locator('#camera-video').evaluate("v => v.src.startsWith('blob:')"))
                    page.evaluate("""() => {
                      sessionStorage.removeItem('denied');
                      sessionStorage.setItem('play-allowed', '1');
                      return document.querySelector('#camera-video').play();
                    }""")
                    page.wait_for_function("document.querySelector('#camera-video').currentTime > 0.2")
            finally:
                server.shutdown()

    def test_create_virtual_fence_with_live_video_coordinates(self):
        with ThreadingHTTPServer(('127.0.0.1', 0), Portal) as server, sync_playwright() as pw:
            server.metadata = SimpleNamespace(read=lambda: {'online': False, 'ttl': 0, 'boxes': []})
            server.camera_ip = '192.168.1.2'
            threading.Thread(target=server.serve_forever, daemon=True).start()
            try:
                with pw.chromium.launch(channel='chrome', headless=True) as browser:
                    page = browser.new_page(viewport={'width': 390, 'height': 844}, has_touch=True)
                    serve_ready_camera(page)
                    initial = {'points': None, 'enabled': False, 'sensitivity': 2, 'rotate': False}
                    region, writes = initial, []

                    def settings(route):
                        nonlocal region
                        edit = route.request.post_data_json
                        if edit:
                            self.assertTrue(valid_setting_request(edit))
                            writes.append(edit)
                            region = edit['value']
                        route.fulfill(json={
                            'at': '2026-12-27T00:00:00Z',
                            'values': {'fenceRegion': region},
                            'fields': {'fenceRegion': {'label': 'Virtual fence boundary',
                                                       'type': 'fence-editor', 'editable': True}},
                        })

                    page.route('**/api/settings', settings)
                    page.goto(f'http://127.0.0.1:{server.server_port}/camera.html')
                    page.wait_for_function("document.querySelector('video').currentTime > 0")
                    page.locator('[data-panel="ai"]').click()
                    page.get_by_text('Camera AI settings', exact=True).click()
                    page.get_by_role('button', name='Draw boundary').click()
                    page.get_by_role('button', name='Cancel', exact=True).click()
                    self.assertEqual(writes, [])
                    page.get_by_role('button', name='Draw boundary').click()
                    drawing = page.locator('.fence-drawing')
                    requested = [(0.2, 0.2), (0.8, 0.2), (0.8, 0.7), (0.2, 0.7)]
                    for i, (x, y) in enumerate(requested):
                        if i == 2:
                            page.set_viewport_size({'width': 844, 'height': 390})
                        drawing.scroll_into_view_if_needed()
                        position = drawing.evaluate("""(drawing, [x, y, resize]) => {
                            const video = document.querySelector('#camera-video');
                            if (resize) {
                                drawing.parentElement.style.width = '100%';
                                drawing.parentElement.style.height =
                                    (video.clientWidth * video.videoHeight / video.videoWidth * 0.45) + 'px';
                            }
                            const box = video.getBoundingClientRect();
                            const scale = Math.min(box.width / video.videoWidth, box.height / video.videoHeight);
                            const width = video.videoWidth * scale, height = video.videoHeight * scale;
                            const clientX = box.left + (box.width - width) / 2 + x * width;
                            const clientY = box.top + (box.height - height) / 2 + y * height;
                            if (resize) {
                                // Test after layout and before asynchronous resize observers run.
                                drawing.dispatchEvent(new MouseEvent('click', {clientX, clientY, bubbles:true}));
                            }
                            return [clientX, clientY];
                        }""", [x, y, i == 2])
                        if i != 2:
                            page.mouse.click(*position)
                    render = drawing.locator('polygon')
                    self.assertEqual(len(render.get_attribute('points').split()), 4)
                    # The extra space beside the letterboxed picture isn't part of the boundary.
                    outside = drawing.evaluate("""drawing => {
                        const box = drawing.parentElement.getBoundingClientRect();
                        return [box.left + 4, box.top + box.height / 2];
                    }""")
                    page.mouse.click(*outside)
                    self.assertEqual(len(render.get_attribute('points').split()), 4)
                    self.assertEqual(writes, [])
                    page.once('dialog', lambda dialog: dialog.accept())
                    page.get_by_role('button', name='Save and turn on fence').click()
                    page.locator('#ai-reported-at').get_by_text('Saved and confirmed by the camera.').wait_for()
                    self.assertEqual(len(writes), 1)
                    self.assertEqual(writes[0]['expected'], initial)
                    self.assertTrue(region['enabled'])
                    for actual, fraction in zip(region['points'], [axis for pair in requested for axis in pair], strict=True):
                        self.assertAlmostEqual(actual / 10000, fraction, delta=0.01)
                    saved = region
                    page.get_by_role('button', name='Edit boundary').click()
                    page.set_viewport_size({'width': 390, 'height': 844})
                    drawing.evaluate("element => {element.parentElement.style.height = '';}")
                    drawing.scroll_into_view_if_needed()
                    points = drawing.evaluate("""(element, coordinates) => {
                      const matrix = element.querySelector('g').getScreenCTM();
                      return coordinates.map(([x, y]) => {
                        const point = new DOMPoint(x, y).matrixTransform(matrix);
                        return {x:point.x, y:point.y};
                      });
                    }""", [saved['points'][:2], [2700, 3200]])
                    original_outline = render.get_attribute('points')
                    cdp = page.context.new_cdp_session(page)
                    for end in ('touchCancel', 'touchEnd'):
                        cdp.send('Input.dispatchTouchEvent', {'type':'touchStart', 'touchPoints':[points[0]]})
                        cdp.send('Input.dispatchTouchEvent', {'type':'touchMove', 'touchPoints':[points[1]]})
                        cdp.send('Input.dispatchTouchEvent', {'type':end, 'touchPoints':[]})
                        if end == 'touchCancel':
                            self.assertEqual(render.get_attribute('points'), original_outline)
                    self.assertEqual(len(render.get_attribute('points').split()), 4)
                    self.assertEqual(len(writes), 1)
                    page.get_by_role('button', name='Save and turn on fence').click()
                    page.locator('#ai-reported-at').get_by_text('Saved and confirmed by the camera.').wait_for()
                    self.assertEqual(writes[1]['expected'], saved)
                    self.assertEqual(region['points'][2:], saved['points'][2:])
                    for actual, expected in zip(region['points'][:2], [2700, 3200], strict=True):
                        self.assertAlmostEqual(actual, expected, delta=100)
            finally:
                server.shutdown()

    def test_soothing_playback_status_and_stop_are_separate_from_automatic_soothing(self):
        with ThreadingHTTPServer(('127.0.0.1', 0), Portal) as server, sync_playwright() as pw:
            server.camera_ip = '192.168.1.2'
            server.metadata = SimpleNamespace(read=lambda: {'online': False, 'ttl': 0, 'boxes': []})
            threading.Thread(target=server.serve_forever, daemon=True).start()
            try:
                with pw.chromium.launch(channel='chrome', headless=True) as browser:
                    page = browser.new_page(viewport={'width': 390, 'height': 844})
                    serve_ready_camera(page)
                    writes = []
                    playback = 1

                    def settings(route):
                        nonlocal playback
                        edit = route.request.post_data_json
                        if edit:
                            self.assertTrue(valid_setting_request(edit))
                            writes.append(edit)
                            playback = 0
                        route.fulfill(json=filter_snapshot(json.dumps({
                            'at': '2026-12-27T00:00:00Z', 'connected': True,
                            'values': {'soothingPlayback': playback, 'soothing': True},
                            'editable': ['soothingPlayback', 'soothing'],
                        })))

                    page.route('**/api/settings', settings)
                    page.goto(f'http://127.0.0.1:{server.server_port}/camera.html')
                    page.locator('[data-panel="ai"]').click()
                    page.get_by_text('Camera AI settings', exact=True).click()
                    stop = page.get_by_role('button', name='Stop soothing playback')
                    stop.wait_for()
                    page.locator('#setting-soothingPlayback + dd').get_by_text('Playing', exact=False).wait_for()
                    stop.click()
                    page.locator('#setting-soothingPlayback + dd').get_by_text('Stopped', exact=True).wait_for()
                    self.assertTrue(stop.is_hidden())
                    self.assertTrue(page.locator('#setting-soothing + dd input').is_checked())
                    self.assertEqual(writes, [{'field': 'soothingPlayback', 'expected': 1, 'value': 0}])
                    for expected, value in ((0, 1), (1, 2), (1, False), ('1', 0)):
                        self.assertFalse(valid_setting_request({'field': 'soothingPlayback',
                                                                'expected': expected, 'value': value}))
            finally:
                server.shutdown()

    def test_camera_settings_edit_and_conflict(self):
        with ThreadingHTTPServer(('127.0.0.1', 0), Portal) as server, sync_playwright() as pw:
            server.metadata = SimpleNamespace(read=lambda: {'online': False, 'ttl': 0, 'boxes': []})
            server.camera_ip = '192.168.1.2'
            threading.Thread(target=server.serve_forever, daemon=True).start()
            try:
                with pw.chromium.launch(channel='chrome', headless=True) as browser:
                    page = browser.new_page(viewport={'width': 390, 'height': 844})
                    page.set_default_timeout(5000)
                    serve_ready_camera(page)
                    page.route('**/api/detections', lambda route: route.fulfill(
                        json={'online': False, 'ttl': 0, 'boxes': []}))
                    reported = {'watermark': False, 'night': '0', 'indicator': False,
                                'volume': 31, 'fenceSensitivity': 2, 'trackingTarget': 2,
                                'covered': True, 'missing': False, 'faceMode': 0, 'sleepDetection': False,
                                'fenceEnabled': True,
                                'sootheWindow': {'start': '19:00', 'end': '07:00'}}
                    writes, reject, lost_reply, reads = [], False, None, 0
                    tracking_confirmation = False

                    def settings(route):
                        nonlocal reads
                        change = route.request.post_data_json
                        if change:
                            writes.append(change)
                            if reject:
                                route.fulfill(status=409)
                                return
                            if lost_reply == 'timeout':
                                route.fulfill(status=504)
                                return
                            if lost_reply == 'mismatched':
                                reported[change['field']] = {**change['expected'], 'start': change['value']['start']}
                            else:
                                reported[change['field']] = change['value']
                                for name in change.get('disable', []):
                                    reported[name] = False
                            if lost_reply == 'disconnect':
                                route.abort('connectionreset')
                                return
                            if lost_reply == 'expired':
                                route.fulfill(status=403)
                                return
                            if lost_reply == 'redirected':
                                route.fulfill(status=307, headers={'Location': '/reauth-fixture'})
                                return
                        else:
                            reads += 1
                            if lost_reply == 'timeout':
                                route.fulfill(status=503)
                                return
                        route.fulfill(json={
                            'at': '2026-12-27T00:00:00Z',
                            'trackingConfirmation': tracking_confirmation,
                            'values': {**reported, 'privacy': False, 'cardStatus': 1, 'freeKB': 2000000,
                                       'trackingActive': reported['trackingTarget'] != 0,
                                       'cameraPan': 12.5, 'cameraTilt': -8.75,
                                       'fencePolygon': [1200, 1000, 7700, 3000, 10000, 9200, 800, 8000]},
                            'fields': {
                                'watermark': {'label': 'Timestamp watermark', 'type': 'boolean', 'editable': True},
                                'night': {'label': 'Infrared night vision', 'type': 'choice', 'editable': True,
                                          'choices': {'0': 'Automatic', '1': 'Off', '2': 'On'}},
                                'indicator': {'label': 'Status light', 'type': 'boolean', 'editable': True},
                                'volume': {'label': 'Camera speaker volume', 'type': 'number', 'min': 0,
                                           'max': 100, 'editable': True},
                                'privacy': {'label': 'Privacy mode', 'type': 'boolean', 'editable': False},
                                'cardStatus': {'label': 'SD card status', 'type': 'choice',
                                               'choices': {'1': 'Ready'}, 'editable': False},
                                'freeKB': {'label': 'SD card free', 'type': 'capacity', 'editable': False},
                                'fenceEnabled': {'label': 'Virtual fence detection', 'type': 'boolean', 'editable': False},
                                'fencePolygon': {'label': 'Saved virtual fence', 'type': 'fence', 'editable': False},
                                'fenceSensitivity': {'label': 'Virtual fence sensitivity', 'type': 'choice',
                                                     'choices': {'1':'Level 1', '2':'Level 2', '3':'Level 3'},
                                                     'editable': True, 'numeric': True},
                                'trackingTarget': {'label': 'Camera tracking target', 'type': 'choice',
                                                   'choices': {'0': 'Off', '1': 'Baby only', '2': 'Everyone, baby first'},
                                                   'editable': True, 'numeric': True},
                                'covered': {'label': 'Face covered', 'type': 'boolean', 'editable': True},
                                'missing': {'label': 'Face missing', 'type': 'boolean', 'editable': False},
                                'faceMode': {'label': 'Face detection mode', 'type': 'choice',
                                             'choices': {'0': 'After sleep', '1': 'All day'},
                                             'editable': True, 'numeric': True},
                                'sleepDetection': {'label': 'Sleep detection', 'type': 'boolean',
                                                   'editable': reported['trackingTarget'] == 0},
                                'sootheWindow': {'label': 'Soothing hours', 'type': 'window', 'editable': True},
                            },
                        })

                    redirected = []

                    def sign_in(route):
                        redirected.append(route.request.method)
                        route.fulfill(status=200)

                    page.route('**/reauth-fixture', sign_in)
                    page.route('**/api/settings', settings)
                    page.route('**/api/quality', lambda route: route.fulfill(json={'requestedClarity': 8}))
                    page.goto(f'http://127.0.0.1:{server.server_port}/camera.html')
                    page.locator('[data-panel="camera"]').click()
                    page.wait_for_function("document.querySelector('[data-action=\"8\"]').getAttribute('aria-pressed')==='true'")
                    self.assertEqual(page.locator('[data-action="4"]').get_attribute('aria-pressed'), 'false')
                    self.assertIn('See the player', page.locator('#requested-quality').inner_text())
                    page.get_by_text('Camera settings', exact=True).click()
                    watermark = page.get_by_role('checkbox', name='Timestamp watermark')
                    save_watermark = page.locator('#setting-watermark + dd').get_by_role('button', name='Save')
                    watermark.check()
                    self.assertEqual(page.get_by_role('checkbox', name='Privacy mode').count(), 0)
                    self.assertEqual(page.locator('#setting-cardStatus + dd').inner_text(), 'Ready')
                    self.assertRegex(page.locator('#setting-freeKB + dd').inner_text(), r'^2\s*GB$')
                    self.assertEqual(page.get_by_role('combobox', name='SD card status').count(), 0)
                    save_watermark.click()
                    page.locator('#reported-at').get_by_text('Saved and confirmed by the camera.').wait_for()
                    self.assertTrue(watermark.is_checked())
                    self.assertEqual(writes, [{'field': 'watermark', 'expected': False, 'value': True}])
                    reject = True
                    before = (len(writes), reads)
                    watermark.uncheck()
                    save_watermark.click()
                    page.locator('#reported-at').get_by_text('Save rejected. Current camera settings are shown.').wait_for(timeout=3000)
                    self.assertTrue(watermark.is_checked())
                    self.assertEqual((len(writes), reads), (before[0] + 1, before[1] + 1))
                    reject = False

                    lost_reply = 'disconnect'
                    before = (len(writes), reads)
                    watermark.uncheck()
                    save_watermark.click()
                    page.locator('#reported-at').get_by_text('Current camera settings are shown.', exact=False).wait_for()
                    self.assertFalse(watermark.is_checked())
                    self.assertEqual((len(writes), reads), (before[0] + 1, before[1] + 1))

                    lost_reply = 'timeout'
                    before = (len(writes), reads)
                    watermark.check()
                    save_watermark.click()
                    page.locator('#reported-at').get_by_text('Read again to check its current value.', exact=False).wait_for()
                    self.assertEqual((len(writes), reads), (before[0] + 1, before[1] + 1))
                    self.assertEqual(watermark.count(), 0)
                    lost_reply = None
                    page.get_by_role('button', name='Read camera', exact=True).click()
                    watermark.wait_for()
                    self.assertFalse(watermark.is_checked())

                    for response, value in [('expired', True), ('redirected', False)]:
                        lost_reply = response
                        before = (len(writes), reads)
                        watermark.set_checked(value)
                        save_watermark.click()
                        page.locator('#reported-at').get_by_text(
                            'Save unconfirmed. Sign in again and read the current setting before retrying.').wait_for()
                        self.assertEqual((len(writes), reads), (before[0] + 1, before[1]))
                        self.assertEqual(redirected, [])
                        lost_reply = None
                        page.get_by_role('button', name='Read camera', exact=True).click()
                        watermark.wait_for()
                        self.assertEqual(watermark.is_checked(), value)
                        self.assertEqual((len(writes), reads), (before[0] + 1, before[1] + 1))

                    speaker = page.get_by_role('spinbutton', name='Camera speaker volume')
                    listener_before = page.locator('#camera-video').evaluate('video => [video.muted, video.volume]')
                    speaker.fill('0')
                    page.locator('#setting-volume + dd').get_by_role('button', name='Save').click()
                    page.locator('#reported-at').get_by_text('Saved and confirmed by the camera.').wait_for()
                    self.assertEqual(speaker.input_value(), '0')
                    self.assertEqual(writes[-1], {'field': 'volume', 'expected': 31, 'value': 0})
                    self.assertEqual(page.locator('#camera-video').evaluate('video => [video.muted, video.volume]'),
                                     listener_before)

                    night = page.get_by_role('combobox', name='Infrared night vision')
                    self.assertEqual(night.locator('option').all_text_contents(), ['Automatic', 'Off', 'On'])
                    save_night = page.locator('#setting-night + dd').get_by_role('button', name='Save')
                    for previous, mode in [('0', '2'), ('2', '1'), ('1', '0')]:
                        night.select_option(mode)
                        save_night.click()
                        page.locator('#reported-at').get_by_text('Saved and confirmed by the camera.').wait_for()
                        self.assertEqual(night.input_value(), mode)
                        self.assertEqual(writes[-1], {'field': 'night', 'expected': previous, 'value': mode})
                        self.assertFalse(page.get_by_role('checkbox', name='Status light').is_checked())

                    page.locator('[data-panel="ai"]').click()
                    page.get_by_text('Camera AI settings', exact=True).click()
                    self.assertEqual(page.get_by_role('checkbox', name='Face missing').count(), 0)
                    self.assertIn('After-sleep alerts require sleep detection.',
                                  page.locator('#setting-missing + dd').inner_text())
                    before = len(writes)
                    coverage = page.get_by_role('checkbox', name='Face covered')
                    coverage.uncheck()
                    page.locator('#setting-covered + dd').get_by_role('button', name='Save').click()
                    page.locator('#ai-reported-at').get_by_text('Saved and confirmed by the camera.').wait_for()
                    self.assertFalse(coverage.is_checked())
                    mode = page.get_by_role('combobox', name='Face detection mode')
                    mode.select_option('1')
                    page.locator('#setting-faceMode + dd').get_by_role('button', name='Save').click()
                    page.locator('#ai-reported-at').get_by_text('Saved and confirmed by the camera.').wait_for()
                    self.assertEqual(mode.input_value(), '1')
                    self.assertEqual(writes[before:], [
                        {'field': 'covered', 'expected': True, 'value': False},
                        {'field': 'faceMode', 'expected': 0, 'value': 1},
                    ])
                    target = page.get_by_role('combobox', name='Camera tracking target')
                    self.assertEqual(target.input_value(), '2')
                    self.assertTrue(target.locator('option[value="1"]').is_disabled())
                    self.assertTrue(target.locator('option[value="2"]').is_disabled())
                    sleep_detection = page.get_by_role('checkbox', name='Sleep detection')
                    self.assertEqual(sleep_detection.count(), 0)
                    self.assertIn('Turning on sleep detection requires camera tracking to be off.',
                                  page.locator('#setting-sleepDetection + dd').inner_text())
                    target.select_option('0')
                    before = len(writes)
                    page.locator('#setting-trackingTarget + dd').get_by_role('button', name='Save', exact=True).click()
                    page.locator('#ai-reported-at').get_by_text('Saved and confirmed by the camera.').wait_for()
                    self.assertEqual(target.input_value(), '0')
                    self.assertEqual(writes[before:], [{'field': 'trackingTarget', 'expected': 2, 'value': 0}])
                    sleep_detection.check()
                    page.locator('#setting-sleepDetection + dd').get_by_role('button', name='Save').click()
                    page.locator('#ai-reported-at').get_by_text('Saved and confirmed by the camera.').wait_for()
                    self.assertTrue(sleep_detection.is_checked())
                    self.assertEqual(writes[-1], {'field': 'sleepDetection', 'expected': False, 'value': True})
                    sensitivity = page.get_by_role('combobox', name='Virtual fence sensitivity')
                    sensitivity.select_option('3')
                    self.assertEqual(page.locator('#setting-fenceEnabled + dd').inner_text(), 'On')
                    self.assertEqual(page.get_by_role('checkbox', name='Virtual fence detection').count(), 0)
                    page.locator('#setting-fenceSensitivity + dd').get_by_role('button', name='Save', exact=True).click()
                    page.locator('#ai-reported-at').get_by_text('Saved and confirmed by the camera.').wait_for()
                    self.assertEqual(sensitivity.input_value(), '3')
                    self.assertEqual(writes[-1], {'field': 'fenceSensitivity', 'expected': 2, 'value': 3})
                    reject = True
                    before = (len(writes), reads)
                    reported['fenceSensitivity'] = 1
                    sensitivity.select_option('2')
                    page.locator('#setting-fenceSensitivity + dd').get_by_role('button', name='Save', exact=True).click()
                    page.locator('#ai-reported-at').get_by_text('Save rejected. Current camera settings are shown.').wait_for(timeout=3000)
                    self.assertEqual(sensitivity.input_value(), '1')
                    self.assertEqual(writes[-1], {'field': 'fenceSensitivity', 'expected': 3, 'value': 2})
                    self.assertEqual((len(writes), reads), (before[0] + 1, before[1] + 1))
                    reject = False
                    schedule = page.get_by_role('form', name='Soothing hours')
                    schedule.get_by_label('Start', exact=True).fill('20:00')
                    schedule.get_by_label('End', exact=True).fill('08:00')
                    schedule.get_by_role('button', name='Save', exact=True).click()
                    page.locator('#ai-reported-at').get_by_text('Saved and confirmed by the camera.').wait_for()
                    self.assertEqual(writes[-1], {'field': 'sootheWindow', 'expected': {'start':'19:00', 'end':'07:00'},
                                                  'value': {'start':'20:00', 'end':'08:00'}})
                    lost_reply = 'mismatched'
                    before = (len(writes), reads)
                    schedule.get_by_label('Start', exact=True).fill('21:00')
                    schedule.get_by_label('End', exact=True).fill('09:00')
                    schedule.get_by_role('button', name='Save', exact=True).click()
                    page.locator('#ai-reported-at').get_by_text('Save unconfirmed. Current camera settings are shown.').wait_for()
                    self.assertEqual(schedule.get_by_label('Start', exact=True).input_value(), '21:00')
                    self.assertEqual(schedule.get_by_label('End', exact=True).input_value(), '08:00')
                    self.assertEqual((len(writes), reads), (before[0] + 1, before[1] + 1))
                    page.get_by_role('checkbox', name='Show saved boundary').check()
                    boundary = page.locator('.fence-outline polygon')
                    boundary.wait_for()
                    self.assertEqual(boundary.get_attribute('points'), '1200,1000 7700,3000 10000,9200 800,8000')
                    lost_reply = None
                    tracking_confirmation = True
                    page.locator('#reload-ai-settings').click()
                    target.wait_for()
                    self.assertTrue(target.locator('option[value="1"]').is_enabled())
                    target.select_option('1')
                    save_target = page.locator('#setting-trackingTarget + dd').get_by_role('button', name='Save')
                    before = len(writes)
                    dialogs = []

                    def cancel_tracking(dialog):
                        dialogs.append(dialog.message)
                        dialog.dismiss()

                    page.once('dialog', cancel_tracking)
                    save_target.click()
                    self.assertEqual(len(writes), before)
                    self.assertIn('Virtual fence detection', dialogs[0])
                    self.assertIn('Sleep detection', dialogs[0])
                    page.once('dialog', lambda dialog: dialog.accept())
                    save_target.click()
                    page.locator('#ai-reported-at').get_by_text('Saved and confirmed by the camera.').wait_for()
                    self.assertEqual(writes[before:], [{
                        'field': 'trackingTarget', 'expected': 0, 'value': 1,
                        'disable': ['fenceEnabled', 'sleepDetection'],
                    }])
                    self.assertEqual(target.input_value(), '1')
                    for width, height in ((390, 844), (844, 390)):
                        page.set_viewport_size({'width': width, 'height': height})
                        page.wait_for_function("""() => {
                          const video = document.querySelector('#camera-video');
                          const box = video.getBoundingClientRect();
                          const fence = document.querySelector('.fence-outline').getBoundingClientRect();
                          const scale = Math.min(box.width / video.videoWidth, box.height / video.videoHeight);
                          return Math.abs(fence.width - scale * video.videoWidth) < 2
                            && Math.abs(fence.height - scale * video.videoHeight) < 2;
                        }""")
                    page.evaluate("document.querySelector('#camera-video').pause()")
                    boundary.wait_for(state='hidden')
            finally:
                server.shutdown()

    def test_finalized_clip_has_duration_and_can_seek(self):
        with ThreadingHTTPServer(('127.0.0.1', 0), Portal) as server, sync_playwright() as pw:
            server.metadata = SimpleNamespace(read=lambda: {'online': False, 'ttl': 0, 'boxes': []})
            threading.Thread(target=server.serve_forever, daemon=True).start()
            try:
                with pw.chromium.launch(channel='chrome', headless=True) as browser:
                    page = browser.new_page()
                    page.set_default_timeout(6000)
                    page.add_init_script("""(() => {
                        window.shareCalls = [];
                        window.allowSharing = true;
                        Object.defineProperty(navigator, 'canShare', {value: ({files}) => allowSharing && files.length === 1});
                        Object.defineProperty(navigator, 'share', {value: async ({files}) => {
                            const file = files[0];
                            window.sharedFile = file;
                            shareCalls.push({name:file.name, type:file.type, size:file.size});
                            if (window.shareError) throw new DOMException('Sharing not completed', window.shareError);
                        }});
                        window.captureCorners = image => {
                            const canvas = document.createElement('canvas');
                            canvas.width = image.videoWidth || image.width;
                            canvas.height = image.videoHeight || image.height;
                            const ctx = canvas.getContext('2d');
                            ctx.drawImage(image, 0, 0);
                            const isBlue = ([r, g, b]) => b > 180 && r < 60 && g < 60;
                            const isRed = ([r, g, b]) => r > 180 && b < 60 && g < 60;
                            return [canvas.width, canvas.height,
                                isBlue(ctx.getImageData(32, 32, 1, 1).data),
                                isRed(ctx.getImageData(canvas.width - 32, canvas.height - 32, 1, 1).data)];
                        };
                    })();""")
                    # Asymmetric, already-rotated source frames retain their orientation in both exports.
                    reader = READER.replace('() => ctx.fillRect(0, 0, 640, 360)', """() => {
                        if (window.freezeRecordingFrames) return;
                        ctx.fillStyle = 'black';
                        ctx.fillRect(0, 0, 640, 360);
                        ctx.fillStyle = 'blue';
                        ctx.fillRect(0, 0, 160, 90);
                        ctx.fillStyle = 'red';
                        ctx.fillRect(480, 270, 160, 90);
                    }""")
                    serve_ready_camera(page, reader=reader)
                    page.set_viewport_size({'width': 390, 'height': 844})
                    page.goto(f'http://127.0.0.1:{server.server_port}/camera.html')
                    page.wait_for_function("document.querySelector('#camera-video').currentTime > 0.5")
                    page.get_by_role('button', name='Close-up', exact=True).click()
                    self.assertEqual(page.get_by_role('button', name='Close-up', exact=True).get_attribute('aria-pressed'), 'true')
                    with page.expect_download() as still:
                        page.get_by_role('button', name='Snapshot', exact=True).click()
                    self.assertEqual(page.evaluate('shareCalls.length'), 0)
                    page.get_by_role('button', name='Share snapshot').click()
                    snapshot = page.evaluate('shareCalls[0]')
                    self.assertEqual(snapshot['name'], still.value.suggested_filename)
                    self.assertEqual(snapshot['type'], 'image/png')
                    self.assertGreater(snapshot['size'], 0)
                    self.assertEqual(page.evaluate('async () => captureCorners(await createImageBitmap(sharedFile))'),
                                     [640, 360, True, True])
                    page.set_viewport_size({'width': 844, 'height': 390})
                    page.get_by_role('button', name='Record', exact=True).click()
                    page.get_by_role('button', name='Stop recording').wait_for()
                    page.wait_for_timeout(1400)
                    page.get_by_role('button', name='Stop recording').click()
                    page.wait_for_function("""()=>{
                      const clip=document.querySelector('#clip');
                      return clip.readyState >= 2 && Number.isFinite(clip.duration) && clip.duration > 0.8;
                    }""")
                    page.evaluate("document.querySelector('#clip').currentTime = 0.65")
                    page.wait_for_function("""()=>{
                      const clip=document.querySelector('#clip');
                      return !clip.seeking && Math.abs(clip.currentTime - 0.65) < 0.15;
                    }""")
                    self.assertEqual(page.evaluate("captureCorners(document.querySelector('#clip'))"),
                                     [640, 360, True, True])
                    save = page.get_by_role('link', name='Save clip')
                    preview_url = save.get_attribute('href')
                    self.assertEqual(page.evaluate('shareCalls.length'), 1)
                    page.evaluate("window.shareError = 'AbortError'")
                    page.get_by_role('button', name='Share clip').click()
                    shared = page.evaluate('shareCalls[1]')
                    self.assertEqual(shared['name'], save.get_attribute('download'))
                    self.assertGreater(shared['size'], 0)
                    self.assertEqual(save.get_attribute('href'), preview_url)
                    page.evaluate("window.shareError = 'NotAllowedError'")
                    page.get_by_role('button', name='Share clip').click()
                    page.get_by_text('Unable to share this clip. Use Save clip to download a copy.').wait_for()
                    page.evaluate("document.querySelector('#save-clip').addEventListener('click', "
                                  "event => event.preventDefault(), {once:true})")
                    save.click()
                    page.get_by_role('button', name='Record', exact=True).click()
                    self.assertEqual(page.locator('#save-clip').get_attribute('href'), preview_url)
                    self.assertIn('before recording again', page.locator('#record-state').inner_text())
                    with page.expect_download() as download:
                        save.click()
                    self.assertIsNone(download.value.failure())
                    self.assertEqual(save.get_attribute('href'), preview_url)
                    page.locator('#discard-clip').click()
                    self.assertFalse(page.locator('#save-clip').get_attribute('href'))
                    self.assertTrue(page.locator('#share-clip').is_hidden())

                    page.evaluate('window.allowSharing = false')
                    page.get_by_role('button', name='Record', exact=True).click()
                    page.get_by_role('button', name='Stop recording').wait_for()
                    page.wait_for_timeout(900)
                    page.evaluate("""() => {
                      const video = document.querySelector('#camera-video');
                      video.dispatchEvent(new Event('waiting'));
                    }""")
                    page.wait_for_timeout(3500)
                    self.assertTrue(page.get_by_role('button', name='Stop recording').is_visible())
                    page.evaluate('window.freezeRecordingFrames = true')
                    page.wait_for_timeout(250)
                    page.evaluate("document.querySelector('#camera-video').dispatchEvent(new Event('waiting'))")
                    page.get_by_text('Video stalled. Save this clip before leaving.', exact=False).wait_for(timeout=4750)
                    page.wait_for_function("""()=>{
                      const clip=document.querySelector('#clip');
                      return clip.readyState >= 2 && Number.isFinite(clip.duration) && clip.duration > 0.3;
                    }""")
                    self.assertNotEqual(save.get_attribute('href'), preview_url)
                    self.assertTrue(page.locator('#share-clip').is_hidden())

                    page.locator('#discard-clip').click()
                    page.evaluate('window.freezeRecordingFrames = false')
                    page.evaluate("""() => new Promise(resolve => {
                      document.querySelector('#camera-video').addEventListener('monai-frame', resolve, {once:true});
                    })""")
                    page.get_by_role('button', name='Record', exact=True).click()
                    page.get_by_role('button', name='Stop recording').wait_for()
                    page.wait_for_timeout(600)
                    page.evaluate("document.querySelector('#camera-video').dispatchEvent(new Event('monai-reset'))")
                    save.wait_for()
                    self.assertNotIn('Video stalled.', page.locator('#record-state').inner_text())
            finally:
                server.shutdown()

    def test_muted_live_recording_keeps_audio_and_survives_track_changes(self):
        try:
            ffmpeg = find_media_tool('ffmpeg')
        except FileNotFoundError:
            self.skipTest('Requires ffmpeg to verify downloaded audio')
        with ThreadingHTTPServer(('127.0.0.1', 0), Portal) as server, sync_playwright() as pw:
            server.metadata = SimpleNamespace(read=lambda: {'online': False, 'ttl': 0, 'boxes': []})
            threading.Thread(target=server.serve_forever, daemon=True).start()
            try:
                with pw.chromium.launch(channel='chrome', headless=True) as browser:
                    page = browser.new_page()
                    page.set_default_timeout(6000)
                    page.add_init_script("""(() => {
                        document.addEventListener('click', event => {
                            if (event.target.id !== 'record-btn' || window.testAudio) return;
                            const audio = new AudioContext();
                            const destination = audio.createMediaStreamDestination();
                            const extra = audio.createMediaStreamDestination();
                            const oscillator = audio.createOscillator();
                            oscillator.connect(destination);
                            oscillator.start();
                            const player = document.querySelector('#camera-video');
                            const stream = player.srcObject;
                            stream.addTrack(destination.stream.getAudioTracks()[0]);
                            window.testAudio = {audio, destination, extra, oscillator, stream};
                        }, {capture:true});
                    })();""")
                    serve_ready_camera(page)
                    page.goto(f'http://127.0.0.1:{server.server_port}/camera.html')
                    page.wait_for_function("document.querySelector('#camera-video').currentTime > 0.5")
                    self.assertTrue(page.locator('#camera-video').evaluate('(video) => video.muted'))
                    page.get_by_role('button', name='Record', exact=True).click()
                    stop = page.get_by_role('button', name='Stop recording')
                    stop.wait_for()
                    page.wait_for_timeout(600)
                    page.evaluate('testAudio.stream.addTrack(testAudio.extra.stream.getAudioTracks()[0])')
                    page.wait_for_timeout(850)
                    page.evaluate("""() => {
                      const track = testAudio.stream.getVideoTracks()[0];
                      track.stop();
                      track.dispatchEvent(new Event('ended'));
                    }""")
                    page.get_by_text('Video ended. Save this clip', exact=False).wait_for(timeout=3500)
                    save = page.get_by_role('link', name='Save clip')
                    with page.expect_download() as pending:
                        save.click()
                    path = pending.value.path()
                    decoded = subprocess.run([
                        ffmpeg, '-hide_banner', '-nostdin', '-i', str(path), '-vn',
                        '-af', 'volumedetect', '-f', 'null', '-'
                    ], capture_output=True, text=True, check=True, timeout=15)
                    line = next(line for line in decoded.stderr.splitlines() if 'mean_volume:' in line)
                    self.assertGreater(float(line.split('mean_volume:', 1)[1].split()[0]), -20)
                    page.wait_for_function("Number.isFinite(document.querySelector('#clip').duration)")
                    duration = page.locator('#clip').evaluate('(video) => video.duration')
                    self.assertGreater(duration, 1)
                    page.locator('#clip').evaluate('(video) => { video.currentTime = 0.5; }')
                    page.wait_for_function("""() => {
                      const clip = document.querySelector('#clip');
                      return !clip.seeking && Math.abs(clip.currentTime - 0.5) < 0.1;
                    }""")
                    self.assertEqual(page.evaluate('testAudio.stream.getAudioTracks().map(track => track.readyState)'),
                                     ['live', 'live'])
            finally:
                server.shutdown()

    def test_clip_export_can_cancel_and_retry_without_browser_recording(self):
        try:
            ffmpeg = find_media_tool('ffmpeg')
        except FileNotFoundError:
            self.skipTest('Requires FFmpeg')
        clip = subprocess.check_output([
            ffmpeg, '-v', 'error', '-f', 'lavfi', '-i', 'color=s=160x90:r=15',
            '-t', '1', '-an', '-c:v', 'libx264', '-pix_fmt', 'yuv420p',
            '-movflags', 'empty_moov+frag_keyframe', '-f', 'mp4', 'pipe:1',
        ], timeout=10)
        with ThreadingHTTPServer(('127.0.0.1', 0), Portal) as server, sync_playwright() as pw:
            server.metadata = SimpleNamespace(read=lambda: {'online': False, 'ttl': 0, 'boxes': []})
            threading.Thread(target=server.serve_forever, daemon=True).start()
            try:
                with pw.chromium.launch(channel='chrome', args=['--mute-audio']) as browser:
                    page = browser.new_page()
                    serve_ready_camera(page)
                    page.add_init_script("""(() => {
                      Object.defineProperty(window, 'MediaRecorder', {value:undefined});
                      const fetchResponse = window.fetch;
                      window.clipRequests = 0;
                      window.fetch = (url, options) => {
                        if (String(url).startsWith('/clip/') && ++window.clipRequests === 1) {
                          return new Promise((resolve, reject) => {
                            options.signal.addEventListener('abort', () => reject(options.signal.reason), {once:true});
                          });
                        }
                        return fetchResponse(url, options);
                      };
                    })();""")

                    def export(route):
                        self.assertEqual(route.request.headers.get('x-monai-clip'), 'export')
                        route.fulfill(content_type='video/mp4', body=clip)

                    page.route('**/clip/*.mp4', export)
                    page.goto(f'http://127.0.0.1:{server.server_port}/camera.html')
                    page.wait_for_function("document.querySelector('#camera-video').currentTime > 0.5")
                    capture = page.get_by_role('button', name='Capture 10s')
                    capture.click()
                    page.get_by_role('button', name='Cancel capture').click()
                    page.get_by_text('Clip capture canceled.').wait_for()
                    self.assertTrue(page.locator('#quality').is_enabled())
                    self.assertFalse(page.locator('#save-clip').get_attribute('href'))
                    capture.click()
                    save = page.get_by_role('link', name='Save clip')
                    with page.expect_download() as pending:
                        save.click()
                    self.assertEqual(Path(pending.value.path()).read_bytes(), clip)
                    self.assertEqual(page.evaluate('clipRequests'), 2)
                    page.locator('#discard-clip').click()
                    self.assertFalse(page.locator('#save-clip').get_attribute('href'))
            finally:
                server.shutdown()

    def test_in_page_fullscreen_keeps_both_overlays_inside_contained_video(self):
        with ThreadingHTTPServer(('127.0.0.1', 0), Portal) as server, sync_playwright() as pw:
            server.metadata = SimpleNamespace(read=lambda: {'online': False, 'ttl': 0, 'boxes': []})
            threading.Thread(target=server.serve_forever, daemon=True).start()
            try:
                with pw.chromium.launch(channel='chrome', headless=True) as browser:
                    page = browser.new_page(viewport={'width': 390, 'height': 840})
                    page.set_default_timeout(5000)
                    page.add_init_script("Object.defineProperty(document, 'fullscreenEnabled', {value:false})")
                    serve_ready_camera(page)
                    page.route('**/api/detections', lambda route: route.fulfill(json={
                        'online': True, 'ttl': 400, 'boxes': [[1000, 2000, 3000, 5000]],
                        'people': [[6000, 2000, 8000, 8000, [[6000, 2000], [8000, 6000], [6500, 8000]]]],
                    }))
                    page.goto(f'http://127.0.0.1:{server.server_port}/camera.html')
                    page.locator('.baby-outline').wait_for()
                    polygon = page.locator('.person-outline polygon')
                    polygon.wait_for()
                    self.assertEqual(polygon.get_attribute('points'), '6000,2000 8000,6000 6500,8000')
                    page.get_by_role('button', name='Fullscreen', exact=True).click()
                    self.assertEqual(page.locator('#full-btn').get_attribute('aria-pressed'), 'true')
                    self.assertTrue(page.evaluate("document.querySelector('aside').inert"))
                    for width, height in ((390, 840), (844, 390)):
                        page.set_viewport_size({'width': width, 'height': height})
                        page.wait_for_function("""() => {
                          const player = document.querySelector('.player-container');
                          const outer = player.getBoundingClientRect();
                          if (Math.abs(outer.width - innerWidth) > 1 || Math.abs(outer.height - innerHeight) > 1) return false;
                          const video = document.querySelector('video');
                          const rect = video.getBoundingClientRect();
                          const scale = Math.min(rect.width / video.videoWidth, rect.height / video.videoHeight);
                          const fitW = video.videoWidth * scale, fitH = video.videoHeight * scale;
                          const left = rect.x + (rect.width - fitW) / 2;
                          const top = rect.y + (rect.height - fitH) / 2;
                          const baby = document.querySelector('.baby-outline')?.getBoundingClientRect();
                          const person = document.querySelector('.person-outline')?.getBoundingClientRect();
                          return baby && person && Math.abs(baby.left - (left + 0.1 * fitW)) < 2
                            && Math.abs(person.left - (left + 0.6 * fitW)) < 2
                            && Math.abs(baby.top - (top + 0.2 * fitH)) < 2
                            && Math.abs(person.top - (top + 0.2 * fitH)) < 2;
                        }""")
                    page.keyboard.press('Escape')
                    self.assertEqual(page.locator('#full-btn').get_attribute('aria-pressed'), 'false')
                    self.assertFalse(page.evaluate("document.querySelector('aside').inert"))
                    self.assertEqual(page.locator('.player-container[data-expanded]').count(), 0)
            finally:
                server.shutdown()

    def test_timed_resize_prefers_recent_compositor_position(self):
        with ThreadingHTTPServer(('127.0.0.1', 0), Portal) as server, sync_playwright() as pw:
            threading.Thread(target=server.serve_forever, daemon=True).start()
            try:
                with pw.chromium.launch(channel='chrome', headless=True) as browser:
                    page = browser.new_page()
                    page.route('**/camera.html', lambda route: route.fulfill(content_type='text/html', body="""
                      <div style="position:relative;width:640px;height:360px">
                        <video id="camera-video" data-view="fixture" width="640" height="360"></video>
                      </div>
                      <input type="checkbox" id="show-baby" checked>
                      <input type="checkbox" id="show-person" checked>
                      <span id="box-state"></span>
                      <script>
                        const video = document.querySelector('video');
                        let compositorCallback, playhead = 1, frames = 1;
                        Object.defineProperties(video, {
                          readyState: {value:2}, paused: {value:false},
                          videoWidth: {value:640}, videoHeight: {value:360},
                          currentTime: {get:() => playhead}
                        });
                        video.getVideoPlaybackQuality = () => ({totalVideoFrames:frames, droppedVideoFrames:0});
                        video.requestVideoFrameCallback = callback => { compositorCallback = callback; };
                        window.present = mediaTime => compositorCallback(performance.now(), {mediaTime});
                        window.shiftPlayheadAndResize = () => {
                          playhead = 1.2;
                          frames++;
                          video.dispatchEvent(new Event('resize'));
                        };
                      </script>
                      <script src="/detections.js"></script>
                    """))
                    page.route('**/api/frames/**', lambda route: route.fulfill(json={
                        'frames': [[1000, [[1000, 2000, 3000, 5000]], [[5000, 2000, 6000, 5000]]],
                                   [1200, [[3000, 2000, 5000, 5000]], [[7000, 2000, 8000, 5000]]]],
                    }))
                    page.goto(f'http://127.0.0.1:{server.server_port}/camera.html')
                    page.evaluate('present(1)')
                    baby = page.locator('.baby-outline')
                    baby.wait_for()
                    positions = page.evaluate("""() => {
                      const selectors = ['.baby-outline', '.person-outline'];
                      const previous = selectors.map(selector => document.querySelector(selector));
                      present(1);
                      shiftPlayheadAndResize();
                      return selectors.map((selector, index) => {
                        const outline = document.querySelector(selector);
                        return [outline?.style.left, outline === previous[index]];
                      });
                    }""")
                    self.assertEqual(positions, [['10%', True], ['50%', True]])
                    # If callbacks stop and the decoded-frame count advances, the fallback can take over.
                    page.wait_for_function("document.querySelector('.baby-outline')?.style.left === '30%'")
            finally:
                server.shutdown()

    def test_resize_with_suspended_frame_callback(self):
        """Resize while video advances but the compositor callback stops arriving."""
        with ThreadingHTTPServer(('127.0.0.1', 0), Portal) as server, sync_playwright() as pw:
            server.metadata = SimpleNamespace(read=lambda: {'online': False, 'ttl': 0, 'boxes': []})
            threading.Thread(target=server.serve_forever, daemon=True).start()
            try:
                brave = Path(os.environ.get('LOCALAPPDATA', '')) / 'BraveSoftware/Brave-Browser/Application/brave.exe'
                options = {'executable_path': str(brave)} if brave.is_file() else {'channel': 'chrome'}
                browser = pw.chromium.launch(headless=True, **options)
                page = browser.new_page(viewport={'width': 1400, 'height': 900})
                page.set_default_timeout(6000)
                page.add_init_script("""
                const callback = HTMLVideoElement.prototype.requestVideoFrameCallback;
                HTMLVideoElement.prototype.requestVideoFrameCallback = function(cb) {
                  return callback.call(this, (now, frame) => {
                    if (!window.suspendFrames) cb(now, frame);
                  });
                };
                """)
                serve_ready_camera(page)
                boxes = [[1000, 2000, 3000, 5000]]
                page.route('**/api/detections', lambda r: r.fulfill(
                    json={'online': True, 'ttl': 450, 'boxes': boxes}))
                page.goto(f'http://127.0.0.1:{server.server_port}/camera.html')
                page.locator('.baby-outline').first.wait_for()
                page.evaluate('window.suspendFrames = true')
                for width, height in [(341, 720), (920, 640), (1100, 790), (640, 360)]:
                    page.set_viewport_size({'width': width, 'height': height})
                    page.wait_for_timeout(650)
                    self.assertEqual(page.locator('.baby-outline').count(), 1)
                    self.assertTrue(page.evaluate("""()=>{
                      const b = document.querySelector('.baby-outline').getBoundingClientRect();
                      const v = document.querySelector('video').getBoundingClientRect();
                      return Math.abs(b.x - v.x - v.width*.1)<1 && Math.abs(b.y - v.y - v.height*.2)<1;
                    }"""))
                page.evaluate("document.querySelector('video').pause()")
                page.wait_for_timeout(600)
                self.assertEqual(page.locator('.baby-outline').count(), 0)
                page.evaluate("document.querySelector('video').play()")
                page.locator('.baby-outline').first.wait_for(timeout=2200)
                # Reset between polls, while an already-scheduled timer is outstanding.
                page.evaluate("""()=>{
                  const v=document.querySelector('video');
                  v.dispatchEvent(new Event('waiting'));
                }""")
                page.locator('.baby-outline').first.wait_for(timeout=2200)
                page.select_option('#quality', 'MonaiBabyCamera480')
                page.locator('.baby-outline').first.wait_for(timeout=2200)
                page.evaluate('reloadStream()')
                page.locator('.baby-outline').first.wait_for(timeout=2200)
                browser.close()
            finally:
                server.shutdown()

    def test_browser_crops(self):
        with ThreadingHTTPServer(('127.0.0.1', 0), Portal) as server, sync_playwright() as pw:
            server.metadata = SimpleNamespace(read=lambda: {'online': False, 'ttl': 0, 'boxes': []})
            threading.Thread(target=server.serve_forever, daemon=True).start()
            try:
                browser = pw.chromium.launch(channel='chrome', headless=True)
                page = browser.new_page()
                page.set_default_timeout(7000)
                errors = []
                page.on('pageerror', lambda error: errors.append(error.message))
                serve_ready_camera(page)
                boxes = [[1000, 2000, 3000, 5000]]
                people = [[2000, 2400, 4200, 5800]]
                page.route('**/api/detections', lambda route: route.fulfill(
                    json={'online': True, 'ttl': 450, 'boxes': boxes, 'people': people}))
                page.route('**/buffered.js', lambda route: route.fulfill(
                    content_type='text/javascript', body="""
                    window.MonaiBufferedPlayback = video => {
                      const reader = new MediaMTXWebRTCReader({onTrack: event => {
                        video.srcObject = event.streams[0];
                        video.play();
                      }});
                      return () => reader.close();
                    };
                """))
                page.add_init_script("""
                    const frameCallback = HTMLVideoElement.prototype.requestVideoFrameCallback;
                    HTMLVideoElement.prototype.requestVideoFrameCallback = function(callback) {
                      return frameCallback.call(this, (now, frame) => {
                        callback(now, {mediaTime: Math.round(frame.mediaTime * 50) / 50});
                      });
                    };
                """)

                def timed_frames(route):
                    position = int(route.request.url.rsplit('=', 1)[1])
                    moments = range(max(0, (position - 200) // 20 * 20), position + 2000, 20)
                    route.fulfill(json={'frames': [[tick, boxes, people] for tick in moments], 'latest': position + 2000})

                page.route('**/api/frames/**', timed_frames)
                page.goto(f'http://127.0.0.1:{server.server_port}/camera.html')
                page.locator('.baby-outline').first.wait_for()
                page.locator('#listen-level').fill('37')
                self.assertTrue(page.evaluate("document.querySelector('video').muted"))
                self.assertEqual(page.evaluate("document.querySelector('video').volume"), 0.37)
                page.locator('.person-outline').first.wait_for()
                page.locator('#show-person').uncheck()
                self.assertEqual(page.locator('.person-outline').count(), 0)
                self.assertEqual(page.locator('.baby-outline').count(), 1)
                page.locator('#show-person').check()
                page.locator('.person-outline').first.wait_for()
                player = page.locator('#camera-video')
                self.assertEqual(player.evaluate("""video => {
                  Object.defineProperty(video, 'seeking', {configurable:true, get:() => true});
                  video.dispatchEvent(new Event('seeking'));
                  return document.querySelectorAll('.baby-outline, .person-outline').length;
                }"""), 0)
                # Video frames continue arriving in the fixture while the seek is held.
                page.wait_for_timeout(550)
                self.assertEqual(page.locator('.baby-outline, .person-outline').count(), 0)
                player.evaluate("""video => {
                  delete video.seeking;
                  video.dispatchEvent(new Event('seeked'));
                }""")
                page.locator('.baby-outline').wait_for()
                page.locator('.person-outline').wait_for()
                for width, height in [(320, 640), (411, 900), (900, 411), (1440, 900)]:
                    page.set_viewport_size({'width': width, 'height': height})
                    self.assertTrue(page.evaluate('document.documentElement.scrollWidth === innerWidth'))
                page.locator('[data-panel="ai"]').click()
                self.assertEqual(page.locator('#transport').input_value(), 'rtc')
                page.locator('#follow').check()
                page.wait_for_function("Boolean(document.querySelector('video').dataset.view)", timeout=3000)
                self.assertEqual(page.locator('#transport').input_value(), 'http')
                self.assertIsNone(page.evaluate("localStorage.getItem('monai-delivery')"))
                zoom = "document.querySelector('#zoom-btn').innerText"
                page.wait_for_function(zoom + ".includes('2×')")
                offsets = page.evaluate("""async () => {
                  const player = document.querySelector('#camera-video');
                  const plane = player.parentElement;
                  const wrapper = plane.parentElement;
                  const paint = () => new Promise(resolve => {
                    requestAnimationFrame(() => requestAnimationFrame(resolve));
                  });
                  // Hold one presented detection while the viewport changes shape.
                  const target = new CustomEvent('monai-boxes', {detail:[[4000, 7500, 6000, 9500]]});
                  const hold = event => {
                    if (event !== target) event.stopImmediatePropagation();
                  };
                  const offset = () => new DOMMatrix(plane.style.transform).f;
                  player.addEventListener('monai-boxes', hold, true);
                  try {
                    wrapper.style.width = '360px';
                    wrapper.style.height = '720px';
                    await paint();
                    player.dispatchEvent(target);
                    const portrait = offset();
                    wrapper.style.width = '';
                    wrapper.style.height = '';
                    await paint();
                    return [portrait, offset(), -plane.clientHeight / 2];
                  } finally {
                    wrapper.style.width = '';
                    wrapper.style.height = '';
                    player.removeEventListener('monai-boxes', hold, true);
                  }
                }""")
                self.assertAlmostEqual(offsets[0], 0, delta=1)
                self.assertAlmostEqual(offsets[1], offsets[2], delta=1)
                changes = page.evaluate("""() => new Promise((resolve, reject) => {
                  const player = document.querySelector('#camera-video');
                  const status = document.querySelector('#follow-status');
                  let changes = 0, frames = 0;
                  const observer = new MutationObserver(records => { changes += records.length; });
                  const timeout = setTimeout(() => finish(new Error('No successive crop updates')), 2500);
                  function finish(error) {
                    clearTimeout(timeout);
                    player.removeEventListener('monai-boxes', onBoxes);
                    changes += observer.takeRecords().length;
                    observer.disconnect();
                    if (error) reject(error);
                    else resolve(changes);
                  }
                  function onBoxes(event) {
                    if (event.detail.length && ++frames >= 5) finish();
                  }
                  observer.observe(status, {childList:true});
                  player.addEventListener('monai-boxes', onBoxes);
                })""")
                self.assertEqual(changes, 0)
                page.locator('[data-panel="view"]').click()
                page.locator('#show-baby').uncheck()
                page.wait_for_timeout(600)
                self.assertEqual(page.locator('.baby-outline').count(), 0)
                self.assertEqual(page.locator('.person-outline').count(), 1)
                self.assertEqual(page.evaluate(zoom), 'Zoom 2×')
                boxes.append(boxes[0].copy())
                page.locator('#show-baby').check()
                page.wait_for_function("document.querySelectorAll('.baby-outline').length === 2")
                self.assertEqual(page.evaluate(zoom), 'Zoom 2×')
                boxes[-1] = [6000, 1000, 8000, 4000]
                page.wait_for_function(zoom + ".includes('1×')")
                boxes.clear()
                page.wait_for_function("!document.querySelector('.baby-outline')")
                boxes.append([2000, 2000, 3900, 4200])
                page.wait_for_function(zoom + ".includes('2×')")
                viewport = page.locator('.video-wrapper').bounding_box()
                x, y = viewport['x'] + viewport['width'] / 2, viewport['y'] + viewport['height'] / 3
                page.mouse.move(x, y)
                page.mouse.down()
                self.assertTrue(page.locator('#follow').is_checked())
                page.mouse.up()
                self.assertTrue(page.locator('#follow').is_checked())
                player.evaluate("video => video.play()")
                page.wait_for_function(zoom + ".includes('2×')")
                page.mouse.down()
                page.mouse.move(x + 32, y + 24, steps=4)
                page.mouse.up()
                self.assertFalse(page.locator('#follow').is_checked())
                page.locator('[data-panel="ai"]').click()
                page.locator('#follow').check()
                page.wait_for_function(zoom + ".includes('2×')")
                page.locator('[data-panel="view"]').click()
                page.locator('#transport').select_option('rtc')
                page.wait_for_function(zoom + ".includes('1×')")
                self.assertFalse(page.locator('#follow').is_checked())
                page.locator('#closeup').click()
                sync_boxes = page.get_by_role('button', name='Sync boxes with video')
                page.set_viewport_size({'width': 320, 'height': 640})
                self.assertTrue(page.evaluate('document.documentElement.scrollWidth === innerWidth'))
                sync_boxes.click()
                page.wait_for_function("Boolean(document.querySelector('video').dataset.view)")
                page.locator('.baby-outline').first.wait_for()
                page.locator('.person-outline').first.wait_for()
                self.assertFalse(sync_boxes.is_visible())
                self.assertFalse(page.locator('#follow').is_checked())
                self.assertEqual(page.evaluate(zoom), 'Zoom 2×')
                self.assertEqual(page.evaluate("localStorage.getItem('monai-delivery')"), 'http')
                page.once('dialog', lambda dialog: dialog.accept('Crib'))
                page.locator('#save-view').click()
                page.reload()
                self.assertTrue(page.evaluate("document.querySelector('video').muted"))
                self.assertEqual(page.evaluate("document.querySelector('video').volume"), 0.37)
                page.locator('#presets button').first.click()
                self.assertEqual(page.evaluate(zoom), 'Zoom 2×')
                page.get_by_label('Remove Crib').click()
                self.assertFalse(page.locator('#presets button').count())
                self.assertFalse(errors)
                browser.close()
            finally:
                server.shutdown()
