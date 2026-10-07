# Current State

Purpose: Current verified behavior, implementation boundaries, and next actions.
Read when: Resuming native bridge or console work.

## Phase

Native independent video, 4K/480p browser playback, and camera quality control work. PTZ press/release is physically accepted. Full Qt6 Monai app parity remains active work.

## Verified native video (2026-10-07)

- Camera `192.168.1.209`, device `ebbf5f6d98fba329a5ia3j`, P2P skill 1603.
- Corrected LAN command 32 returns an answer and candidates. The earlier assertion that this camera never answers over TCP was disproven after wire/SDP corrections. LAN is now the default; MQTT remains optional and has no target-answer acceptance.
- Native path: Tuya 3.5 TCP authentication -> command-32 offer/answer -> controlled ICE -> conversation-0 AUTH/version/start -> authenticated AES/KCP -> proprietary HEVC PT95/ms -> standard HEVC PT96/90kHz -> MediaMTX UDP10000 -> RTSP8554 -> Qt6/OpenCV.
- Exact target RTC password came from owner-authorized official Monai runtime tracing in a separate diagnostic Android instance. CameraInfoBean.id and ConfigCameraBean.devId bound configuration to this camera. Original Android instance data was preserved.
- First decode: 108 frames, 1920x1080, 107 changed frames in 8.06 seconds. Fresh launcher from Windows Credential Manager: 382 frames, 1920x1080, 381 changed frames in 30.05 seconds, after phone live view closed and diagnostic Android shut down. User confirmed moving video in the native console.
- Authenticated UDP counters matched datagrams, with zero invalid HMACs and zero video sequence gaps during those observations. HEVC must not be parsed as H264 in diagnostics.
- Audio receive investigation: live PT99 has 512-byte payloads at 16ms timestamp intervals, with signed little-endian PCM-like samples. Format metadata is still being resolved; MediaMTX currently advertises video only.

## Recovery and publication

- Owner explicitly requested plaintext camera credentials in private GitHub after disclosure of readable history/clones. `private/camera-credentials.json` is the authorized recovery source; never print values. `restore_camera_credentials.ps1` restores the local key and device-specific Windows Credential Manager password. Google and Monai account passwords are not included.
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

## Current gaps and next actions

1. Confirm physical PTZ behavior and obtain the exact target DP schema/stop mapping; a DP119 command received an ACK, which alone does not prove motor movement. User popup is pending.
2. Expand Cybernetic Console Qt6 with actual Monai controls, AI functions, camera configuration, saved settings, and documented defaults. Read-only APK capability inventory is underway. Preserve pairing; factory reset is not a settings reset.
3. Verify audio codec/rate, two-way talk, long-run recovery, and installed Windows service/reboot. Complete app parity and closed issue acceptance must not be inferred from working video.

## Validation boundary

Go tests/vet, Python console tests, service contract checks, and isolated HEVC RTP/RTSP smoke passed during development. Synthetic transport is not camera decoding proof. Rerun checks after final source changes. Browser playback and actual480p/4K are proven. PTZ physical acceptance, audio, and complete app parity remain pending. Eight Python tests, Go tests/vet,50concurrentICEclose regression repetitions, service contract, and isolated standardHEVCPT96 RTSP smoke pass.

## Tooling

Go 1.23.9 and Python 3.12 under the current user's Local Programs directory. Windows Computer Use documented client failed with native pipe error 2 despite retry/reset; browser automation and CLI operations remain available.

## Latest owner acceptance and active audio work

- Pixel Wi-Fi: owner confirmed the page opens and video plays at `http://192.168.1.243/camera.html`. Router DNS returns NXDOMAIN for the bare Windows hostname; the Windows hosts entry is not available on Android. Use the LAN IP bookmark on phones.
- PTZ: owner reported runaway movement from a single click. The original sender omitted STOP. Native control now sends DP119 direction followed by boolean DP116=true, handles unsolicited STATUS frames, stops on stdin EOF/release, and caps movement at 1.5s in Qt (CLI default250ms). Owner confirmed movement now stops correctly. Stop errors are surfaced.
- Live camera accepted move and stop; full Go tests/vet and all9Python tests pass after fixes.
- Owner additionally requests live audio, microphone choice/talk, built-in and custom lullabies. These remain active implementation work. Literal ffplay invocation fails PATH lookup, and the native SDP currently has no audio track. Do not claim these work from the existing buttons.
