# 🛰️ Monai-RTC Architecture & Agent Implementation Specification
**Target Device:** Monai Baby Smart Monitor (DIWAND Pte. Ltd. / GrowingBaby)  
**Hardware Platform:** Ingenic / Anyka Tuya IPC (Firmware SDK 6.2.13, Protocol 3.5)  
**Assigned Engineering Agents:** Codex, Luna, Sol, Astra, Antigravity

---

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
4. A status-0 transport ACK is followed by a separate SDP answer and trickle candidates. ICE connectivity checks select the direct UDP path; the camera is the controlling ICE peer.
5. The client must then send the authenticated media-start exchange over KCP conversation 0. A transport ACK or connected ICE pair alone does not establish a video stream.
6. The negotiated video payload uses the LAN path. Obtaining the camera's media authentication configuration may still require the paired Monai app.

### Mode B: Cloud MQTT WebRTC Dispatch (Fallback / Remote)
When off-LAN:
1. The client connects to Monai MQTT broker `m1-us.iotbing.com:8883` (or `m1.tuyaus.com`).
2. Publishes WebRTC Offer to topic `/av/moto/{motoId}/u/ebbf5f6d98fba329a5ia3j`.
3. Subscribes to `/av/u/{uid}`.
4. Camera sends SDP Answer; ICE candidate exchange begins over UDP STUN/TURN.

---

## 5. Implementation Roadmap for Codex / Luna / Sol / Astra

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
  2. After the 3/4/5 session exchange, command `10` (`DP_QUERY`) has been accepted live and returned device state. Command `16` (`DP_QUERY_NEW`) previously ended in EOF. The bridge primes with command 10, then sends command `32` (`IPC_LAN_302`) as bare JSON inside the authenticated 3.5 GCM frame. Command 32 must not have the 15-byte `3.5` plaintext prefix. Other commands such as `CONTROL_NEW` (`13`) retain their existing prefix rule.
  3. Handle the Type 32 transport ACK, inline or subsequent answer, and trickle candidates on the same TCP connection. The camera explicitly sends an empty candidate string to mark completion. The default locally served STUN URL under `msg.token` worked on this target; optional captured `tcp_token`/`log` were not required for the observed answer and ICE connection.
  4. Bind the route-local media socket before signaling. Advertise the AES-128 key as 32 hexadecimal characters and declare a BUNDLE group matching the application media mid. The target answered with `m=application 9 tuya 6001` and `AES/KCP`, supplied host/server-reflexive candidates, and connected when the bridge accepted ICE as the controlled peer. Using two controlling peers produced STUN role-conflict errors.
  5. Do not assume LAN media is RTP or clear H.264. Tuya IPC LAN implementations in this device family carry media over KCP with per-datagram encryption and authentication; confirm Monai's framing against a live Monai session before decoding NAL units.

**Evidence boundary (2026-10-07):** the isolated `codex/lan-wire-repair` implementation completed commands 3/4/5, command 10, a real target Type32 answer/candidate exchange, camera STUN binding requests, and a connected direct ICE pair (`192.168.1.243` to `192.168.1.209`). The previous answer timeout was corrected by wire/SDP changes, using the user-provided account UID, skill, moto ID and local key. No application media arrived before a media-start exchange was implemented. The target `rtc.config.password` remains unavailable locally, so media AUTH, authenticated video, codec/framing, and RTSP playback remain unverified. MediaMTX has not established the camera stream. Changes remain in the isolated checkout until integrated.

### Task 2: Receive and demux UDP video (`pkg/lanmedia`)
- Bind UDP before signaling, authenticate/decrypt KCP datagrams, reassemble KCP messages, decode the Tuya IMM RTP wrapper, and forward video RTP packets.
- The receiver parses H.264 single-NAL, STAP-A, and FU-A RTP payloads, checks SPS/PPS identifiers, logs the first parsed SPS/PPS, and reports RTP sequence gaps and NAL parse errors. These counters provide evidence after a live session; they do not prove zero raw UDP loss.
- The receive/decrypt framing is covered by local unit tests. Its KCP/IMM assumptions come from related Tuya IPC implementations and remain unconfirmed against Monai media packets despite the successful signaling/ICE exchange.
- Startup support sends AUTH, version and three native open-stream PDUs on conversation 0, separately from control conversation `0x010000f3`. It authenticates cumulative/selective KCP ACKs before pruning retries, acknowledges camera control PUSHes including already delivered duplicates, and closes idle ICE reads on cancellation. These behaviors pass synthetic tests; a KCP ACK is not evidence that camera AUTH succeeded.
- The media AUTH derivation and startup constants follow the related-camera [native protocol implementation](https://github.com/eisbaw/babymonitor-client/blob/61439ccdb7328ddd7d8183ed981d073d777988e8/babymonitor/babymonitor-core/src/stream/media/control.rs). The `admin` wire password is lowercase MD5 of `rtc.config.password + "||" + localKey`. This derivation has not yet been validated on the Monai target. Do not substitute an account login password or another camera's credential.

### Task 3: Feed MediaMTX RTSP Server
- `pkg/lanmedia.RTPMediaBridge` joins the UDP receiver to the MediaMTX RTP publisher. `mediamtx.yml` maps the RTP source on `127.0.0.1:10000` to `rtsp://127.0.0.1:8554/MonaiBabyCamera`.
- MediaMTX v1.21.1 loaded an isolated configuration derived from this RTP path, accepted synthetic H.264 and PCMU RTP on the shared `udp+rtp` source port, returned RTSP `DESCRIBE` and video/audio `SETUP` plus `PLAY` with 200, and sent interleaved video and audio RTP to the test client. The test used alternate ports and stopped its temporary server. Synthetic transport does not prove camera decoding, live playback, or Monai audio codec compatibility.

### Current implementation boundary
- The isolated bridge now requires `MONAI_CAMERA_PASSWORD` (or the environment variable named by `--camera-password-env`) for the media-start exchange. The value must come from this target's `rtc.config.password` and must stay out of Git, logs and process arguments. User environment variables need to be loaded into the current shell; Windows services will also need the variable provisioned in their service environment before installation.
- `rtsp lan-start` now wires the Type 3.5 session directly to the LAN 302 offer/answer, local ICE host candidate, AES/KCP media receiver, and MediaMTX RTP publisher. It uses the account UID supplied through `--account-uid` or `MONAI_ACCOUNT_UID`, requires an explicit target-camera `--p2p-skill`, and reads the local key from `MONAI_CAMERA_LOCAL_KEY` (or a named environment variable); the key is not accepted as a process argument. The LAN offer includes the issue-requested `stream_type: 0`, fresh session/trace IDs, and optional `moto_id` / `sub_dev_id` values through `MONAI_MOTO_ID` and `MONAI_SUB_DEVICE_ID`. The archived LAN-tagged offer from a different device used empty values for those IDs and omitted `stream_type`; it does not confirm those details for this Monai camera. The bridge no longer substitutes `1635` from a related camera. Captured LAN `token`, `tcp_token`, and `log` JSON can be supplied through `MONAI_LAN_TOKEN_JSON`, `MONAI_LAN_TCP_TOKEN_JSON`, and `MONAI_LAN_LOG_JSON`; values are read from the environment and are not logged. The default local STUN token is serialized under the observed `msg.token` field. Cloud `P2PConfig.Ices` is not assumed to be equivalent to the LAN token. Heartbeats run every five seconds, and the runner retries failed sessions with bounded backoff. Do not treat unit tests or synthetic MediaMTX traffic as live-camera acceptance.
- The media receiver consumes separate KCP video and audio conversations and forwards both RTP streams to the single MediaMTX RTP source port, as required by the `udp+rtp` listener. The checked-in SDP declares H.264 video plus PCMU/PCMA audio on that shared port. The Monai camera's negotiated audio payload type and codec are still unknown; AAC requires matching live SDP/codec evidence before it can be declared.
- `deploy/windows` contains WinSW definitions and install/uninstall scripts, and `bridge/tuya-ipc-terminal/build_windows.ps1` builds the service executable. The service package has not been installed or exercised through Windows SCM/reboot. It expects the bridge executable, MediaMTX binary, WinSW binary, and machine environment variables `MONAI_ACCOUNT_UID`, `MONAI_CAMERA_LOCAL_KEY`, and the confirmed target `MONAI_CAMERA_P2P_SKILL` to be provisioned.
- The desktop console now launches the bridge's local DP 119 control command instead of using ADB taps, exposes FPS/resolution and OpenCV frame-read wait, reports `LIVE <height>P` from decoded frames, and can play the RTSP audio track with `ffplay`. These changes are local implementations only: physical PTZ, glass-to-glass latency, audio codec compatibility, and continuous playback still need camera acceptance.
- To locate a saved Tuya account UID, run `go run . auth list` from `bridge/tuya-ipc-terminal` and read `LoginResult.uid` under the matching account. An email address and local `userKey` (`region_email`) are not substitutes. The CLI targets generic Tuya; its UID is usable only if it is the same identity as the Monai app account. Otherwise use the Monai app account/login response's `result.uid`. Do not copy passwords, cookies, or tokens into the stream command.
- An archived offer from a different device remains useful for envelope structure only. The Monai target now answers the locally generated offer with the supplied UID, skill, moto ID and default local STUN token; no archived session credential is reused. `lanmedia.ExtractSDPAESKey` accepts one attribute that decodes to a 16-byte AES key, while generated offers use the native 32-character hexadecimal representation.
- A separate capture-based Tuya IPC analysis reports LAN offers using `m=application 9 imm 6001` and `a=rtpmap:6001 AES/KCP 330`, with AES/KCP media over a direct ICE host-candidate pair. That evidence is from a related camera, not this Monai unit. The independent raw-UDP receive path and RTP-shaped IMM parser remain unverified against Monai; validate packet framing on this camera before treating them as production-ready. The same analysis gives the 3.5 session key as GCM output bytes `[12:28]`; the Go derivation now uses that slice and has a regression vector.

### Task 4: Verification & Smoke Test
1. Start MediaMTX daemon:
   ```powershell
   mediamtx.exe mediamtx.yml
   ```
2. Start Monai-RTC bridge:
   ```powershell
   foreach ($name in @('MONAI_ACCOUNT_UID', 'MONAI_CAMERA_LOCAL_KEY', 'MONAI_CAMERA_PASSWORD', 'MONAI_CAMERA_P2P_SKILL', 'MONAI_MOTO_ID')) {
       [Environment]::SetEnvironmentVariable($name, [Environment]::GetEnvironmentVariable($name, 'User'), 'Process')
   }
   # MONAI_CAMERA_PASSWORD must first be obtained from this camera's rtc.config.
   ./tuya-ipc-terminal rtsp lan-start --camera-ip 192.168.1.209 --device-id <device-id> --p2p-skill $env:MONAI_CAMERA_P2P_SKILL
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
