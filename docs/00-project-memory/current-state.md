# Current State

Purpose: Current verified behavior, implementation boundaries, and next actions.
Read when: Resuming native bridge or console work.

## Phase

Native independent video, 4K/480p browser playback, and camera quality control work. PTZ press/release is physically accepted. The owner ended implementation at this checkpoint and requested publication. Full Qt6 Monai app parity remains unfinished; resume only on a new request. The authoritative expanded workstream roadmap is [../ROADMAP.md](../ROADMAP.md).

## Verified native video (2026-10-07)

- Camera `192.168.1.209`, device `ebbf5f6d98fba329a5ia3j`, P2P skill 1603.
- Corrected LAN command 32 returns an answer and candidates. The earlier assertion that this camera never answers over TCP was disproven after wire/SDP corrections. LAN is now the default; MQTT remains optional and has no target-answer acceptance.
- Native path: Tuya 3.5 TCP authentication -> command-32 offer/answer -> controlled ICE -> conversation-0 AUTH/version/start -> authenticated AES/KCP -> proprietary HEVC PT95/ms -> standard HEVC PT96/90kHz -> MediaMTX UDP10000 -> RTSP8554 -> Qt6/OpenCV.
- Exact target RTC password came from owner-authorized official Monai runtime tracing in a separate diagnostic Android instance. CameraInfoBean.id and ConfigCameraBean.devId bound configuration to this camera. Original Android instance data was preserved.
- First decode: 108 frames, 1920x1080, 107 changed frames in 8.06 seconds. Fresh launcher from Windows Credential Manager: 382 frames, 1920x1080, 381 changed frames in 30.05 seconds, after phone live view closed and diagnostic Android shut down. User confirmed moving video in the native console.
- Authenticated UDP counters matched datagrams, with zero invalid HMACs and zero video sequence gaps during those observations. HEVC must not be parsed as H264 in diagnostics.
- Audio query2 returned [0,1,129,3,1,0], confirming the target PCM profile. Live PT99 has512bytes/16ms; adapter converts PCM16LE to network L16 PT97/16000/mono. RTSP and browser Opus carry audio. Owner hears it but reports hollow/distorted sound compared with the clear official app; acceptance remains open.

## Recovery and publication

- Owner explicitly requested plaintext camera credentials in private GitHub after disclosure of readable history/clones. `private/camera-credentials.json` and `private/camera-runtime-recovery.json` preserve authorized target recovery material; never print values. `restore_camera_credentials.ps1` restores the local key and device-specific Windows Credential Manager password. Google and Monai account passwords are not included.
- `start_bridge.ps1` defaults to LAN. An explicit process camera-password environment override is supported; normally the native binary reads `Monai-RTC/Camera/<deviceId>` from the current user's Windows Credential Manager.
- The diagnostic emulator is not part of playback. `research/trace_monai_runtime.py` preserves the redacted, target-bound tracing method.
- User authorized committing, pushing, and syncing all task work into private `MulattoTech/Monai-RTC` main. Consult live Git state for published SHA.

## Browser, quality, and console milestone (2026-10-07)

- Native clarity values measured live: 2 -> 848x480, 4 -> 1920x1080, 8 -> 3840x2160. `start_bridge.ps1` now defaults to 8. The Qt6 selector uses a loopback typed JSON control endpoint at 127.0.0.1:10001; session cancellation/join precedes the next quality session.
- Camera PT95 timestamps advance 49/50/51 ticks per frame at20fps (milliseconds). The adapter scales by90 and remaps PT95 to dynamic PT96. MediaMTX now identifies H265 and caches decoder parameters, instead of treating the track as Generic. This also explains the original unsupported-codec error.
- `start_browser_relay.ps1` uses AMD AMF to publish compatible H264 with periodic IDR frames: full resolution on `/MonaiBabyCameraBrowser`, 480p on `/MonaiBabyCamera480`. Full4K downsample gives854x480; nativeSD gives848x480. It restarts after camera quality changes to avoid accidental upscaling. MediaMTX owns automatic relay restart.
- `web/camera.html` is the tracked source for `http://MulattoTechBox/camera.html`; `deploy_browser.ps1` installs it in the existing home portal. The selector changes that viewer's H264 feed, not the camera for everyone. Dimensions/LIVE come from decoded frames; no invented latency label. Browser retries stalled playback.
- Local browser decoded both modes, including over9004Kframes. The user independently confirmed BOTH modes work on the wife's computer. Current configuration serves the existing LAN/private-network audience; no public internet exposure was added.
- Qt6 now sends real camera quality requests and hidden, serialized PTZ commands with the User environment local key. Errors are displayed. The older packaged console is closed. Updated title: Monai-RTC — Native Cybernetic Console (Qt6). Latest Qt runtime probe decoded117frames at3840x2160 in10s.
- Shared ICE close ownership removes the observed concurrent-close panic in Pion4.0.10. Session-tagged obsolete LAN events are ignored; legacy events without tags remain accepted on the authenticated connection. UHD allows3s reassembly/recovery before restart; SD/HD retains750ms. No sustained-latency or service-reboot claim is made.

## Deferred work after owner-requested stop

1. Fix audio quality: owner reports hollow/distorted audio on native console AND Pixel browser; official app sounds clear. Gain improves level, not clarity. Go-to-RTSP PCM roundtrip matches4000consecutive source samples exactly; RTP sequence delta1 and timestamp delta256 show no gaps in the measured capture. Investigate source request/profile and official-app processing.
2. Implement talk and custom audio over the recovered native speaker protocol. Qt now lists/selects the actual microphone and speaker and has listening gain, but microphone transmission is not wired yet.
3. Implement DP248 music using authenticated catalog IDs. Exact APK schema recovered. Numeric Monai camera ID/catalog session still need runtime recovery; do not substitute the account UID or invent audio IDs.
4. Add actual AI/settings controls and saved configuration, preserve pairing, and implement documented defaults only. Plan the new local baby-awake overlay as separate analysis with explicit confidence and timestamps.
5. Make the shared console/gateway accept per-camera adapters for Monai, Wyze and Axis. See PROTOCOL_REFERENCE.md for the contract; other-brand adapters are not implemented yet.
6. Complete long-run recovery and installed Windows service/reboot acceptance.

## Validation boundary

- Final checkpoint: full Go tests, vet and Windows build pass; all 15 Python tests pass. Isolated MediaMTX DESCRIBE/SETUP(video,audio)/PLAY return 200 with HEVC+L16 RTP and unchanged synthetic PCM bytes.
- Final rebuilt native binary was restarted at clarity 8. Live ffprobe confirms native HEVC 3840x2160 + L16/16000/mono, browser H264 3840x2160 + Opus, and lower-bandwidth H264 854x480 + Opus.
- Final Qt audio probe wrote 257,024 bytes in 8 seconds with active playback, zero buffer overruns and no reported errors. A QtAudio-versus-legacy-QAudio enum mismatch and signal conversion were corrected; bounded FFmpeg analysis prevents a startup PCM burst. This is output/transport evidence, not audible-fidelity acceptance.
- Actual native480p/1080p/4K, browser4K/480p, Pixel Wi-Fi and physical PTZ stopping are accepted. Audio quality, talk, catalog playback, full AI/settings parity and other-camera adapters are not accepted.
- Published predecessor: e187ee9 (browser/quality/PTZ). This closeout adds audio transport, protocol/recovery material and the expanded roadmap. Consult Git for the final publication SHA.

## Tooling

Go 1.23.9 and Python 3.12 under the current user's Local Programs directory. Windows Computer Use documented client failed with native pipe error 2 despite retry/reset; browser automation and CLI operations remain available.

## Latest owner acceptance and audio boundary

- Pixel Wi-Fi: owner confirmed the page opens and video plays at `http://192.168.1.243/camera.html`. Router DNS returns NXDOMAIN for the bare Windows hostname; the Windows hosts entry is not available on Android. Use the LAN IP bookmark on phones.
- PTZ: owner reported runaway movement from a single click. The original sender omitted STOP. Native control now sends DP119 direction followed by boolean DP116=true, handles unsolicited STATUS frames, stops on stdin EOF/release, and caps movement at 1.5s in Qt (CLI default250ms). Owner confirmed movement now stops correctly. Stop errors are surfaced.
- Live camera accepted move and stop; full Go tests/vet and all9Python tests pass after fixes.
- Owner additionally requests live audio, microphone choice/talk, built-in and custom lullabies. These remain deferred work after the owner-requested stop. The missing ffplay dependency was replaced by a resolved FFmpeg decoder and Qt QAudioSink. Native SDP now carries LPCM and browser relay carries Opus. Microphone/output selection persists in QSettings; talk and lullabies are still pending.

## Owner-requested closeout

- The owner requested a polished README, all checkpoint work in private GitHub main, an expanded roadmap reflecting the substantial engineering effort, and an end to work. No autonomous continuation is authorized by this checkpoint.
- [The roadmap](../ROADMAP.md) now separates delivered engineering workstreams from thirteen deferred deliverables, including Sprout Track/Baby Buddy/HomeKit and Wyze/Axis integration. The original seven CLOSED issues are historical umbrella tasks, not full product acceptance.
- Diagnostic Android remains closed. Its temporary Pie64_4 root-access flag and the global rooting flag are both disabled. Production playback uses the native Windows bridge.
- The older monai-lan-wire-repair work-item claim predates this closeout; its code was integrated earlier, but its lifecycle metadata still needs reconciliation before resumed implementation. Broad task verification remains pending; no full-service, full-AI, or audio-fidelity completion claim is made.
