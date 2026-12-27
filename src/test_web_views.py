"""Browser regression using only a generated canvas stream and synthetic rectangles."""
import threading
import unittest
from web_portal import Portal, ThreadingHTTPServer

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


@unittest.skipUnless(sync_playwright, 'Requires Playwright and Chrome')
class WebViews(unittest.TestCase):
    def test_browser_crops(self):
        with ThreadingHTTPServer(('127.0.0.1', 0), Portal) as server, sync_playwright() as pw:
            threading.Thread(target=server.serve_forever, daemon=True).start()
            try:
                browser = pw.chromium.launch(channel='chrome', headless=True)
                page = browser.new_page()
                page.set_default_timeout(7000)
                errors = []
                page.on('pageerror', lambda error: errors.append(error.message))
                page.route('**/reader.js', lambda route: route.fulfill(body=READER, content_type='text/javascript'))
                boxes = [[1000, 2000, 3000, 5000]]
                page.route('**/api/detections', lambda route: route.fulfill(
                    json={'online': True, 'ttl': 450, 'boxes': boxes}))
                page.goto(f'http://127.0.0.1:{server.server_port}/camera.html')
                page.locator('.baby-outline').first.wait_for()
                for width, height in [(320, 640), (411, 900), (900, 411), (1440, 900)]:
                    page.set_viewport_size({'width': width, 'height': height})
                    self.assertTrue(page.evaluate('document.documentElement.scrollWidth === innerWidth'))
                page.locator('[data-panel="ai"]').click()
                page.locator('#follow').check()
                zoom = "document.querySelector('#zoom-btn').innerText"
                page.wait_for_function(zoom + ".includes('2×')")
                page.locator('[data-panel="view"]').click()
                page.locator('#show-baby').uncheck()
                page.wait_for_timeout(600)
                self.assertEqual(page.locator('.baby-outline').count(), 0)
                self.assertEqual(page.evaluate(zoom), 'Zoom 2×')
                boxes.append([6000, 1000, 8000, 4000])
                page.wait_for_function(zoom + ".includes('1×')")
                page.locator('#show-baby').check()
                page.wait_for_function("document.querySelectorAll('.baby-outline').length === 2")
                boxes.clear()
                page.wait_for_function("!document.querySelector('.baby-outline')")
                page.locator('#closeup').click()
                page.once('dialog', lambda dialog: dialog.accept('Crib'))
                page.locator('#save-view').click()
                page.reload()
                page.locator('#presets button').first.click()
                self.assertEqual(page.evaluate(zoom), 'Zoom 2×')
                page.get_by_label('Remove Crib').click()
                self.assertFalse(page.locator('#presets button').count())
                self.assertFalse(errors)
                browser.close()
            finally:
                server.shutdown()
