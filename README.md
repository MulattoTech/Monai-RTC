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

GitHub issues #1–#7 are closed as of 2026-10-07. Their live acceptance is still pending: the isolated LAN repair connects signaling and ICE, but authenticated camera video and RTSP playback have not yet been demonstrated. The table tracks that acceptance boundary.

| Issue | Task Title | Primary Component | Status |
| :---: | :--- | :--- | :---: |
| **[#1](https://github.com/MulattoTech/Monai-RTC/issues/1)** | **Task 1: Implement Tuya LAN Protocol 32 Handshake** | `bridge/pkg/tuya` | Signaling/ICE verified; media AUTH pending |
| **[#2](https://github.com/MulattoTech/Monai-RTC/issues/2)** | **Task 2: Ingest and Demux Incoming UDP H.264/H.265 NALUs** | `bridge/pkg/rtsp` | Live acceptance pending |
| **[#3](https://github.com/MulattoTech/Monai-RTC/issues/3)** | **Task 3: Feed Demuxed Video into MediaMTX Server (:8554)** | `bridge/pkg/rtsp` | Live acceptance pending |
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
Keep the camera profile free of local keys. Provision the local key through the protected `MONAI_CAMERA_LOCAL_KEY` environment variable.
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

Return to the repository root and run `./start_bridge.ps1` after provisioning the local session. MQTT is the default signaling path; media stays on the camera's LAN UDP host candidate. `MONAI_CAMERA_PASSWORD` is this camera's `rtc.config.password`, separate from the local key and account login password. Keep all credential values outside the repository and shell command history.
```powershell
foreach ($name in @('MONAI_ACCOUNT_UID', 'MONAI_CAMERA_LOCAL_KEY', 'MONAI_CAMERA_PASSWORD', 'MONAI_CAMERA_P2P_SKILL', 'MONAI_MOTO_ID')) {
    [Environment]::SetEnvironmentVariable($name, [Environment]::GetEnvironmentVariable($name, 'User'), 'Process')
}
Set-Location ../..
.\start_bridge.ps1
```

The saved `.tuya-data` session can supply web MQTT credentials; the native SDK signaling adapter uses its authenticated `LoginResult.Uid` for answer routing, independently of the broker's web MSID and the numeric Monai account ID. The installed session can subscribe to that native topic but has not obtained a camera answer. To use separately issued native Monai MQTT credentials, provision all of `MONAI_MQTT_BROKER_URL` (for example `ssl://m1-us.iotbing.com:8883`), `MONAI_MQTT_CLIENT_ID`, `MONAI_MQTT_USERNAME`, `MONAI_MQTT_PASSWORD`, and its `MONAI_ACCOUNT_UID`, plus the target `MONAI_MOTO_ID`. These must come from the same authorized session. Partial native configuration is rejected, and native identities are not rewritten into web identities. No TLS verification bypass is provided.

Both signaling modes now start native media with authenticated conversation-0 commands and handle individually authenticated KCP segments. Real camera password acceptance, decrypted frames, and RTSP playback remain unverified; a passing build or broker connection does not establish live video.

To verify the MediaMTX RTP ingest and RTSP playback transport independently of the camera, run this synthetic smoke test from the repository root:
```powershell
pwsh -NoProfile -File deploy/windows/tests/mediamtx_rtsp_smoke_test.ps1 -MediaMTXPath (Get-Command mediamtx.exe).Source
```
It starts an isolated temporary MediaMTX instance on loopback, sends synthetic H.264 and PCMU RTP to the same configured RTP source port, sets up both RTSP tracks, checks `DESCRIBE`/`SETUP`/`PLAY`, and removes its temporary files. A pass verifies transport wiring only; it does not verify camera signaling, decoded video, or the camera's audio codec mapping.

### Windows service package

The `deploy/windows` folder contains WinSW definitions and install/uninstall scripts. The service package still needs its media-password provisioning/preflight updated and live validation before installation. The bridge now requires `MONAI_CAMERA_PASSWORD` in addition to the account UID, local key and P2P skill; User environment variables are not sufficient for a service running under another account. No installed service or reboot behavior is claimed here. See the architecture document and current project state before deployment.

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
