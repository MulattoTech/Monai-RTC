# 🛰️ Monai-RTC Architecture & Agent Implementation Specification
**Target Device:** Monai Baby Smart Monitor (DIWAND Pte. Ltd. / GrowingBaby)  
**Hardware Platform:** Ingenic / Anyka Tuya IPC (Firmware SDK 6.2.13, Protocol 3.5)  
**Assigned Engineering Agents:** Codex, Luna, Sol, Astra, Antigravity

---

The current delivery plan and remaining acceptance gates are in [ROADMAP.md](ROADMAP.md). The original task headings below are historical investigation context.

## Current authority: native video milestone (2026-10-07)

The detailed, current protocol and camera-fleet contract is [PROTOCOL_REFERENCE.md](PROTOCOL_REFERENCE.md). Audio now has a verified PCM16/16k mono transport but remains audibly hollow compared with the official app. PTZ stop is physically accepted. Future Wyze/Axis adapters and baby-awake analysis must share the gateway/console without inheriting Monai protocol assumptions.


This section supersedes earlier unverified roadmap statements below. Corrected LAN command 32 returns a real answer and ICE candidates. Native AUTH with the exact target RTC password produces authenticated HEVC RTP PT95. MediaMTX and Qt6 decode 1920x1080 video: 382 frames / 30.05 seconds from a fresh vault-backed launch after phone playback and diagnostic Android were closed. LAN is the default. MQTT has no target-answer acceptance.

The owner expressly authorized plaintext target camera recovery material in this private repository. `private/camera-credentials.json`, `restore_camera_credentials.ps1`, and `research/trace_monai_runtime.py` preserve recovery and discovery. Never print values. The runtime uses Windows Credential Manager for the camera password.

### Verified browser and resolution extension

Measured camera output: SD(2)=848x480, HD(4)=1920x1080, UHD(8)=3840x2160. The native publisher translates proprietary PT95/millisecond timestamps to standard PT96/90kHz. MediaMTX's gortsplib identifies H265 only on dynamic payload types 96..127 ([format implementation](https://github.com/bluenviron/gortsplib/blob/main/pkg/format/format.go)); leaving PT95 produced a Generic track and the unsupported-codec reader error.

AMD AMF H264 relay publishes full resolution and 480p with forced IDR frames every second. MediaMTX owns relay restart; the relay also restarts when requested camera quality changes. The served page reports decoded dimensions, switches derived feeds, and reconnects after stalls. Both modes were confirmed on the wife's computer. Updated Qt6 runtime decoded 117 4K frames/10s. Browser selection and global camera quality are separate controls.

### App capability inventory

Evidence: official Monai APK (`C:/Tools/Dev/monai-service/research/monai_base.apk`, classes3.dex/classes6.dex). Static class names are discovery evidence, not working native controls.

| Capability | App evidence | Implementation boundary |
| --- | --- | --- |
| Live/clarity | IPCDevice.startPreview/setVideoClarity/getSupportClaritys | Native video and 2/4/8 quality verified |
| PTZ | IPCDevice.startMoveCamera/stopMoveCamera; PTZDPModel ptz_control/ptz_stop | DP119 direction plus boolean DP116 stop; owner accepted press/release |
| Talk/listen | IPCDevice.setMute/startAudioTalk/stopAudioTalk | PCM16/16k mono received; audible quality and talk still pending |
| Snapshot/record | IPCDevice.snapshot/startRecord/stopRecord | Qt local save exists; recording acceptance and robust lifecycle pending |
| Playback | HDPlaybackActivity; IPCDevice.queryRecordDaysByMonth/queryRecordTimeSliceByDay | P2P media plus cloud/device metadata; not implemented |
| Cry detection/comfort | CryDetectionActivity; AISettingsActivity.parseCriesAndComfort; DP250 | Payload schema/defaults need runtime evidence |
| Face covering | FaceDetectionActivity; parseFaceDetection; DP251 references | Payload schema/defaults need runtime evidence |
| Sleep | SleepModeActivity.writeSleepDp249; sleep timelines/APIs | DP249 plus cloud analytics |
| Soothing/music | HDSoothe DP248 music; CrySoothingActivity DP250 comfort/schedule | Device payload plus cloud music/config |
| Ambient/night light | AmbientLightSettingActivity.writeDp255WithMutation; DP132 night mode log | DP255 JSON and DP132 mapping need target readback |
| Volume/tracking/fence | sendVolumeDp; AutoTrackingBottomSheet; BTVirtualFenceActivity | Target schema and payloads pending |
| Privacy/alerts | checkPrivacyPeriod/parsePrivacyPeriods; NotificationSettingsActivity | Cloud configuration and notifications |

AISettingsActivity has syncMonitorConfigToServer and syncServerConfigToDevice: app parity includes cloud-dependent behavior. No generic safe restore-default operation is established. Back up current settings, resolve exact schemas and documented defaults, and preserve pairing. Do not replace missing AI integration with a cosmetic toggle.

### Expanded console and browser requirements

- Keep native HEVC for the desktop/NVR. Add an H264 browser path for browsers that cannot negotiate HEVC; preserve aspect ratio and measure decoded resolution.
- Expose camera SD/HD/UHD through native command 9. Native startup payload is two little-endian uint32 values (zero, clarity), with SDK values 2/4/8. Confirm actual 480p and 4K output; never upscale and label it native 4K.
- Provide asynchronous PTZ with bounded calls, visible errors, proper stop, inherited camera credentials and no popup terminals.
- Recreate the standalone Cybernetic Console Qt6 with a capability inventory covering Monai controls, AI features, and camera configuration. Use actual supported capabilities and disclose cloud dependencies. Save configuration before restoring documented settings defaults; preserve camera pairing and avoid accidental factory reset.
- Verify native decode, browser negotiation, physical controls, quality changes, recovery, and shutdown independently. Audio and service reboot acceptance remain pending.

## 1. Executive Summary & Objective

The objective of **Monai-RTC** is to provide a native, headless, 24/7 video bridge that intercepts or negotiates the live video feed (H.264/H.265) directly from the physical camera on the local network (`192.168.1.209`), repackages the stream, and serves it over RTSP via MediaMTX:
```
rtsp://127.0.0.1:8554/MonaiBabyCamera
```
This feeds the local desktop monitor (`MonaiConsole.exe`), Blue Iris, Home Assistant, and web browsers.

### Non-Negotiable Operational Constraints:
1. **Zero Emulators / Zero ADB Screen Recording:** No background Android emulator (BlueStacks, WSA) or ADB screen capture can be used for 24/7 production streaming.
2. **Monai OEM Cloud Continuity:** The camera **MUST NOT** be factory reset or re-paired to generic Tuya Smart. All proprietary Monai AI features (crying detection DP 250, face covering alerts DP 251, sleep analytics, lullaby DP 248) must remain intact on the user's mobile app.
3. **Native Windows / Go / Python Service:** Must execute autonomously as a lightweight background service.

The user explicitly authorized a temporary, isolated Android diagnostic instance on 2026-10-07 to inspect the official app's target RTC configuration. Its runtime tracing must keep secrets out of logs and repository files. Production acceptance still requires direct native camera media after the diagnostic instance is stopped.

---

## 2. Hardware Profile & Verified Cryptographic Assets

| Parameter | Value | Notes |
| :--- | :--- | :--- |
| **Local IP Address** | `192.168.1.209` | Static on subnet `192.168.1.0/24` |
| **Physical MAC Address** | `a0:ff:22:5a:f0:1e` | Wi-Fi SSID `Coruscant` |
| **Device ID (`devId` / `gwId`)**| `ebbf5f6d98fba329a5ia3j` | 22-char Tuya alphanumeric identifier |
| **Product Key (`productId`)** | `h3qx6b3ufcatrero` | Firmware SDK `6.2.13`, Tuya Protocol `3.5` |
| **UUID** | `apk14055429bdc6d9976` | Device hardware serial identity |
| **Hardware Encryption Key (`localKey`)** | Stored outside the repository | Extracted and verified; provision through the protected environment variable |
| **Signaling / DP Control Port**| `TCP 6668` | Authenticated LAN session active |
| **Broadcast Discovery Ports** | `UDP 6666, 6667, 7000` | Tuya LAN beacon discovery |

### Verified Hardware Test Proof:
`research/test_control_led.py` and `research/test_control_ptz.py` successfully establish Tuya 3.5 cryptographic handshakes with `192.168.1.209:6668` in Python, toggling the status LED (DP 104) and controlling pan/tilt motors in sub-50ms latency.

---

## 3. Why Generic Tuya Solutions (go2rtc / tuya-ipc-terminal) Fail

### The Tenant Isolation Barrier
Generic Tuya bridges connect to Tuya Smart's public cloud portal:
* Endpoint: `protect-us.ismartlife.me` (or `protect.ismartlife.me`)
* Default Tenant ID: `p1000000` (Generic Tuya Smart consumer platform)

When queried for `ebbf5f6d98fba329a5ia3j`, the Tuya Smart portal returns:
```json
{ "success": false, "errorMsg": "内部错误" }
```
**Root Cause:** Monai is a white-label OEM ecosystem operated by **DIWAND Pte. Ltd. / GrowingBaby** under OEM tenant **`p2301014`**. The device does not exist in the consumer Tuya Smart database.

### Monai OEM Infrastructure Identifiers (from Decompiled APK):
* **Tenant / Platform:** `p2301014` (GrowingBaby / DIWAND Pte. Ltd.)
* **AppKey:** `tnyyanc5s9a8xsgk39tr`
* **AppSecret:** Provision from a protected external secret store; do not keep it in the repository.
* **Cloud API Gateway:** `https://a1-us.iotbing.com/gw.json`
* **MQTT Broker:** `m1-us.iotbing.com:8883` / `mq.gw.tuyaus.com`
* **App Backend:** `https://api.growingbaby.ai`

---

## 4. Reverse-Engineered Video Architecture

In the decompiled Monai mobile app (`com.monaibaby.app`, classes `ThingSmartCameraP2P`, `IPCThingP2PCamera`, `IPCMqttServerManager`), the video pipeline functions via two distinct modes:

### Mode A: LAN Direct Streaming (Protocol 32 / `IPC_LAN_302`)
When the viewer and camera share the same local subnet (`192.168.1.x`):
1. The app connects to camera `192.168.1.209:6668` via TCP.
2. The app issues a **Tuya Protocol 3.5 Frame Type 32 (`0x20`)** request encrypted with `localKey` (`provisioned through MONAI_CAMERA_LOCAL_KEY`).
3. Payload contains the SDP Offer or P2P session ticket (`IPC_LAN_302` / `lan302Publish`).
4. The target responds with a Type 32 transport ACK (return code zero). Repeated live attempts have not received an answer or media from this TCP path; the ACK is not evidence of a negotiated stream.
5. This completely bypasses the internet and cloud servers for the video payload.

### Mode B: MQTT Signaling with Direct LAN Media (Optional; target answer unverified)
The 2026-10-07 user directive selects this signaling route even when viewer and camera share a LAN:
1. The client connects to Monai MQTT broker `m1-us.iotbing.com:8883` (or `m1.tuyaus.com`).
2. Publishes WebRTC Offer to topic `/av/moto/{motoId}/u/ebbf5f6d98fba329a5ia3j`.
3. Subscribes to `/av/u/{uid}`.
4. Answer and candidates are exchanged through MQTT; direct host-to-host ICE carries UDP media. The current adapter filters remote media candidates to the configured camera IPv4 and does not select cloud relays.

Current implementation: `rtsp lan-start --signaling mqtt --camera-ip 192.168.1.209 --device-id ebbf5f6d98fba329a5ia3j --p2p-skill 1603`, run from the project root containing `.tuya-data`. The default is MQTT; the legacy TCP path requires `--signaling lan`. The saved session obtains WSS MQTT credentials and the SDK adapter routes answers using its authenticated `LoginResult.Uid`, independently of the broker's web MSID. Live subscription checks granted that native UID and rejected the numeric Monai account ID. A supplied `MONAI_MOTO_ID` allows a bounded SDK-style offer without the denied web camera-config request. Both earlier MSID and later native-UID attempts connected, subscribed, and published but received no camera answer in 20 seconds. The target's current moto/configuration and native media password remain unresolved; a working broker connection or subscription is not camera acceptance.

Capture-backed framing correction: standard KCP headers use command byte 4. A 20-byte tag follows each segment, including concatenated segments. The receive path now verifies each segment before processing and tags each generated ACK when this mode is detected. Synthetic tests verify tamper rejection and reassembly; no captured camera video has been decrypted.

---

## 5. Historical implementation roadmap

The following roadmap records earlier investigation assumptions and is retained for provenance. Its timeout/H264/PCMU and pending-PTZ claims are superseded by the current authority above and [PROTOCOL_REFERENCE.md](PROTOCOL_REFERENCE.md). Do not use historical failures as current blockers.


The bridge codebase is located in `bridge/tuya-ipc-terminal`.

### Task 1: Adapt `pkg/tuya/api.go` for Monai OEM Tenant
- Update endpoints in `bridge/tuya-ipc-terminal/pkg/tuya/api.go` or add OEM tenant support:
  - Replace hardcoded `protect-us.ismartlife.me` with Monai OEM endpoints:
    - Host: `a1-us.iotbing.com` / `api.growingbaby.ai`
    - AppKey: `tnyyanc5s9a8xsgk39tr`
    - AppSecret: Provision from a protected external secret store; do not keep it in the repository.
    - Partner Identity: `p2301014`
  - Ensure MQTT broker connects to `m1-us.iotbing.com:8883` / `mq.gw.tuyaus.com`.

### Task 1: Implement LAN Protocol 32 Direct Streamer (`pkg/tuya/lan302.go`)
- Create a direct LAN streaming client that speaks Tuya Protocol 3.5 directly to `192.168.1.209:6668`:
  1. Negotiate a fresh protocol 3.5 session with commands `3` (start), `4` (nonce/HMAC response), and `5` (finish). These are Tuya session-key commands, not `0x18`–`0x1a`.
  2. After the 3/4/5 session exchange, command `10` (`DP_QUERY`) has been accepted live and returned device state. Command `16` (`DP_QUERY_NEW`) is a separate command and has previously ended in EOF. The current bridge primes with command 10, then sends command `32` (`IPC_LAN_302`) with a LAN offer. Regular commands such as `CONTROL_NEW` (`13`) and `IPC_LAN_302` (`32`) include the 15-byte `3.5` payload header; received payloads remove it before status/JSON parsing.
  3. Handle the Type 32 transport ACK, then the camera answer and trickle candidates on the same TCP connection. The offer must use values gathered for the device/session; do not copy the cloud MQTT envelope unchanged. The archived LAN-tagged offer uses `msg.token`, `msg.tcp_token`, `msg.log`, and header `sub_dev_id`; a cloud-style `udp_token` field is not evidenced in that LAN offer. A live status-0 ACK has not yet been followed by an answer.
  4. Bind the local media endpoint before sending the offer and place the selected interface address and port into the generated SDP. Receive and identify the camera's UDP media flow.
  5. Do not assume LAN media is RTP or clear H.264. Tuya IPC LAN implementations in this device family carry media over KCP with per-datagram encryption and authentication; confirm Monai's framing against a live Monai session before decoding NAL units.

**Evidence boundary:** protocol 3.5 commands `3`–`5` and command 10 have been exercised against the Monai camera. A command-16 `DP_QUERY_NEW` probe ends with EOF. Live Type 32 returns a status-0 transport ACK but no recognized answer or candidate; the latest attempt using the user-provided UID, P2P skill, and moto ID timed out with zero STUN datagrams. `OfferAndAwaitAnswer` now checks the initial ACK payload for inline answer/candidate events; its regression test and the full Go suite pass, but the live retry still times out. The supplied UID has not been independently matched to the Monai app login response. The target offer fields, selected media codec, KCP framing, and successful UDP video delivery still require live verification.

### Task 2: Receive and demux UDP video (`pkg/lanmedia`)
- Bind UDP before signaling, authenticate/decrypt KCP datagrams, reassemble KCP messages, decode the Tuya IMM RTP wrapper, and forward video RTP packets.
- The receiver parses H.264 single-NAL, STAP-A, and FU-A RTP payloads, checks SPS/PPS identifiers, logs the first parsed SPS/PPS, and reports RTP sequence gaps and NAL parse errors. These counters provide evidence after a live session; they do not prove zero raw UDP loss.
- The receive/decrypt framing is covered by local unit tests. Its KCP/IMM assumptions come from related Tuya IPC implementations and remain unconfirmed for live decryption until a target MQTT session succeeds.

### Task 3: Feed MediaMTX RTSP Server
- `pkg/lanmedia.RTPMediaBridge` joins the UDP receiver to the MediaMTX RTP publisher. `mediamtx.yml` maps the RTP source on `127.0.0.1:10000` to `rtsp://127.0.0.1:8554/MonaiBabyCamera`.
- MediaMTX v1.21.1 loaded an isolated configuration derived from this RTP path, accepted synthetic H.264 and PCMU RTP on the shared `udp+rtp` source port, returned RTSP `DESCRIBE` and video/audio `SETUP` plus `PLAY` with 200, and sent interleaved video and audio RTP to the test client. The test used alternate ports and stopped its temporary server. Synthetic transport does not prove camera decoding, live playback, or Monai audio codec compatibility.

### Historical implementation boundary (superseded)
- MQTT now connects the native conversation-0 AUTH/version/video-start sender to media reception. It requires `MONAI_CAMERA_PASSWORD` from the target `rtc.config` and the 16-byte device local key. Startup ACKs validate all per-segment authentication tags before changing sender state; retries and cancellation join workers before key cleanup. Native MQTT credentials can be supplied together through `MONAI_MQTT_BROKER_URL`, `MONAI_MQTT_CLIENT_ID`, `MONAI_MQTT_USERNAME`, `MONAI_MQTT_PASSWORD`, and the matching `MONAI_ACCOUNT_UID`; native mode uses `MONAI_MOTO_ID` and does not rewrite identities to a web account. The current saved generic session has not produced a target answer. This implementation is locally tested and not yet live-video proof.
- Legacy `rtsp lan-start --signaling lan` wires the Type 3.5 session directly to the LAN 302 offer/answer, local ICE host candidate, AES/KCP media receiver, and MediaMTX RTP publisher. It uses the account UID supplied through `--account-uid` or `MONAI_ACCOUNT_UID`, requires an explicit target-camera `--p2p-skill`, and reads the local key from `MONAI_CAMERA_LOCAL_KEY` (or a named environment variable); the key is not accepted as a process argument. The LAN offer includes the issue-requested `stream_type: 0`, fresh session/trace IDs, and optional `moto_id` / `sub_dev_id` values through `MONAI_MOTO_ID` and `MONAI_SUB_DEVICE_ID`. The archived LAN-tagged offer from a different device used empty values for those IDs and omitted `stream_type`; it does not confirm those details for this Monai camera. The bridge no longer substitutes `1635` from a related camera. Captured LAN `token`, `tcp_token`, and `log` JSON can be supplied through `MONAI_LAN_TOKEN_JSON`, `MONAI_LAN_TCP_TOKEN_JSON`, and `MONAI_LAN_LOG_JSON`; values are read from the environment and are not logged. The default local STUN token is serialized under the observed `msg.token` field. Cloud `P2PConfig.Ices` is not assumed to be equivalent to the LAN token. Heartbeats run every five seconds, and the runner retries failed sessions with bounded backoff. Do not treat unit tests or synthetic MediaMTX traffic as live-camera acceptance.
- The media receiver consumes separate KCP video and audio conversations and forwards both RTP streams to the single MediaMTX RTP source port, as required by the `udp+rtp` listener. The checked-in SDP declares H.264 video plus PCMU/PCMA audio on that shared port. The Monai camera's negotiated audio payload type and codec are still unknown; AAC requires matching live SDP/codec evidence before it can be declared.
- `deploy/windows` contains WinSW definitions and install/uninstall scripts, and `bridge/tuya-ipc-terminal/build_windows.ps1` builds the service executable. The service package has not been installed or exercised through Windows SCM/reboot. It expects the bridge executable, MediaMTX binary, WinSW binary, and machine environment variables `MONAI_ACCOUNT_UID`, `MONAI_CAMERA_LOCAL_KEY`, and the confirmed target `MONAI_CAMERA_P2P_SKILL` to be provisioned.
- The desktop console now launches the bridge's local DP 119 control command instead of using ADB taps, exposes FPS/resolution and OpenCV frame-read wait, reports `LIVE <height>P` from decoded frames, and can play the RTSP audio track with `ffplay`. These changes are local implementations only: physical PTZ, glass-to-glass latency, audio codec compatibility, and continuous playback still need camera acceptance.
- To locate a saved Tuya account UID, run `go run . auth list` from `bridge/tuya-ipc-terminal` and read `LoginResult.uid` under the matching account. An email address and local `userKey` (`region_email`) are not substitutes. The CLI targets generic Tuya; its UID is usable only if it is the same identity as the Monai app account. Otherwise use the Monai app account/login response's `result.uid`. Do not copy passwords, cookies, or tokens into the stream command. A user-provided UID is provisioned locally, but its source response has not yet been independently verified.
- A LAN-tagged offer capture from a different device has empty `moto_id` and `sub_dev_id`, no `stream_type`, and `msg.token` as an array of objects with string `urls`; it also contains `msg.tcp_token` and `msg.log`. Its `header.to` and `header.from` do not match this Monai device and account. Treat it as related-device evidence only. The builder retains the issue-requested `stream_type: 0` and supports environment overrides for target IDs and token JSON. The target `MONAI_LAN_TOKEN_JSON`, `MONAI_LAN_TCP_TOKEN_JSON`, `MONAI_LAN_LOG_JSON`, and `MONAI_SUB_DEVICE_ID` are currently absent from the Windows user environment; exact target presence/contents and answer exchange remain unverified. Do not store their raw values in tracked files. `lanmedia.ExtractSDPAESKey` accepts one attribute that decodes to a 16-byte AES key.
- A separate capture-based Tuya IPC analysis reports LAN offers using `m=application 9 imm 6001` and `a=rtpmap:6001 AES/KCP 330`, with AES/KCP media over a direct ICE host-candidate pair. That evidence is from a related camera, not this Monai unit. The independent raw-UDP receive path and RTP-shaped IMM parser remain unverified against Monai; validate packet framing on this camera before treating them as production-ready. The same analysis gives the 3.5 session key as GCM output bytes `[12:28]`; the Go derivation now uses that slice and has a regression vector.

### Task 4: Verification & Smoke Test
1. Start MediaMTX daemon:
   ```powershell
   mediamtx.exe mediamtx.yml
   ```
2. Start Monai-RTC bridge:
   ```powershell
   $env:MONAI_ACCOUNT_UID = "<account-uid>"
   $env:MONAI_CAMERA_LOCAL_KEY = "<camera-local-key>"
   ./tuya-ipc-terminal rtsp lan-start --camera-ip 192.168.1.209 --device-id <device-id>
   ```
3. Launch `MonaiConsole.exe` or test via ffplay:
   ```powershell
   ffplay -rtsp_transport tcp rtsp://127.0.0.1:8554/MonaiBabyCamera
   ```
4. Verify low latency (<250ms), stable 1080p rendering, and operational PTZ motor control.

---

## 6. Repository Layout

```
Monai-RTC/
├── README.md                          # Quickstart and overview
├── mediamtx.yml                       # MediaMTX RTSP relay configuration
├── config/
│   └── cameras.json                   # Verified camera profile and credentials
├── docs/
│   └── ARCHITECTURE_AND_TASK_SPEC.md  # This document
├── bridge/
│   └── tuya-ipc-terminal/             # Go WebRTC / RTSP bridge codebase
│       ├── cmd/                       # CLI commands (auth, cameras, rtsp)
│       └── pkg/                       # Protocol engines (tuya, webrtc, rtsp)
├── src/
│   └── monai_console.py               # Desktop Qt 6 Cybernetic HUD & PTZ console
└── research/                          # Verified Python protocol & DP diagnostic scripts
    ├── test_control_led.py            # Working Tuya 3.5 LED toggle
    ├── test_control_ptz.py            # Working Tuya 3.5 PTZ command sender
    ├── test_session.py                # Cloud token probe
    └── probe_camera.py                # LAN discovery inspector
```
