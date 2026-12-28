(() => {
  const player = document.getElementById('camera-video');
  const wrapper = player.parentElement;
  const toggle = document.getElementById('show-baby');
  const person = document.getElementById('show-person');
  const follow = document.getElementById('follow');
  const wanted = () => (!toggle.disabled && (toggle.checked || follow?.checked)) || (!person.disabled && person.checked);
  const needsUpdates = () => Boolean(player.dataset.view) || wanted();
  const publish = boxes => player.dispatchEvent(new CustomEvent('monai-boxes', {detail:boxes}));
  const status = document.getElementById('box-state');
  const layer = document.createElement('div');
  layer.setAttribute('aria-hidden', 'true');
  layer.style.cssText = 'position:absolute;pointer-events:none;overflow:hidden;z-index:1;left:50%;top:50%;transform:translate(-50%,-50%)';
  const responsive = CSS.supports('container-type:size') && CSS.supports('width:1cqw');
  if (responsive) wrapper.style.containerType = 'size';
  const svgNamespace = 'http://www.w3.org/2000/svg';
  const fence = document.createElementNS(svgNamespace, 'svg');
  const boundary = document.createElementNS(svgNamespace, 'polygon');
  fence.style.cssText = 'display:none;width:100%;height:100%;position:absolute;inset:0';
  fence.classList.add('fence-outline');
  fence.setAttribute('viewBox', '0 0 10000 10000');
  fence.setAttribute('preserveAspectRatio', 'none');
  boundary.setAttribute('fill', 'none');
  boundary.setAttribute('stroke', '#ffd183');
  boundary.setAttribute('stroke-width', '2');
  boundary.setAttribute('stroke-dasharray', '6 4');
  boundary.setAttribute('vector-effect', 'non-scaling-stroke');
  fence.append(boundary);
  const babyOutlines = document.createElement('div');
  const personOutlines = document.createElement('div');
  const groups = [babyOutlines, personOutlines];
  for (const group of groups) group.style.cssText = 'position:absolute;inset:0';
  layer.append(fence, ...groups);
  wrapper.append(layer);

  const frameFallbackDelay = 125;
  let sequence = 0;
  let lastFrame = 0;
  let lastTimedCompositorFrame = -Infinity;
  let expiry;
  let pending;
  let nextPoll;
  let frames = [];
  let receivedAt = 0;
  let presentedAt = -1;
  let exact = false;
  let unavailableSince = null;
  let behindSince = null;

  function availability(available) {
    if (available || !wanted()) {
      unavailableSince = null;
      if (status.textContent) status.textContent = '';
      return;
    }
    const now = performance.now();
    unavailableSince ??= now;
    if (now - unavailableSince >= 2500 && !status.textContent) {
      status.textContent = 'Detection data unavailable';
    }
  }

  function align() {
    if (!player.videoWidth || !player.videoHeight) return;
    if (responsive) {
      // Resolve the contain box during layout, including intermediate resize frames.
      const ratio = player.videoWidth / player.videoHeight;
      layer.style.width = 'min(100cqw, calc(100cqh * ' + ratio + '))';
      layer.style.height = 'min(100cqh, calc(100cqw / ' + ratio + '))';
      return;
    }
    const scale = Math.min(player.clientWidth / player.videoWidth, player.clientHeight / player.videoHeight);
    const width = player.videoWidth * scale;
    const height = player.videoHeight * scale;
    Object.assign(layer.style, {
      width: width + 'px', height: height + 'px'
    });
  }

  function clear() {
    clearTimeout(expiry);
    for (const group of groups) group.replaceChildren();
    publish([]);
  }

  function reset() {
    sequence++;
    clear();
    fence.style.display = 'none';
    clearTimeout(nextPoll);
    nextPoll = null;
    pending?.abort();
    pending = null;
    lastFrame = 0;
    lastTimedCompositorFrame = -Infinity;
    frames = [];
    receivedAt = 0;
    presentedAt = -1;
    behindSince = null;
    availability(true);
  }

  function display(data, elapsed) {
    clearTimeout(expiry);
    if (player.seeking || !data.online || !Number.isFinite(data.ttl) || data.ttl > 450 || elapsed >= data.ttl ||
        !Array.isArray(data.boxes) || performance.now() - lastFrame > 450) {
      clear();
      availability(false);
      return;
    }
    const people = Array.isArray(data.people) ? data.people : [];
    availability(true);
    const valid = [];
    const counts = [0, 0];
    function render(box, blue) {
      if (!Array.isArray(box) || (box.length !== 4 && box.length !== 5)) return;
      const bounds = box.slice(0, 4);
      if (!bounds.every(Number.isInteger)) return;
      const [x, y, right, bottom] = bounds;
      if (x < 0 || y < 0 || right > 10000 || bottom > 10000 || x >= right || y >= bottom) return;
      const points = box[4];
      if (box.length === 5 && (!Array.isArray(points) || points.length < 3 || points.length > 16 ||
          !points.every(point => Array.isArray(point) && point.length === 2 &&
            point.every(Number.isInteger) && point[0] >= x && point[0] <= right &&
            point[1] >= y && point[1] <= bottom))) return;
      if (!blue) valid.push(bounds);
      if (!(blue ? person.checked : toggle.checked)) return;
      const kind = blue ? 1 : 0;
      const group = groups[kind];
      const existing = group.children[counts[kind]++];
      const geometry = JSON.stringify(box);
      if (existing?.dataset.geometry === geometry) return;
      const outline = document.createElement('div');
      outline.dataset.geometry = geometry;
      outline.className = blue ? 'person-outline' : 'baby-outline';
      const color = blue ? '#4387ff' : '#19ea72';
      Object.assign(outline.style, {
        position: 'absolute', border: points ? 'none' : '2px solid ' + color, boxSizing: 'border-box',
        left: x / 100 + '%', top: y / 100 + '%',
        width: (right - x) / 100 + '%', height: (bottom - y) / 100 + '%'
      });
      if (points) {
        const ns = 'http://www.w3.org/2000/svg';
        const svg = document.createElementNS(ns, 'svg');
        svg.style.cssText = 'display:block;width:100%;height:100%;overflow:visible';
        svg.setAttribute('viewBox', [x, y, right - x, bottom - y].join(' '));
        svg.setAttribute('preserveAspectRatio', 'none');
        const polygon = document.createElementNS(ns, 'polygon');
        polygon.setAttribute('points', points.map(point => point.join(',')).join(' '));
        polygon.setAttribute('fill', 'none');
        polygon.setAttribute('stroke', color);
        polygon.setAttribute('stroke-width', '2');
        polygon.setAttribute('vector-effect', 'non-scaling-stroke');
        svg.append(polygon);
        outline.append(svg);
      }
      if (existing) existing.replaceWith(outline);
      else group.append(outline);
    }
    data.boxes.forEach(box => render(box, false));
    people.forEach(box => render(box, true));
    groups.forEach((group, index) => {
      while (group.children.length > counts[index]) group.lastElementChild.remove();
    });
    publish(valid);
    expiry = setTimeout(clear, data.ttl - elapsed);
  }

  function showTimedFrame() {
    // MP4 buffering varies by browser. Only use a rectangle belonging to the
    // displayed frame, independent of the live camera's current position.
    if (!wanted() || !player.dataset.view || presentedAt < 0) return;
    const now = performance.now();
    const match = frames.findLast(frame => frame[0] <= presentedAt + 1);
    const age = presentedAt - (match?.[0] ?? -1000);
    if (!match || age > (exact ? 1 : 105) || now - receivedAt > 1000 || now - lastFrame > 450) {
      clear();
      availability(false);
      return;
    }
    display({online:true, ttl:450, boxes:match[1], people:match[2]}, now - lastFrame);
  }

  async function poll() {
    nextPoll = null;
    if (!needsUpdates() || document.hidden || player.paused || player.seeking || performance.now() - lastFrame > 450) {
      reset();
      return;
    }
    const active = sequence;
    const started = performance.now();
    const request = new AbortController();
    pending = request;
    const view = player.dataset.view;
    const timeout = setTimeout(() => request.abort(), view ? 1250 : 700);
    let delay = view ? 300 : 100;
    try {
      const url = view ? '/api/frames/' + view + '?at=' + Math.max(0, presentedAt) : '/api/detections';
      const response = await fetch(url, {cache: 'no-store', signal: request.signal});
      if (!response.ok) throw new Error('Metadata endpoint unavailable');
      const data = await response.json();
      if (active !== sequence) return;
      if (view) {
        if (!Array.isArray(data.frames) || !data.frames.every(item => Array.isArray(item) &&
            Number.isSafeInteger(item[0]) && Array.isArray(item[1]))) throw new Error();
        frames = data.frames;
        receivedAt = performance.now();
        if (presentedAt >= 0 && Number.isSafeInteger(data.latest) && data.latest - presentedAt > 8000) {
          behindSince ??= receivedAt;
          if (receivedAt - behindSince >= 2200) {
            player.dispatchEvent(new Event('monai-live-lag'));
            return;
          }
        } else {
          behindSince = null;
        }
        showTimedFrame();
      } else {
        display(data, performance.now() - started);
      }
    } catch {
      if (active !== sequence) return;
      behindSince = null;
      if (view) {
        // A failed poll cannot invalidate an already received match. The same
        // frame and freshness checks still apply until the next poll succeeds.
        showTimedFrame();
      } else {
        clear();
        availability(false);
      }
      delay = 500;
    } finally {
      clearTimeout(timeout);
      if (active === sequence) {
        pending = null;
        nextPoll = setTimeout(poll, delay);
      }
    }
  }

  let lastPresented = -1;
  let lastPosition = -1;
  function frame(fromCompositor, mediaTime) {
    if (document.hidden || player.paused || player.seeking || player.ended || player.readyState < 2 ||
        !player.videoWidth || !player.videoHeight) return;
    const view = player.dataset.view;
    const now = performance.now();
    // Layout and timeupdate can run between compositor callbacks while
    // currentTime is already ahead of the displayed frame.
    if (view && !fromCompositor && now - lastTimedCompositorFrame < frameFallbackDelay) return;
    // Some browser compositors suspend frame callbacks across a resize. Only
    // allow the fallback clock to advance when fresh video actually arrives.
    const quality = player.getVideoPlaybackQuality?.();
    const presented = quality ? quality.totalVideoFrames - quality.droppedVideoFrames : 0;
    if (!fromCompositor && (presented > 0 ? presented === lastPresented : player.currentTime === lastPosition)) return;
    lastPresented = presented;
    lastPosition = player.currentTime;
    lastFrame = now;
    if (boundary.hasAttribute('points')) fence.style.display = 'block';
    player.dispatchEvent(new Event('monai-frame'));
    if (view) {
      exact = fromCompositor && Number.isFinite(mediaTime);
      if (exact) lastTimedCompositorFrame = now;
      presentedAt = Math.round((exact ? mediaTime : player.currentTime) * 1000);
      showTimedFrame();
    }
    if (needsUpdates() && !pending && !nextPoll && !document.hidden) poll();
  }

  player.addEventListener('monai-fence', event => {
    const coords = event.detail;
    if (!Array.isArray(coords) || coords.length < 6 || coords.length > 16 || coords.length % 2 ||
        !coords.every(value => Number.isInteger(value) && value >= 0 && value <= 10000)) {
      boundary.removeAttribute('points');
      fence.style.display = 'none';
      return;
    }
    const points = [];
    for (let i = 0; i < coords.length; i += 2) points.push(coords[i] + ',' + coords[i+1]);
    boundary.setAttribute('points', points.join(' '));
    if (!player.paused && performance.now() - lastFrame <= 450) fence.style.display = 'block';
  });

  for (const [control, key] of [[toggle, 'monai-baby-box'], [person, 'monai-person-box']]) {
    try { control.checked = localStorage.getItem(key) !== 'off'; } catch {}
    control.addEventListener('change', () => {
      (control === toggle ? babyOutlines : personOutlines).replaceChildren();
      if (!wanted()) {
        if (needsUpdates()) availability(true);
        else reset();
      }
      try { localStorage.setItem(key, control.checked ? 'on' : 'off'); } catch {}
    });
  }
  for (const event of ['monai-reset', 'emptied', 'abort', 'waiting', 'seeking', 'pause', 'ended', 'error']) {
    player.addEventListener(event, reset);
  }
  function reflow() {
    align();
    frame(false);
  }
  for (const event of ['loadedmetadata', 'playing', 'resize']) player.addEventListener(event, reflow);
  new ResizeObserver(reflow).observe(player);
  document.addEventListener('fullscreenchange', reflow);
  document.addEventListener('visibilitychange', () => document.hidden ? reset() : reflow());
  window.addEventListener('pagehide', reset);
  window.addEventListener('pageshow', reflow);
  player.addEventListener('timeupdate', () => frame(false));
  setInterval(() => {
    if (performance.now() - lastFrame > 450) fence.style.display = 'none';
    if (!document.hidden && !player.paused && performance.now() - lastFrame >= frameFallbackDelay) frame(false);
  }, frameFallbackDelay);
  align();
  if (player.requestVideoFrameCallback) {
    function onFrame(now, metadata) {
      frame(true, metadata.mediaTime);
      player.requestVideoFrameCallback(onFrame);
    }
    player.requestVideoFrameCallback(onFrame);
  }
})();
