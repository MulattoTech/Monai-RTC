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
| **Hardware Encryption Key (`localKey`)** | `HsXb.EZD^X?^cCJe` | **Extracted & Verified** 16 ASCII chars |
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
* **AppSecret:** `jhr4qdhtde9uffunddvj7r5qdhxwcr9h`
* **Cloud API Gateway:** `https://a1-us.iotbing.com/gw.json`
* **MQTT Broker:** `m1-us.iotbing.com:8883` / `mq.gw.tuyaus.com`
* **App Backend:** `https://api.growingbaby.ai`

---

## 4. Reverse-Engineered Video Architecture

In the decompiled Monai mobile app (`com.monaibaby.app`, classes `ThingSmartCameraP2P`, `IPCThingP2PCamera`, `IPCMqttServerManager`), the video pipeline functions via two distinct modes:

### Mode A: LAN Direct Streaming (Protocol 32 / `IPC_LAN_302`)
When the viewer and camera share the same local subnet (`192.168.1.x`):
1. The app connects to camera `192.168.1.209:6668` via TCP.
2. The app issues a **Tuya Protocol 3.5 Frame Type 32 (`0x20`)** request encrypted with `localKey` (`HsXb.EZD^X?^cCJe`).
3. Payload contains the SDP Offer or P2P session ticket (`IPC_LAN_302` / `lan302Publish`).
4. Camera responds with Type 32 Frame (Return Code `0` = SUCCESS) and begins streaming video packets via UDP directly to the client's IP!
5. This completely bypasses the internet and cloud servers for the video payload.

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
    - AppSecret: `jhr4qdhtde9uffunddvj7r5qdhxwcr9h`
    - Partner Identity: `p2301014`
  - Ensure MQTT broker connects to `m1-us.iotbing.com:8883` / `mq.gw.tuyaus.com`.

### Task 2: Implement LAN Protocol 32 Direct Streamer (`lanCamera.go`)
- Create a direct LAN streaming client that speaks Tuya Protocol 3.5 directly to `192.168.1.209:6668`:
  1. Perform session key negotiation (Types `0x18`, `0x19`, `0x1a` using `localKey`).
  2. Send Frame Type `32` (`0x20`) with stream request (HD = streamType 0, SD = streamType 1).
  3. Listen on local UDP port (or read RTP/KCP packets sent by camera).
  4. Demux incoming H.264 NAL units (extract SPS `0x67`, PPS `0x68`, IDR `0x65`, non-IDR `0x61`).

### Task 3: Feed MediaMTX RTSP Server
- In `pkg/rtsp/forwarder.go` / `bridge.go`:
  - Forward the demuxed H.264 video track to MediaMTX at `rtsp://127.0.0.1:8554/MonaiBabyCamera`.
  - Maintain keep-alive ping intervals (every 5–10 seconds) on TCP 6668 to keep the camera session active.

### Task 4: Verification & Smoke Test
1. Start MediaMTX daemon:
   ```powershell
   mediamtx.exe mediamtx.yml
   ```
2. Start Monai-RTC bridge:
   ```powershell
   ./tuya-ipc-terminal rtsp start -p 8554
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
