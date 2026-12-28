(() => {
  const MAX_INIT_BYTES = 1024 * 1024;

  function initializationCodec(bytes) {
    const view = new DataView(bytes.buffer, bytes.byteOffset, bytes.byteLength);
    const decoder = new TextDecoder('latin1');
    for (let offset = 0; offset + 8 <= bytes.length;) {
      const size = view.getUint32(offset);
      if (size < 8 || size > MAX_INIT_BYTES) throw new Error('Invalid media initialization');
      const end = offset + size;
      if (end > bytes.length) return null;
      if (decoder.decode(bytes.subarray(offset + 4, offset + 8)) === 'moov') {
        const movie = bytes.subarray(offset + 8, end);
        const tracks = decoder.decode(movie);
        const avc = tracks.indexOf('avcC');
        if (avc < 4 || avc + 8 > movie.length || movie[avc + 4] !== 1) {
          throw new Error('Unsupported camera video codec');
        }
        const profile = Array.from(movie.subarray(avc + 5, avc + 8),
          value => value.toString(16).padStart(2, '0')).join('');
        const audio = tracks.includes('mp4a') ? ',mp4a.40.2' : '';
        return 'video/mp4; codecs="avc1.' + profile + audio + '"';
      }
      offset = end;
    }
    return null;
  }

  const managed = typeof window.MediaSource !== 'function';
  const MediaBuffer = managed ? window.ManagedMediaSource : window.MediaSource;
  if (typeof MediaBuffer !== 'function') return;

  // The raw HTML media element remains the fallback for engines that cannot
  // append the timed MP4. Both paths use the same server presentation clock.
  window.MonaiBufferedPlayback = function (video, url, onFailure, onPlayBlocked, onAudioTrack) {
    const controller = new AbortController();
    const {signal} = controller;
    const source = new MediaBuffer();
    const objectURL = URL.createObjectURL(source);
    const remotePlaybackDisabled = video.disableRemotePlayback;
    let startup, displayed = false, awaitingGesture = false;
    // Safari requires an alternate AirPlay source or remote playback disabled
    // while using ManagedMediaSource. Restore the direct player's preference on close.
    if (managed) video.disableRemotePlayback = true;
    video.src = objectURL;

    function watchStartup() {
      if (signal.aborted || displayed || awaitingGesture) return;
      clearTimeout(startup);
      startup = setTimeout(() => {
        if (document.hidden) {
          document.addEventListener('visibilitychange', watchStartup, {once:true, signal});
          return;
        }
        fail();
      }, 15000);
    }
    video.addEventListener('monai-frame', () => {
      displayed = true;
      clearTimeout(startup);
    }, {once:true, signal});
    watchStartup();

    function close() {
      if (signal.aborted) return;
      clearTimeout(startup);
      controller.abort();
      URL.revokeObjectURL(objectURL);
      if (managed) video.disableRemotePlayback = remotePlaybackDisabled;
    }

    function fail(retry = false) {
      if (signal.aborted) return;
      close();
      onFailure(retry);
    }

    function receive(request) {
      return request.catch(error => {
        if (!signal.aborted) fail(true);
        throw error;
      });
    }

    source.addEventListener('sourceopen', async () => {
      try {
        const response = await receive(fetch(url, {signal, cache:'no-store'}));
        if (!response.ok || !response.body) {
          fail(true);
          return;
        }
        const reader = response.body.getReader();
        let initial = new Uint8Array();
        let codec;
        while (!codec) {
          const {value, done} = await receive(reader.read());
          if (done || initial.length + value.length > MAX_INIT_BYTES) {
            throw new Error('Camera video initialization unavailable');
          }
          const combined = new Uint8Array(initial.length + value.length);
          combined.set(initial);
          combined.set(value, initial.length);
          initial = combined;
          codec = initializationCodec(initial);
        }
        if (!MediaBuffer.isTypeSupported(codec)) throw new Error('Camera media format unavailable');
        const buffer = source.addSourceBuffer(codec);
        const update = operation => new Promise((resolve, reject) => {
          if (signal.aborted) {
            reject(signal.reason);
            return;
          }
          function cleanup() {
            buffer.removeEventListener('updateend', ended);
            buffer.removeEventListener('error', failed);
            signal.removeEventListener('abort', failed);
          }
          function ended() { cleanup(); resolve(); }
          function failed() { cleanup(); reject(new Error('Media buffer stopped')); }
          buffer.addEventListener('updateend', ended);
          buffer.addEventListener('error', failed);
          signal.addEventListener('abort', failed);
          try { operation(); } catch (error) { cleanup(); reject(error); }
        });

        await update(() => buffer.appendBuffer(initial));
        initial = null;
        if (!signal.aborted) onAudioTrack?.(codec.includes('mp4a'));
        video.play().catch(error => {
          if (signal.aborted || error.name !== 'NotAllowedError') return;
          awaitingGesture = true;
          clearTimeout(startup);
          onPlayBlocked();
          video.addEventListener('play', () => {
            awaitingGesture = false;
            watchStartup();
          }, {once:true, signal});
        });
        while (!signal.aborted) {
          const {value, done} = await receive(reader.read());
          if (done) {
            if (!buffer.buffered.length) throw new Error('Camera sent no playable frames');
            if (source.readyState === 'open') source.endOfStream();
            return;
          }
          await update(() => buffer.appendBuffer(value));
          const ranges = buffer.buffered;
          if (!ranges.length) continue;
          const first = ranges.start(ranges.length - 1);
          const end = ranges.end(ranges.length - 1);
          if (!document.hidden && !video.paused && !video.seeking && end - video.currentTime > 1.5) {
            video.currentTime = Math.max(first, end - 0.65);
          }
          // Bound browser memory even when a live view is paused for a while.
          // The normal resume path reconnects after an extended pause.
          const pruneBefore = Math.max(video.currentTime - 12, end - 25);
          if (!video.seeking && pruneBefore > ranges.start(0) + 5) {
            await update(() => buffer.remove(0, pruneBefore));
          }
        }
      } catch {
        fail();
      }
    }, {once:true, signal});
    return close;
  };
})();
