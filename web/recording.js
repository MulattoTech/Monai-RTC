(() => {
  const video = document.querySelector('#camera-video');
  const button = document.querySelector('#record-btn');
  const notice = document.querySelector('#record-state');
  const preview = document.querySelector('#clip');
  const save = document.querySelector('#save-clip');
  const shareClip = bindFileShare(document.querySelector('#share-clip'), () => {
    notice.textContent = 'Unable to share this clip. Use Save clip to download a copy.';
  });
  const quality = document.querySelector('#quality');
  let recorder;
  let clipRequest;
  let clipURL;
  let limit;
  let stall;
  let stopNote = '';
  let lastPaint = 0;

  function updateRecordButton() {
    const mode = video.dataset.recordingMode;
    button.hidden = mode === 'unavailable' || (!mode && !window.MediaRecorder);
    if (!recorder && !clipRequest) button.textContent = mode === 'export' ? 'Capture 10s' : 'Record';
  }

  function showClip(chunks, type, note = '', exported = false) {
    const extension = type.includes('mp4') ? 'mp4' : type.includes('matroska') ? 'mkv' : 'webm';
    const name = 'monai-' + new Date().toISOString().replace(/[:.]/g, '-') + '.' + extension;
    const file = new File(chunks, name, {type: type.split(';', 1)[0]});
    clipURL = URL.createObjectURL(file);
    const activeURL = clipURL;
    preview.parentElement.hidden = false;
    preview.hidden = false;
    preview.preload = exported ? 'metadata' : 'auto';
    preview.src = clipURL;
    preview.load();
    save.href = clipURL;
    save.download = file.name;
    shareClip(file);
    notice.textContent = note + 'Save this clip before leaving. Discard the preview when you’re done.';
    if (exported) {
      setTimeout(() => {
        if (clipURL !== activeURL || preview.readyState >= HTMLMediaElement.HAVE_METADATA) return;
        preview.hidden = true;
        notice.textContent = 'Use Save clip to open the video in your device’s player.';
      }, 4000);
    }
  }

  function finishExport() {
    clipRequest = null;
    quality.disabled = false;
    updateRecordButton();
  }

  function cancelExport() {
    if (!clipRequest) return;
    clipRequest.abort();
    finishExport();
    notice.textContent = 'Clip capture canceled.';
  }

  async function exportClip() {
    const request = new AbortController();
    clipRequest = request;
    const timeout = setTimeout(() => request.abort(), 32000);
    quality.disabled = true;
    button.textContent = 'Cancel capture';
    notice.textContent = 'Capturing a 10-second clip…';
    try {
      const reply = await fetch('/clip/' + quality.value + '.mp4', {
        headers:{'X-Monai-Clip':'export'}, cache:'no-store', signal:request.signal, redirect:'error'
      });
      if (!reply.ok || reply.headers.get('Content-Type') !== 'video/mp4') throw new Error();
      const clip = await reply.blob();
      if (!clip.size) throw new Error();
      if (clipRequest === request) showClip([clip], 'video/mp4', '', true);
    } catch {
      if (clipRequest === request) notice.textContent = 'Could not capture the clip. Try again while live video is playing.';
    } finally {
      clearTimeout(timeout);
      if (clipRequest === request) finishExport();
    }
  }
  video.addEventListener('monai-recording-mode', updateRecordButton);
  updateRecordButton();

  function clearStall() {
    clearTimeout(stall);
    stall = null;
  }

  function stop(note = '') {
    if (recorder?.state === 'recording') {
      stopNote = note;
      clearStall();
      recorder.stop();
      button.disabled = true;
      notice.textContent = 'Preparing clip…';
    }
  }

  function releaseClip() {
    preview.pause();
    preview.removeAttribute('src');
    preview.load();
    save.removeAttribute('href');
    shareClip(null);
    preview.parentElement.hidden = true;
    if (clipURL) URL.revokeObjectURL(clipURL);
    clipURL = null;
  }

  video.addEventListener('monai-frame', () => {
    lastPaint = performance.now();
    if (stall) clearStall();
  });
  video.addEventListener('playing', clearStall);
  video.addEventListener('waiting', () => {
    if (recorder?.state === 'recording' && !stall) {
      stall = setTimeout(() => stop('Video stalled. '), 3000);
    }
  });

  button.addEventListener('click', () => {
    if (recorder) return stop();
    if (clipRequest) return cancelExport();
    if (clipURL) {
      notice.textContent = 'Save a copy if needed, then discard this preview before recording again.';
      return;
    }
    if (video.paused || !video.videoWidth || !lastPaint || performance.now() - lastPaint > 1500) {
      notice.textContent = 'Wait for live video before recording.';
      return;
    }
    if (video.dataset.recordingMode === 'export') return exportClip();
    if (!window.MediaRecorder) return;
    let source = video.srcObject;
    if (!source && video.src && video.readyState >= 2 && video.captureStream) {
      try { source = video.captureStream(); } catch {}
    }
    const captured = video.srcObject ? null : source;
    const tracks = source?.getTracks().filter(track => track.readyState === 'live') ?? [];
    const picture = tracks.find(track => track.kind === 'video');
    if (!picture) {
      captured?.getTracks().forEach(track => track.stop());
      notice.textContent = 'Wait for live video before recording.';
      return;
    }
    const chunks = [];
    let failed = false;
    stopNote = '';
    const pictureEnded = () => stop('Video ended. ');
    try {
      // MediaRecorder stops with an error if tracks are added to or removed
      // from its input. Keep the current tracks without changing the player.
      recorder = new MediaRecorder(new MediaStream(tracks));
      recorder.ondataavailable = event => {
        if (event.data.size) chunks.push(event.data);
      };
      recorder.onerror = () => { failed = true; };
      recorder.onstop = () => {
        picture.removeEventListener('ended', pictureEnded);
        captured?.getTracks().forEach(track => track.stop());
        clearTimeout(limit);
        clearStall();
        quality.disabled = false;
        button.disabled = false;
        recorder = null;
        updateRecordButton();
        if (failed || !chunks.length) {
          notice.textContent = 'The browser could not finish this clip.';
          return;
        }
        showClip(chunks, chunks[0].type, stopNote);
      };
      // Finalize the clip in one chunk. Chromium's chunked WebM format can
      // omit the duration, making the preview and downloaded file harder to seek.
      recorder.start();
      picture.addEventListener('ended', pictureEnded, {once:true});
    } catch {
      captured?.getTracks().forEach(track => track.stop());
      recorder = null;
      notice.textContent = 'This browser could not start recording.';
      return;
    }
    quality.disabled = true;
    button.textContent = 'Stop recording';
    notice.textContent = tracks.some(track => track.kind === 'audio')
      ? 'Recording video and camera audio locally · 5 min limit'
      : 'Recording silent video locally · 5 min limit';
    limit = setTimeout(stop, 300000);
  });
  document.querySelector('#discard-clip').addEventListener('click', () => {
    releaseClip();
    notice.textContent = '';
  });
  for (const event of ['monai-reset', 'emptied', 'ended', 'error', 'pause']) {
    video.addEventListener(event, () => {
      lastPaint = 0;
      cancelExport();
      stop();
    });
  }
  window.addEventListener('pagehide', () => {
    cancelExport();
    stop();
  });
})();
