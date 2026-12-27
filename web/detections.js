(() => {
  const player = document.getElementById('camera-video');
  const wrapper = player.parentElement;
  const toggle = document.getElementById('show-baby');
  const status = document.getElementById('box-state');
  const layer = document.createElement('div');
  layer.setAttribute('aria-hidden', 'true');
  layer.style.cssText = 'position:absolute;pointer-events:none;overflow:hidden';
  wrapper.append(layer);

  let sequence = 0;
  let lastFrame = 0;
  let expiry;
  let pending;
  let nextPoll;

  function align() {
    if (!player.videoWidth || !player.videoHeight) return;
    const scale = Math.min(player.clientWidth / player.videoWidth, player.clientHeight / player.videoHeight);
    const width = player.videoWidth * scale;
    const height = player.videoHeight * scale;
    Object.assign(layer.style, {
      width: width + 'px', height: height + 'px',
      left: (player.clientWidth - width) / 2 + 'px',
      top: (player.clientHeight - height) / 2 + 'px'
    });
  }

  function clear() {
    clearTimeout(expiry);
    layer.replaceChildren();
  }

  function reset() {
    sequence++;
    clear();
    clearTimeout(nextPoll);
    pending?.abort();
    pending = null;
    lastFrame = 0;
    status.textContent = '';
  }

  function display(data, elapsed) {
    clear();
    if (!data.online || elapsed >= data.ttl) {
      status.textContent = 'Waiting for camera metadata';
      return;
    }
    status.textContent = '';
    for (const box of data.boxes) {
      if (!Array.isArray(box) || box.length !== 4 || !box.every(Number.isInteger)) continue;
      const [x, y, right, bottom] = box;
      if (x < 0 || y < 0 || right > 10000 || bottom > 10000 || x >= right || y >= bottom) continue;
      const outline = document.createElement('div');
      outline.className = 'baby-outline';
      Object.assign(outline.style, {
        position: 'absolute', border: '2px solid #19ea72',
        left: x / 100 + '%', top: y / 100 + '%',
        width: (right - x) / 100 + '%', height: (bottom - y) / 100 + '%'
      });
      layer.append(outline);
    }
    expiry = setTimeout(clear, data.ttl - elapsed);
  }

  async function poll() {
    nextPoll = null;
    if (toggle.disabled || !toggle.checked || document.hidden || player.paused || performance.now() - lastFrame > 450) {
      reset();
      return;
    }
    const active = sequence;
    const started = performance.now();
    const request = new AbortController();
    pending = request;
    const timeout = setTimeout(() => request.abort(), 700);
    let delay = 100;
    try {
      const response = await fetch('/api/detections', {cache: 'no-store', signal: request.signal});
      if (!response.ok) throw new Error('Metadata endpoint unavailable');
      const data = await response.json();
      if (active === sequence) display(data, performance.now() - started);
    } catch {
      if (active !== sequence) return;
      clear();
      status.textContent = 'Camera metadata unavailable';
      delay = 3000;
    } finally {
      clearTimeout(timeout);
      if (active === sequence) {
        pending = null;
        nextPoll = setTimeout(poll, delay);
      }
    }
  }

  function frame() {
    lastFrame = performance.now();
    if (!toggle.disabled && toggle.checked && !pending && !nextPoll && !document.hidden) poll();
  }

  try { toggle.checked = localStorage.getItem('monai-baby-box') !== 'off'; } catch {}
  toggle.addEventListener('change', () => {
    reset();
    try { localStorage.setItem('monai-baby-box', toggle.checked ? 'on' : 'off'); } catch {}
  });
  for (const event of ['monai-reset', 'emptied', 'abort', 'waiting', 'pause', 'ended', 'error']) {
    player.addEventListener(event, reset);
  }
  player.addEventListener('resize', align);
  new ResizeObserver(align).observe(player);
  document.addEventListener('visibilitychange', reset);
  window.addEventListener('pagehide', reset);
  if (player.requestVideoFrameCallback) {
    function onFrame() {
      frame();
      player.requestVideoFrameCallback(onFrame);
    }
    player.requestVideoFrameCallback(onFrame);
  } else {
    player.addEventListener('timeupdate', frame);
  }
})();
