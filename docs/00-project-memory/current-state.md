# Current State

Purpose: Current verified behavior, implementation boundaries, and next actions.
Read when: Resuming native bridge or console work.

## Phase

Native independent video works. Browser compatibility, camera controls, quality selection, and the expanded Qt6 console are active work.

## Verified native video (2026-10-07)

- Camera `192.168.1.209`, device `ebbf5f6d98fba329a5ia3j`, P2P skill 1603.
- Corrected LAN command 32 returns an answer and candidates. The earlier assertion that this camera never answers over TCP was disproven after wire/SDP corrections. LAN is now the default; MQTT remains optional and has no target-answer acceptance.
- Native path: Tuya 3.5 TCP authentication -> command-32 offer/answer -> controlled ICE -> conversation-0 AUTH/version/start -> authenticated AES/KCP -> HEVC RTP PT95 -> MediaMTX UDP10000 -> RTSP8554 -> Qt6/OpenCV.
- Exact target RTC password came from owner-authorized official Monai runtime tracing in a separate diagnostic Android instance. CameraInfoBean.id and ConfigCameraBean.devId bound configuration to this camera. Original Android instance data was preserved.
- First decode: 108 frames, 1920x1080, 107 changed frames in 8.06 seconds. Fresh launcher from Windows Credential Manager: 382 frames, 1920x1080, 381 changed frames in 30.05 seconds, after phone live view closed and diagnostic Android shut down. User confirmed moving video in the native console.
- Authenticated UDP counters matched datagrams, with zero invalid HMACs and zero video sequence gaps during those observations. HEVC must not be parsed as H264 in diagnostics.
- Audio PT99 appears PCM-like but codec/rate is unverified. MediaMTX advertises video only.

## Recovery and publication

- Owner explicitly requested plaintext camera credentials in private GitHub after disclosure of readable history/clones. `private/camera-credentials.json` is the authorized recovery source; never print values. `restore_camera_credentials.ps1` restores the local key and device-specific Windows Credential Manager password. Google and Monai account passwords are not included.
- `start_bridge.ps1` defaults to LAN. An explicit process camera-password environment override is supported; normally the native binary reads `Monai-RTC/Camera/<deviceId>` from the current user's Windows Credential Manager.
- The diagnostic emulator is not part of playback. `research/trace_monai_runtime.py` preserves the redacted, target-bound tracing method.
- User authorized committing, pushing, and syncing all task work into private `MulattoTech/Monai-RTC` main. Consult live Git state for published SHA.

## Current gaps and next actions

1. Wife-facing `http://MulattoTechBox/camera.html` embeds native HEVC WebRTC. Add an H264 browser relay while retaining HEVC. Remove fixed resolution/latency claims and measure decoded dimensions. Served source: `C:/Users/Dylan/home-portal/camera.html`.
2. Implement real clarity selection. Native IOCtrlSetVideoClarity sends command 9 with uint32 payload zero, clarity. Startup currently sends clarity 4. SDK mappings: 2=SD, 4=HD, 8=UHD. Verify actual dimensions before claiming 480p or 4K.
3. Repair PTZ environment loading and error reporting. Current console discards subprocess errors; an older packaged MonaiConsole also runs. Verify physical motor/stop behavior without popup terminals.
4. Expand standalone Cybernetic Console Qt6: capability-driven app controls, AI functions, camera configuration, saved settings and restore defaults. Preserve pairing; factory reset is not a settings reset. Do not invent undocumented hardware/cloud functions.
5. Verify audio, sustained recovery, installed Windows service/reboot behavior, and full issue acceptance. Closed GitHub issues alone are not proof.

## Validation boundary

Go tests/vet, Python console tests, service contract checks, and isolated HEVC RTP/RTSP smoke passed during development. Synthetic transport is not camera decoding proof. Rerun checks after final source changes. Browser playback, PTZ, 480p/4K, audio, and complete app parity remain pending.

## Tooling

Go 1.23.9 and Python 3.12 under the current user's Local Programs directory. Windows Computer Use documented client failed with native pipe error 2 despite retry/reset; browser automation and CLI operations remain available.
