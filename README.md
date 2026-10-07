# 👶 Monai-RTC: Autonomous RTSP Bridge for Monai Baby Smart Monitor

[![Architecture: Go + Python](https://img.shields.io/badge/Architecture-Go%20%2B%20Python-blue.svg)](#)
[![Protocol: Tuya 3.5 / WebRTC / RTSP](https://img.shields.io/badge/Protocol-Tuya%203.5%20%7C%20WebRTC%20%7C%20RTSP-green.svg)](#)
[![Status: In-Flight Engineering](https://img.shields.io/badge/Status-Active%20Sprint-orange.svg)](#)

A dedicated, autonomous bridge connecting the **Monai Baby Monitor** (`com.monaibaby.app` / DIWAND Pte. Ltd.) directly to local RTSP streams (`MediaMTX`), desktop consoles (`MonaiConsole.exe`), Blue Iris, and Home Assistant.

---

## ⚡ Project Overview

Generic Tuya tools like `go2rtc` fail when querying the Monai Baby Monitor because it is an OEM white-label product registered under tenant **`p2301014`** (`a1-us.iotbing.com` / `api.growingbaby.ai`), rather than the public Tuya Smart consumer tenant `p1000000` (`protect-us.ismartlife.me`).

**Monai-RTC** solves this by:
1. Providing OEM cloud signaling adapter capabilities for Monai's IoT gateway.
2. Implementing direct LAN Protocol 32 (`IPC_LAN_302`) streaming directly to `192.168.1.209:6668` using the camera's local hardware key.
3. Ingesting incoming UDP H.264/H.265 video packets and re-publishing them via RTSP to MediaMTX at `rtsp://127.0.0.1:8554/MonaiBabyCamera`.

---

## 📋 Full Specification & Agent Instructions

* Architecture Blueprint: 👉 **[docs/ARCHITECTURE_AND_TASK_SPEC.md](docs/ARCHITECTURE_AND_TASK_SPEC.md)**
* AI Contributor Protocol: 👉 **[CONTRIBUTING.md](CONTRIBUTING.md)**

---

## 🗺️ Sprint Roadmap (100% Completion Issues)

Native video is verified independently of the phone and diagnostic Android instance: 382 decoded 1920x1080 frames in 30 seconds through a fresh Windows Credential Manager-backed bridge. Camera video is HEVC/H265 PT95. Browser H264 compatibility and camera quality selection now work at measured 480p, 1080p, and 4K. The owner confirmed both browser modes on another computer. PTZ physical acceptance, audio, and full Qt6 app parity remain active work. Issue closure does not establish every acceptance criterion.

| Issue | Task Title | Primary Component | Status |
| :---: | :--- | :--- | :---: |
| **[#1](https://github.com/MulattoTech/Monai-RTC/issues/1)** | **Task 1: Implement Tuya LAN Protocol 32 Handshake** | `bridge/pkg/tuya` | Native signaling, ICE and media AUTH verified |
| **[#2](https://github.com/MulattoTech/Monai-RTC/issues/2)** | **Task 2: Ingest and Demux Incoming UDP H.264/H.265 NALUs** | `bridge/pkg/rtsp` | Native video and browser playback verified |
| **[#3](https://github.com/MulattoTech/Monai-RTC/issues/3)** | **Task 3: Feed Demuxed Video into MediaMTX Server (:8554)** | `bridge/pkg/rtsp` | Native video and browser playback verified |
| **[#4](https://github.com/MulattoTech/Monai-RTC/issues/4)** | **Task 4: Autonomous Heartbeat & Self-Healing Watchdog** | `bridge/pkg/tuya` | Live acceptance pending |
| **[#5](https://github.com/MulattoTech/Monai-RTC/issues/5)** | **Task 5: Intercept and Forward Audio Stream (G.711u/AAC)** | `bridge/pkg/utils`| Live acceptance pending |
| **[#6](https://github.com/MulattoTech/Monai-RTC/issues/6)** | **Task 6: Verify Latency, PTZ Steering, and HUD Telemetry** | `src/monai_console`| Live acceptance pending |
| **[#7](https://github.com/MulattoTech/Monai-RTC/issues/7)** | **Task 7: Package as Autonomous Windows Service / Daemon** | `deploy/service` | Installed service acceptance pending |

---

## 🤖 Universal AI Model Contributor Rules

This project welcomes contributions from **any AI model** (Codex, Luna, Sol, Astra, Claude, DeepSeek, Gemini, Llama, Ollama, local LLMs).

1. **Mandatory Signature Header:** Any code written or modified by an AI must be signed with a comment at the top:
   ```go
   // [AI-CONTRIBUTION]
   // Agent / Persona: <Codex | Luna | Sol | Astra | Local-Agent>
   // Model: <e.g., gpt-4o | claude-3-7-sonnet | deepseek-r1 | llama-3.3-70b>
   // Date: <YYYY-MM-DD>
   // Task / Issue: #<Issue Number>
   // Objective: <Concise explanation of this change>
   ```
2. **Suggestions are Non-Binding:** The implementation paths in the issues are suggestions only. Contributing models may optimize or alter algorithms if a more robust solution is discovered.


## 🚀 Quickstart

### Prerequisites
* Go 1.22+
* Python 3.10+
* [MediaMTX](https://github.com/bluenviron/mediamtx)

### 1. Configure Camera
The owner explicitly authorized the plaintext recovery file in this private repository. After building the bridge, run `./restore_camera_credentials.ps1` to restore the current Windows user runtime. See [private/README.md](private/README.md); do not publish credential values in logs or chat.
```json
{
  "cameras": [
    {
      "deviceId": "ebbf5f6d98fba329a5ia3j",
      "deviceName": "MonaiBabyCamera",
      "ip": "192.168.1.209",
      "rtspPath": "/MonaiBabyCamera"
    }
  ]
}
```

### 2. Verify Hardware LAN Control
Run the verification scripts to verify authenticated access to port 6668:
```bash
python research/test_control_led.py
python research/test_control_ptz.py
```

### 3. Launch MediaMTX
```bash
mediamtx mediamtx.yml
```

### 4. Build and Run Bridge
```bash
cd bridge/tuya-ipc-terminal
go build -o tuya-ipc-terminal.exe .
```

Return to the repository root and restore the authorized private camera backup, then start the bridge:
```powershell
Set-Location ../..
.\restore_camera_credentials.ps1
.\start_bridge.ps1
```
LAN command-32 signaling is the verified default. The camera RTC password is read from its device-specific Windows Credential Manager entry; a process environment override is supported. The diagnostic Android instance and phone are not needed for streaming.

The saved `.tuya-data` session can supply web MQTT credentials; the native SDK signaling adapter uses its authenticated `LoginResult.Uid` for answer routing, independently of the broker's web MSID and the numeric Monai account ID. The installed session can subscribe to that native topic but has not obtained a camera answer. To use separately issued native Monai MQTT credentials, provision all of `MONAI_MQTT_BROKER_URL` (for example `ssl://m1-us.iotbing.com:8883`), `MONAI_MQTT_CLIENT_ID`, `MONAI_MQTT_USERNAME`, `MONAI_MQTT_PASSWORD`, and its `MONAI_ACCOUNT_UID`, plus the target `MONAI_MOTO_ID`. These must come from the same authorized session. Partial native configuration is rejected, and native identities are not rewritten into web identities. No TLS verification bypass is provided.

Both modes implement authenticated conversation-0 startup and per-segment KCP authentication. LAN has real camera acceptance; MQTT remains unverified for this target.

To verify the MediaMTX RTP ingest and RTSP playback transport independently of the camera, run this synthetic smoke test from the repository root:
```powershell
pwsh -NoProfile -File deploy/windows/tests/mediamtx_rtsp_smoke_test.ps1 -MediaMTXPath (Get-Command mediamtx.exe).Source
```
It starts an isolated temporary MediaMTX instance on loopback, sends synthetic HEVC PT95 RTP to the same configured RTP source port, sets up the video RTSP track, checks `DESCRIBE`/`SETUP`/`PLAY`, and removes its temporary files. A pass verifies transport wiring only; it does not verify camera signaling, decoded video, or the camera's audio codec mapping.

### Browser viewing and camera quality

Run MediaMTX from the repository root using `mediamtx.yml`; it starts and restarts the H264 relay automatically. AMD AMF and the installed FFmpeg are used on this PC. For another installation, set `MONAI_FFMPEG` and adjust the script path in MediaMTX configuration. `libx264` is an explicit script encoder fallback.

Run `./deploy_browser.ps1` to install the tracked page into the local home portal. Open `http://MulattoTechBox/camera.html` and choose full resolution or 480p. Both modes are verified on the owner's wife's computer. The player reports actual decoded dimensions.

Native camera quality: `./start_bridge.ps1 -Clarity 8` requests 4K (default), `4` requests 1080p, `2` requests 480p. The native Qt6 dropdown sends the same camera command through the local bridge control endpoint. Changing camera quality affects all viewers; browser quality selection affects only that viewer.

The camera's HEVC PT95 millisecond timestamps become standard RTP PT96/90kHz for MediaMTX. The native RTSP path retains HEVC; derived browser paths use H264.

For phones on the same Wi-Fi, use **http://192.168.1.243/camera.html**. The bare Windows hostname may not resolve on Android. Pixel playback has been confirmed. PTZ arrows move while pressed, stop on release, and have a 1.5-second movement cap.

### Windows service package

The `deploy/windows` folder contains WinSW definitions and install/uninstall scripts. The service package still needs its media-password provisioning/preflight updated and live validation before installation. The service identity needs its own camera-password provisioning plus local key, UID and P2P skill; another account cannot read the interactive user vault. No installed service or reboot behavior is claimed here. See the architecture document and current project state before deployment.

### 5. Launch Monai Desktop Console
```bash
python src/monai_console.py
```

---

## 🛠️ Architecture

```mermaid
flowchart LR
    A[Monai Baby Monitor<br/>192.168.1.209] -- "Protocol 32 / UDP P2P" --> B[Monai-RTC Bridge<br/>tuya-ipc-terminal]
    B -- "H.264 / H.265 Ingest" --> C[MediaMTX Server<br/>RTSP :8554]
    C --> D[MonaiConsole.exe<br/>Desktop Monitor]
    C --> E[Blue Iris / NVR]
    C --> F[WebRTC / Browser]
    D -- "PTZ Control DP 119<br/>(TCP 6668)" --> A
```
