# 🛸 Monai Baby Monitor (Tuya IPC) — Network-Direct Streaming & Master Control

Liberating the **Monai Smart Baby Monitor** (`ebf350448d6bc7a396g0e8`, Tuya Product ID `h3qx6b3ufcatrero`) from proprietary cloud and Android emulator lock-in into an open, native streaming command center for **Blue Iris**, **WebRTC/Home Portal**, and **Windows Desktop (Qt 6)**.

---

## 📑 Repository Structure

```
BabyCam/
├── docs/
│   └── MONAI_SYSTEM_HANDOFF_AND_REPLICATION_SPEC.md   # The complete 360° technical spec & handoff guide
├── src/
│   ├── monai_console.py                               # Native Qt 6 (PySide6) Command Center source
│   └── MonaiConsole.spec                              # PyInstaller spec for standalone binary
├── bridge/
│   └── tuya-ipc-terminal/                             # Go source code for Pion WebRTC/RTSP streamer
├── research/
│   ├── test_video_decrypt.py                          # KCP push packet parser & AES-128 decryptor
│   ├── test_decrypt.py                                # AES key search and validation tool
│   ├── parse_keys.py                                  # Live session key regex extractor
│   ├── scan_active_key.py                             # Live memory scanner for active session keys
│   ├── test_tuya_login.py                             # Tuya web portal login harness
│   └── test_qctoken.py                                # QR code login poller
├── captures/
│   └── monai_ptz_capture.pcapng                        # Wireshark trace of live LAN KCP packets
├── mediamtx.yml                                       # MediaMTX RTSP/WebRTC server configuration
├── requirements.txt                                   # Python dependencies
└── README.md
```

---

## ⚡ Quick Start (Checkout & Run)

### 1. Prerequisites
- **Python 3.11+**
- **MediaMTX** (for RTSP/WebRTC rebroadcasting)

### 2. Setup Environment
```powershell
git clone https://github.com/MulattoTech/BabyCam.git
cd BabyCam
python -m venv venv
.\venv\Scripts\Activate.ps1
pip install -r requirements.txt
```

### 3. Run the Native Desktop Command Center
```powershell
python src/monai_console.py
```

### 4. Build Standalone Executable (`MonaiConsole.exe`)
```powershell
pyinstaller --noconsole --onefile --name "MonaiConsole" src/monai_console.py
```
*(Pre-compiled binaries are also available under [GitHub Releases](../../releases))*

---

## 📡 Hardware & Protocol Architecture

| Parameter | Value | Details |
| :--- | :--- | :--- |
| **Camera LAN IP** | `192.168.1.209` | Static/DHCP Reserved |
| **P2P UDP Socket** | `UDP 48117` | Hardware media socket |
| **Device ID** | `ebf350448d6bc7a396g0e8` | Tuya UUID |
| **Product ID** | `h3qx6b3ufcatrero` | Standard Tuya IPC 2K/3K PTZ board |
| **Firmware SDK** | `6.2.13` (Tuya IPC SDK) | Embedded Linux SoC |
| **Transport Protocol**| **Tuya P2P Type 4 (KCP over UDP)** | 24-byte little-endian KCP headers |

### Channel Multiplexing
- **`conv = 0`**: Bidirectional Control Plane (PTZ, night vision, resolution toggle).
- **`conv = 1`**: Video stream (AES-128 encrypted H.264/H.265 NAL units, 16-byte aligned).
- **`conv = 2`**: Audio stream (PCM / G.711u / AAC).

---

## 🎯 The Three Implementation Paths

For full details, read [docs/MONAI_SYSTEM_HANDOFF_AND_REPLICATION_SPEC.md](docs/MONAI_SYSTEM_HANDOFF_AND_REPLICATION_SPEC.md).

1. **Path A: Official Tuya Smart Re-Pairing (Recommended - Cleanest & Permanent)**
   - Reset camera (hold 5s) and pair with free **Tuya Smart** app.
   - Enables official web auth via `protect-us.ismartlife.me`.
   - `go2rtc` natively ingests `tuya://protect-us.ismartlife.me?device_id=...` with auto-renewing tokens.
   - Streams 24/7 into Blue Iris, MediaMTX, and Desktop Console with zero hacks.

2. **Path B: MicroSD Firmware / Overlay Hack (Power-User & Offline)**
   - Insert FAT32 MicroSD card with `initrun.sh` / `factory.bin` (or flash **Thingino / OpenIPC**).
   - Unlocks unencrypted LAN RTSP (`rtsp://192.168.1.209:554/live/ch0`).
   - Built-in on-camera Web UI for sub-millimeter PTZ stepping, custom lux night vision thresholds, and stealth IR LED dimming.

3. **Path C: In-Memory KCP Decryptor**
   - Software UDP listener in Python/Go using dumped session keys (`XqAOkH7MahXVyYtw`).
   - Demuxes KCP packets on port 48117 directly into MediaMTX.

---

## 🛠️ Infrastructure Services

- **MediaMTX RTSP Stream:** `rtsp://MulattoTechBox:8554/MonaiBabyCamera`
- **WebRTC WHEP Gateway:** `http://MulattoTechBox:9889/MonaiBabyCamera/whep`
- **Home Web Portal:** `http://MulattoTechBox/camera.html`
- **Go2RTC Stream Manager:** `http://localhost:1984`
