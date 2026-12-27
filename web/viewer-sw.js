const unavailablePage = `<!doctype html>
<html lang="en">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <meta name="theme-color" content="#111723">
  <title>Monai connection unavailable</title>
  <style>
    :root { color-scheme: dark; }
    body { margin: 0; background: #111723; color: #f3f6fc; font: 1rem/1.5 system-ui, sans-serif; }
    main { max-width: 30rem; margin: 12vh auto 0; padding: 1.5rem; }
    a { display: inline-grid; place-items: center; min-height: 44px; padding: 0 .75rem; color: #b4caff; }
  </style>
</head>
<body>
  <main>
    <h1>Can’t reach Monai</h1>
    <p>Check your connection and try again.</p>
    <a href="/camera.html">Try again</a>
  </main>
</body>
</html>`;

self.addEventListener('activate', event => event.waitUntil(self.clients.claim()));

self.addEventListener('fetch', event => {
  const request = event.request;
  if (request.mode !== 'navigate' || request.method !== 'GET') return;
  const url = new URL(request.url);
  if (url.origin !== self.location.origin || !['/', '/camera.html'].includes(url.pathname)) return;

  // Use the original navigation so authorization responses and redirects reach
  // the browser. A failed connection can only return this static document.
  event.respondWith(fetch(request).catch(() => new Response(unavailablePage, {
    status: 503,
    headers: {
      'Content-Type': 'text/html; charset=utf-8',
      'Cache-Control': 'no-store',
      'Content-Security-Policy': "default-src 'none'; style-src 'unsafe-inline'; frame-ancestors 'none'; base-uri 'none'",
      'X-Frame-Options': 'DENY'
    }
  })));
});
