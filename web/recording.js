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
  let clipURL;
  let limit;
  let stall;
  let stopNote = '';
  let lastPaint = 0;

  if (!window.MediaRecorder) {
    button.disabled = true;
    notice.textContent = 'Recording is unavailable in this browser.';
    return;
  }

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
    if (clipURL) {
      notice.textContent = 'Save a copy if needed, then discard this preview before recording again.';
      return;
    }
    if (video.paused || !video.videoWidth || !lastPaint || performance.now() - lastPaint > 1500) {
      notice.textContent = 'Wait for live video before recording.';
      return;
    }
    let source = video.srcObject;
    if (!source && video.src && video.readyState >= 2 && video.captureStream) {
      try { source = video.captureStream(); } catch {}
    }
    const captured = video.srcObject ? null : source;
    if (!source?.active || !source.getVideoTracks().length) {
      captured?.getTracks().forEach(track => track.stop());
      notice.textContent = 'Wait for live video before recording.';
      return;
    }
    const chunks = [];
    let failed = false;
    stopNote = '';
    try {
      recorder = new MediaRecorder(source);
      recorder.ondataavailable = event => {
        if (event.data.size) chunks.push(event.data);
      };
      recorder.onerror = () => { failed = true; };
      recorder.onstop = () => {
        captured?.getTracks().forEach(track => track.stop());
        clearTimeout(limit);
        clearStall();
        quality.disabled = false;
        button.disabled = false;
        button.textContent = 'Record';
        recorder = null;
        if (failed || !chunks.length) {
          notice.textContent = 'The browser could not finish this clip.';
          return;
        }
        const type = chunks[0].type;
        const extension = type.includes('mp4') ? 'mp4' : type.includes('matroska') ? 'mkv' : 'webm';
        const name = 'monai-' + new Date().toISOString().replace(/[:.]/g, '-') + '.' + extension;
        const file = new File(chunks, name, {type: type.split(';', 1)[0]});
        clipURL = URL.createObjectURL(file);
        preview.src = clipURL;
        save.href = clipURL;
        save.download = file.name;
        shareClip(file);
        preview.parentElement.hidden = false;
        notice.textContent = stopNote + 'Save this clip before leaving. Discard the preview when you’re done.';
      };
      // Finalize the clip in one chunk. Chromium's chunked WebM format can
      // omit the duration, making the preview and downloaded file harder to seek.
      recorder.start();
    } catch {
      captured?.getTracks().forEach(track => track.stop());
      recorder = null;
      notice.textContent = 'This browser could not start recording.';
      return;
    }
    quality.disabled = true;
    button.textContent = 'Stop recording';
    notice.textContent = source.getAudioTracks().length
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
      stop();
    });
  }
  window.addEventListener('pagehide', () => stop());
})();
