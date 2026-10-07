# Engineering roadmap

**Checkpoint: 2026-10-07 · Implementation stopped at the owner's request.**

The original seven GitHub issues were broad task headings. Delivering a usable
native camera feed required substantial protocol research, credential recovery,
Android diagnostics, transport fixes, desktop work, browser compatibility work,
and physical acceptance. This roadmap records those workstreams and their actual
boundaries. It does not invent a count of individual commands or investigation steps.

The next product direction is a shared dashboard for Monai and Wyze cameras,
with possible Axis support and connections to Sprout Track, Baby Buddy, HomeKit,
or a similar platform. No further implementation is scheduled by this checkpoint.

## Status at a glance

| Workstream | Status | Acceptance boundary |
| --- | --- | --- |
| Target recovery and LAN signaling | Verified on this camera | Optional MQTT answer still unverified |
| Native video transport | Verified through 4K | Long-run recovery remains open |
| RTSP and browser delivery | Verified, including another PC and Pixel Wi-Fi | Current deployment is LAN/private-network only |
| Qt6 viewing and camera quality | Verified | Full Monai app parity is unfinished |
| Pan/tilt and stop behavior | Physically accepted | No verified home-position control |
| Audio receive and device selection | Transport verified | Hollow/distorted sound remains an open defect |
| Talk-back | Protocol research and framing helpers | No working microphone transmission yet |
| Lullabies and custom audio | APK mappings recovered | Catalog, UI and physical playback remain open |
| AI, settings and defaults | Capability inventory recovered | Controls, defaults and overlay remain open |
| Multi-camera adapters and dashboard | Architecture documented | Monai remains a single-camera deployment |
| Windows service and endurance | Packaging/checks exist | Installation, reboot and endurance not accepted |

## Delivered engineering milestones

Checked items describe completed work, with evidence limits called out below.

### 1. Recover the real target protocol and authorization

- [x] Correlate LAN traffic, camera identity and target-specific configuration.
- [x] Investigate MQTT topics, account identities and protocol-302 framing.
- [x] Implement the optional MQTT signaling path and retain its unverified status.
- [x] Correct LAN command-32 framing/SDP and obtain a real answer plus candidates.
- [x] Supersede the earlier conclusion that this camera never answers over TCP.
- [x] Recover the exact target RTC configuration through owner-authorized diagnostics.
- [x] Bind recovered data to the target device instead of guessing credentials.
- [x] Load runtime credentials from Windows Credential Manager and user configuration.

### 2. Build a controlled diagnostic environment

- [x] Use a separate Monai Diagnostic Android instance, preserving the original instance.
- [x] Work through official-app licensing/sign-in with the owner.
- [x] Preserve target-bound runtime tracing and APK inspection tools.
- [x] Record the current APK package, version, code and SHA-256 provenance.
- [x] Distinguish the current APK from a same-version scratch artifact.
- [x] Document the unavailable Windows Computer Use helper and available CLI/browser paths.
- [x] Verify independent native playback after phone live view and Android were closed.
- [x] Close diagnostic work and restore its temporary root-access setting.

### 3. Receive and translate native media

- [x] Negotiate controlled ICE and direct camera-to-PC UDP.
- [x] Implement conversation-0 authentication/version/start exchanges.
- [x] Validate packet authentication and decrypt AES/KCP media.
- [x] Handle KCP acknowledgements, reordering, fragmentation and IMM framing.
- [x] Identify the actual video as HEVC and preserve decoder parameters.
- [x] Convert proprietary video PT95 to dynamic PT96.
- [x] Convert camera millisecond timestamps to the 90 kHz RTP clock.
- [x] Publish RTP to MediaMTX and decode native RTSP frames.
- [x] Measure camera clarity 2/4/8 as 848×480, 1920×1080 and 3840×2160.

### 4. Make the stream usable in browsers and on the network

- [x] Diagnose the original unsupported-codec browser error.
- [x] Publish browser-compatible H.264 full-resolution and 480p paths.
- [x] Configure periodic AMF IDRs and headers so new viewers can join.
- [x] Restart the relay after camera quality changes to avoid stale dimensions.
- [x] Add viewer quality selection, reconnect and actual decoded dimensions.
- [x] Require decoded frames before displaying LIVE.
- [x] Track and deploy the existing home-portal camera page.
- [x] Obtain owner confirmation of both modes on the wife's computer.
- [x] Diagnose the Android hostname failure and verify Pixel viewing by LAN IP.

### 5. Deliver native Qt6 viewing and bounded camera controls

- [x] Display native video in the standalone Qt6 console.
- [x] Add real 480p/1080p/4K camera requests through a loopback control endpoint.
- [x] Serialize session replacement and reject malformed/nonlocal control requests.
- [x] Hide command windows and surface command errors in the console.
- [x] Replace direction-only PTZ with move plus typed DP116 STOP.
- [x] Handle unsolicited status packets before the control acknowledgement.
- [x] Stop on release/EOF and cap Qt movement at 1.5 seconds.
- [x] Preserve STOP cleanup on cancellation and close.
- [x] Obtain physical confirmation that movement stops correctly.
- [x] Disable unimplemented home-position and lullaby controls.

### 6. Establish the audio transport and its unresolved fidelity boundary

- [x] Query the camera's actual audio profile instead of assuming G.711/AAC.
- [x] Confirm PCM16, 16 kHz, mono and the observed 512-byte/16-ms packet cadence.
- [x] Convert PT99 PCM16LE to PT97 network-order L16 and its correct clock.
- [x] Carry native RTSP audio and browser Opus audio.
- [x] Replace the missing ffplay dependency with discovered FFmpeg and QAudioSink.
- [x] Add output/microphone selection and listening gain.
- [x] Preserve partial audio writes, correct Qt audio state handling and bound startup/output buffering.
- [x] Add audio sequence-gap/duplicate diagnostics and regression coverage.
- [x] Measure an exact 4,000-sample source-to-RTSP match and a gap-free bounded capture.
- [x] Compare owner feedback across the console, Pixel browser and official app.
- [ ] Resolve hollow/distorted audio; the official app sounds clearer.

### 7. Preserve control research and recovery

- [x] Recover DP248 play/pause/resume/stop JSON from the current APK.
- [x] Identify authenticated music-catalog routes and camera-ID distinctions.
- [x] Recover DP249/250/251 schedule, soothing and face-detection fields.
- [x] Read actual target data points without inventing unsupported defaults.
- [x] Recover the native speaker-control and 32-byte outgoing PCM packet layouts.
- [x] Add framing helpers and synthetic tests; keep live talk acceptance separate.
- [x] Document source-to-RTSP/WebRTC formats, key roles and control behavior.
- [x] Preserve owner-authorized plaintext target recovery files in the private repository.
- [x] Document a camera-adapter contract and separate future analysis overlays.

## Remaining roadmap and acceptance gates

These are deferred deliverables, not background work or completed features.

| Order | Deliverable | Evidence required before marking complete |
| --- | --- | --- |
| 1 | Audio fidelity | Owner comparison with the official app on the same camera; normal room sound clear on native and browser paths; continuity and playback-buffer checks |
| 2 | Microphone talk-back | Selected microphone reaches the physical camera; press/release and disconnect stop transmission; verified speaker-start/stop responses |
| 3 | Built-in lullabies | Authenticated catalog bound to the camera; correct play, pause, resume and stop; physical audible confirmation and accurate UI state |
| 4 | Custom audio | Validated file conversion and speaker transport; bounded playback, cancellation, volume and recovery behavior |
| 5 | Camera configuration | Capability-aware controls, readback, saved configuration and evidence-based defaults; pairing preserved; no guessed factory reset |
| 6 | OEM AI controls | Verified supported settings and events, with local versus cloud requirements displayed accurately |
| 7 | Baby-awake overlay | Timestamped state/confidence from a separate analysis path; accuracy/latency measured; original video retained |
| 8 | Shared camera registry/adapters | Stable IDs, per-camera credentials/ports/paths, declared capabilities and independent lifecycle; migrate current single-camera defaults |
| 9 | Wyze and Axis adapters | Model-specific discovery/protocol support and hardware acceptance for viewing/control; unsupported operations unavailable in the UI |
| 10 | Unified dashboard | Multiple live cameras, common controls, audio routing, reconnect, health and capability panels using the shared contract |
| 11 | Baby activity integrations | Choose actual Sprout Track/Baby Buddy integration surface; verify authentication, mapping and read/write behavior without mixing camera secrets |
| 12 | Home platform integration | Choose HomeKit or another target; verify its stream/control requirements and actual household-device behavior |
| 13 | Deployment and endurance | Installed Windows services, current-user/service credential context, restart/reboot, network loss and sustained-load acceptance |

Dependencies: audio fidelity and talk transport precede accepted custom speaker
playback; the shared adapter contract precedes other-camera UI parity; dashboard
connectors depend on the actual chosen platform APIs. No cloud API, camera model,
or HomeKit compatibility is assumed solely from a product name.

## Original GitHub issues: historical mapping

All seven original issues were observed CLOSED at this checkpoint. That is tracker
history, not proof of the broader acceptance gates above. Do not use seven closed
issues as a claim that the whole monitor/dashboard product is finished.

| Original issue | Current mapping | Remaining boundary |
| --- | --- | --- |
| [#1 LAN handshake](https://github.com/MulattoTech/Monai-RTC/issues/1) | Workstreams 1–3; target LAN path verified | MQTT target answer optional/unverified |
| [#2 UDP demux](https://github.com/MulattoTech/Monai-RTC/issues/2) | Workstream 3; native HEVC decoded through 4K | Endurance/recovery qualification |
| [#3 MediaMTX](https://github.com/MulattoTech/Monai-RTC/issues/3) | Workstreams 3–4; RTSP and browser delivery | Future per-camera deployment |
| [#4 Watchdog](https://github.com/MulattoTech/Monai-RTC/issues/4) | Retry/session/reconnect handling implemented | Hardware network-loss and long-run acceptance |
| [#5 Audio](https://github.com/MulattoTech/Monai-RTC/issues/5) | Workstream 6; transport and listening implemented | Fidelity unresolved; talk/custom playback unfinished |
| [#6 HUD/PTZ/latency](https://github.com/MulattoTech/Monai-RTC/issues/6) | Workstream 5; video, quality and PTZ accepted | Sustained latency target and full app parity unverified |
| [#7 Service packaging](https://github.com/MulattoTech/Monai-RTC/issues/7) | Packaging and isolated checks exist | Installed-service/reboot acceptance unfinished |

## Evidence and continuation

- [Current state](00-project-memory/current-state.md): latest physical acceptance and runtime limits.
- [Protocol reference](PROTOCOL_REFERENCE.md): packet formats, conversions, data points and provenance.
- [Change log](07-decisions/change-log.md): durable investigation and implementation history.
- [Owned task](00-project-memory/active-task.md): preserved continuation contract.

Synthetic unit/transport tests establish their specific software properties. They
do not substitute for clear audio, physical controls, long-run reliability, or
an installed-service reboot. Resume only after a new owner request and reconcile
the preserved task/legacy work-item claims before new implementation.
