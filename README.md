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

Every open task is tracked with dedicated specifications and non-binding suggestion guidelines:

| Issue | Task Title | Primary Component | Status |
| :---: | :--- | :--- | :---: |
| **[#1](https://github.com/MulattoTech/Monai-RTC/issues/1)** | **Task 1: Implement Tuya LAN Protocol 32 Handshake** | `bridge/pkg/tuya` | 🟢 OPEN |
| **[#2](https://github.com/MulattoTech/Monai-RTC/issues/2)** | **Task 2: Ingest and Demux Incoming UDP H.264/H.265 NALUs** | `bridge/pkg/rtsp` | 🟢 OPEN |
| **[#3](https://github.com/MulattoTech/Monai-RTC/issues/3)** | **Task 3: Feed Demuxed Video into MediaMTX Server (:8554)** | `bridge/pkg/rtsp` | 🟢 OPEN |
| **[#4](https://github.com/MulattoTech/Monai-RTC/issues/4)** | **Task 4: Autonomous Heartbeat & Self-Healing Watchdog** | `bridge/pkg/tuya` | 🟢 OPEN |
| **[#5](https://github.com/MulattoTech/Monai-RTC/issues/5)** | **Task 5: Intercept and Forward Audio Stream (G.711u/AAC)** | `bridge/pkg/utils`| 🟢 OPEN |
| **[#6](https://github.com/MulattoTech/Monai-RTC/issues/6)** | **Task 6: Verify Latency, PTZ Steering, and HUD Telemetry** | `src/monai_console`| 🟢 OPEN |
| **[#7](https://github.com/MulattoTech/Monai-RTC/issues/7)** | **Task 7: Package as Autonomous Windows Service / Daemon** | `deploy/service` | 🟢 OPEN |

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

PowerShell launch (set the Monai account UID from the matching Monai app session, and keep the camera key in the environment):
```powershell
$env:MONAI_ACCOUNT_UID = '<monai-account-uid>'
$env:MONAI_CAMERA_LOCAL_KEY = '<camera-local-key>'
$p2pSkill = [int](Read-Host 'Target camera P2P skill from Monai signaling')
.\tuya-ipc-terminal.exe rtsp lan-start --camera-ip 192.168.1.209 --device-id ebbf5f6d98fba329a5ia3j --p2p-skill $p2pSkill
```

To verify the MediaMTX RTP ingest and RTSP playback transport independently of the camera, run this synthetic smoke test from the repository root:
```powershell
pwsh -NoProfile -File deploy/windows/tests/mediamtx_rtsp_smoke_test.ps1 -MediaMTXPath (Get-Command mediamtx.exe).Source
```
It starts an isolated temporary MediaMTX instance on loopback, sends synthetic H.264 and PCMU RTP to the same configured RTP source port, sets up both RTSP tracks, checks `DESCRIBE`/`SETUP`/`PLAY`, and removes its temporary files. A pass verifies transport wiring only; it does not verify camera signaling, decoded video, or the camera's audio codec mapping.

### Windows service package

The `deploy/windows` folder contains WinSW service definitions and elevated install/uninstall scripts. Build the bridge with `bridge/tuya-ipc-terminal/build_windows.ps1`, place `mediamtx.exe` at the repository root, and place the WinSW x64 executable at `tools/WinSW-x64.exe`. Configure `MONAI_ACCOUNT_UID`, `MONAI_CAMERA_LOCAL_KEY`, and the confirmed positive `MONAI_CAMERA_P2P_SKILL` as machine environment variables before installing; the installer rejects a missing or invalid P2P skill. The service definition passes that value to `lan-start` and expands the account/key from the machine environment. Then run `deploy/windows/install_services.ps1` from elevated PowerShell. Logs roll under `logs/`. Installation and reboot behavior still require machine-level verification.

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
