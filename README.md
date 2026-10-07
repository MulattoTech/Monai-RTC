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
Ensure `config/cameras.json` contains your verified camera parameters:
```json
{
  "cameras": [
    {
      "deviceId": "ebbf5f6d98fba329a5ia3j",
      "deviceName": "MonaiBabyCamera",
      "ip": "192.168.1.209",
      "localKey": "HsXb.EZD^X?^cCJe",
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
./tuya-ipc-terminal.exe rtsp start
```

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