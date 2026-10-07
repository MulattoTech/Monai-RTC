import subprocess
import json

ISSUES = [
    {
        "title": "Task 1: Implement Tuya LAN Protocol 32 (IPC_LAN_302) Handshake",
        "body": """### 🎯 Objective
Establish an authenticated local signaling session directly with the camera (`192.168.1.209:6668`) and issue the **Tuya Protocol 3.5 Frame Type 32 (`0x20` / `IPC_LAN_302`)** request to trigger direct local P2P video streaming.

---

### 📋 Target Profile
* **Target Device IP:** `192.168.1.209` (TCP Port 6668)
* **Device ID (`gwId`):** `ebbf5f6d98fba329a5ia3j`
* **Local Key (`localKey`):** `<MONAI_CAMERA_LOCAL_KEY>`
* **Protocol Version:** `3.5` (AES-128-GCM)

---

### 💡 Suggested Implementation Path (Suggestion Only)
> *Note: This implementation path is provided as a non-binding suggestion. Contributing AI models and developers are empowered to adjust the structure or logic if a more reliable or performant implementation is identified.*

1. **Session Key Negotiation:**
   * Modern Tuya 3.5 requires a 3-step handshake:
     * Frame Type `0x18` (SESS_KEY_NEG_START) with 16 random client bytes.
     * Receive Frame Type `0x19` with device random bytes and HMAC.
     * Send Frame Type `0x1a` (SESS_KEY_NEG_FINISH) and compute the dynamic session key using HKDF / AES-128.
   * *Alternative:* If camera accepts direct `localKey` pre-shared encryption on Type 32 (as observed in app logcat `SendByte2`), encrypt directly using AES-128-GCM with `localKey`.
2. **Construct Type 32 Frame:**
   * Frame header: Prefix `0x000055AA`, sequence number, frame type `0x00000020`, return code `0x00000000`.
   * JSON Payload:
     ```json
     {
       "mode": "webrtc",
       "stream_type": 0,
       "auth": "",
       "datachannel_enable": false
     }
     ```
   * Read response: Return code `0` indicates success; camera will allocate UDP streaming ports.

---

### 🤖 Mandatory AI Contributor Rule
Any AI model (Codex, Luna, Sol, Astra, Claude, DeepSeek, Local LLM) writing code for this issue **MUST** include the attribution comment header in the code:
```go
// [AI-CONTRIBUTION]
// Agent / Persona: <Codex | Luna | Sol | Astra | Local-Agent>
// Model: <e.g., gpt-4o | claude-3-7-sonnet | deepseek-r1 | llama-3.3-70b>
// Date: <YYYY-MM-DD>
// Task / Issue: #1
// Objective: Implement Tuya LAN Protocol 32 handshake
```

---

### ✅ Acceptance Criteria
* Script/binary connects to `192.168.1.209:6668`.
* Type 32 packet is dispatched and acknowledged with status 0.
* Camera begins transmitting UDP packets.
"""
    },
    {
        "title": "Task 2: Ingest and Demux Incoming UDP H.264 / H.265 NAL Units",
        "body": """### 🎯 Objective
Listen for incoming UDP media packets from the camera, extract video payloads, and demux them into clean H.264 / H.265 Annex-B NAL units (SPS, PPS, IDR keyframes, P-frames).

---

### 📋 Target Profile
* **Transport:** UDP (Dynamic port or camera default ~48117 / 50081)
* **Video Encoding:** H.264 (AVC) or H.265 (HEVC) 1080p @ 15–20 FPS
* **Packet Framing:** Tuya KCP / RTP framing

---

### 💡 Suggested Implementation Path (Suggestion Only)
> *Note: This implementation path is provided as a non-binding suggestion. Contributing AI models and developers are free to use any robust packet parsing technique.*

1. **UDP Socket Listener:**
   * Bind a UDP listener socket on `0.0.0.0` across the target port negotiated during the Type 32 handshake.
2. **Packet Demuxing:**
   * Inspect header bytes of incoming datagrams:
     * Check if packets contain RTP headers (`0x80`, sequence number, timestamp, SSRC).
     * If Tuya KCP wrapper is present, peel the 24-byte KCP header.
   * Identify Annex-B NAL start codes (`00 00 00 01` or `00 00 01`).
   * Verify NAL types:
     * `0x67` (SPS), `0x68` (PPS), `0x65` (IDR Slice), `0x61` (Non-IDR Slice).
3. **Buffer Management:**
   * Maintain a small ring buffer or channel to pass verified NAL frames to the RTSP publisher without memory leaks.

---

### 🤖 Mandatory AI Contributor Rule
Any AI model writing code for this issue **MUST** include the attribution comment header in the code:
```go
// [AI-CONTRIBUTION]
// Agent / Persona: <Codex | Luna | Sol | Astra | Local-Agent>
// Model: <e.g., gpt-4o | claude-3-7-sonnet | deepseek-r1 | llama-3.3-70b>
// Date: <YYYY-MM-DD>
// Task / Issue: #2
// Objective: Demux UDP media packets into H.264 NALUs
```

---

### ✅ Acceptance Criteria
* Raw UDP frames are captured without dropped packets.
* Valid SPS/PPS sequence headers are parsed and logged.
* Clean H.264 NAL stream is ready for RTSP ingestion.
"""
    },
    {
        "title": "Task 3: Feed Demuxed Video into MediaMTX Server (RTSP :8554)",
        "body": """### 🎯 Objective
Package the demuxed H.264 NAL units into an active RTSP stream published directly to MediaMTX at:
```
rtsp://127.0.0.1:8554/MonaiBabyCamera
```

---

### 📋 Target Profile
* **Target RTSP Server:** MediaMTX (running on `127.0.0.1:8554`)
* **Mount Point:** `/MonaiBabyCamera`
* **Transport:** TCP / UDP RTSP Publish (`ANNOUNCE` / `RECORD`)

---

### 💡 Suggested Implementation Path (Suggestion Only)
> *Note: This implementation path is provided as a non-binding suggestion. Contributing AI models and developers are empowered to select the best library or publisher strategy.*

1. **Native Go Publisher (Preferred):**
   * Use `github.com/bluenviron/gortsplib/v4` in `bridge/tuya-ipc-terminal/pkg/rtsp/forwarder.go`:
     * Create client connection to `rtsp://127.0.0.1:8554/MonaiBabyCamera`.
     * Set up H.264 format description with extracted SPS and PPS.
     * Publish RTP packets containing the H.264 NALUs.
2. **Alternative Pipeline (FFmpeg / Pipe):**
   * If demuxing in Python: pipe Annex-B byte stream into an `ffmpeg` subprocess publishing over `-c:v copy -f rtsp rtsp://127.0.0.1:8554/MonaiBabyCamera`.

---

### 🤖 Mandatory AI Contributor Rule
Any AI model writing code for this issue **MUST** include the attribution comment header in the code:
```go
// [AI-CONTRIBUTION]
// Agent / Persona: <Codex | Luna | Sol | Astra | Local-Agent>
// Model: <e.g., gpt-4o | claude-3-7-sonnet | deepseek-r1 | llama-3.3-70b>
// Date: <YYYY-MM-DD>
// Task / Issue: #3
// Objective: Publish H.264 stream to MediaMTX RTSP endpoint
```

---

### ✅ Acceptance Criteria
* MediaMTX logs show `[path MonaiBabyCamera] is ready`.
* VLC, ffplay, or OpenCV can connect and play the stream with zero errors:
  `ffplay -rtsp_transport tcp rtsp://127.0.0.1:8554/MonaiBabyCamera`
"""
    },
    {
        "title": "Task 4: Implement Autonomous Heartbeat & Self-Healing Watchdog",
        "body": """### 🎯 Objective
Ensure uninterrupted 24/7 streaming continuity by maintaining periodic heartbeats on TCP 6668 and implementing automatic reconnect logic when network disruptions or Wi-Fi packet drops occur.

---

### 📋 Target Profile
* **Heartbeat Cadence:** Every 5 to 10 seconds
* **Max Reconnect Time:** < 2 seconds on network recovery
* **Failover State:** Self-healing retry loop with exponential backoff

---

### 💡 Suggested Implementation Path (Suggestion Only)
> *Note: This implementation path is provided as a non-binding suggestion. Contributing AI models and developers are free to innovate resilient watchdog architectures.*

1. **Tuya TCP Keep-Alive:**
   * Send Tuya Protocol Frame Type `0x09` (HEART_BEAT) or periodic Type `32` ping over TCP 6668.
   * If socket experiences timeout or reset, cleanly close the socket.
2. **Media Watchdog:**
   * Track timestamp of the last received video packet.
   * If no packets arrive for > 5 seconds, flag session as stalled and re-initiate Type 32 handshake.
3. **Auto-Reconnect Loop:**
   * Implement an asynchronous goroutine / thread that monitors health and resurrects the pipeline automatically without crashing the process.

---

### 🤖 Mandatory AI Contributor Rule
Any AI model writing code for this issue **MUST** include the attribution comment header in the code:
```go
// [AI-CONTRIBUTION]
// Agent / Persona: <Codex | Luna | Sol | Astra | Local-Agent>
// Model: <e.g., gpt-4o | claude-3-7-sonnet | deepseek-r1 | llama-3.3-70b>
// Date: <YYYY-MM-DD>
// Task / Issue: #4
// Objective: Implement autonomous keep-alive and reconnection watchdog
```

---

### ✅ Acceptance Criteria
* Stream maintains continuous operation for 1+ hour without manual intervention.
* Simulating temporary network drop results in automatic stream recovery within 2 seconds.
"""
    },
    {
        "title": "Task 5: Intercept and Forward Audio Stream (G.711u / AAC / PCM)",
        "body": """### 🎯 Objective
Extract camera audio packets from the media stream, decode or passthrough the audio track, and multiplex it into the MediaMTX RTSP stream so baby sounds and crying are audible in the console and Blue Iris.

---

### 📋 Target Profile
* **Audio Format:** G.711u (PCMU), AAC, or PCM 16-bit
* **Sample Rate:** Typically 8,000 Hz or 16,000 Hz mono
* **Destination:** RTSP Audio Track on `rtsp://127.0.0.1:8554/MonaiBabyCamera`

---

### 💡 Suggested Implementation Path (Suggestion Only)
> *Note: This implementation path is provided as a non-binding suggestion. Contributing AI models and developers are free to implement audio handling as appropriate.*

1. **Identify Audio Packets:**
   * Check packet sub-headers or RTP payload types for audio marker (usually payload type 0 for PCMU, 8 for PCMA, or 97 for AAC).
2. **Multiplex into RTSP:**
   * In `pkg/rtsp/forwarder.go`, define an audio track alongside the video track:
     * Add `format.G711` or `format.MPEG4Audio`.
     * Dispatch demuxed audio samples into MediaMTX.

---

### 🤖 Mandatory AI Contributor Rule
Any AI model writing code for this issue **MUST** include the attribution comment header in the code:
```go
// [AI-CONTRIBUTION]
// Agent / Persona: <Codex | Luna | Sol | Astra | Local-Agent>
// Model: <e.g., gpt-4o | claude-3-7-sonnet | deepseek-r1 | llama-3.3-70b>
// Date: <YYYY-MM-DD>
// Task / Issue: #5
// Objective: Extract and publish audio track to RTSP stream
```

---

### ✅ Acceptance Criteria
* RTSP stream includes synchronized audio and video tracks.
* Audio player in `MonaiConsole` or VLC outputs baby monitor room audio clearly.
"""
    },
    {
        "title": "Task 6: Verify End-to-End Latency, PTZ Steering, and MonaiConsole.exe HUD",
        "body": """### 🎯 Objective
Verify seamless end-to-end integration with the desktop Qt 6 application (`src/monai_console.py`), ensuring sub-250ms glass-to-glass latency, active telemetry display, and non-blocking PTZ motor control.

---

### 📋 Target Profile
* **Client App:** `src/monai_console.py` / `dist/MonaiConsole/MonaiConsole.exe`
* **PTZ Control DP:** DP `119` (`'0'` = Up, `'2'` = Right, `'4'` = Down, `'6'` = Left)
* **Status Badge:** Switches from `INITIALIZING HARDWARE PIPELINE` to `● LIVE 1080P`

---

### 💡 Suggested Implementation Path (Suggestion Only)
> *Note: This implementation path is provided as a non-binding suggestion. Contributing AI models and developers are empowered to optimize GUI threading and controls.*

1. **Stream Tuning:**
   * Ensure OpenCV `cv2.VideoCapture` uses `cv2.CAP_PROP_BUFFERSIZE = 1` to eliminate decoding lag.
2. **Concurrent PTZ Control:**
   * Verify that clicking PTZ navigation buttons triggers DP 119 commands over TCP 6668 without interrupting the video thread.
3. **Telemetry Display:**
   * Display real-time FPS, resolution, and latency in the HUD overlay.

---

### 🤖 Mandatory AI Contributor Rule
Any AI model writing code for this issue **MUST** include the attribution comment header in the code:
```python
# [AI-CONTRIBUTION]
# Agent / Persona: <Codex | Luna | Sol | Astra | Local-Agent>
# Model: <e.g., gpt-4o | claude-3-7-sonnet | deepseek-r1 | llama-3.3-70b>
# Date: <YYYY-MM-DD>
# Task / Issue: #6
# Objective: Verify low-latency rendering and PTZ steering in MonaiConsole
```

---

### ✅ Acceptance Criteria
* `MonaiConsole.exe` opens and renders live video with < 250ms latency.
* PTZ arrows move the physical camera smoothly while streaming continues without dropping frames.
"""
    },
    {
        "title": "Task 7: Package as Autonomous Windows Service / Background Daemon",
        "body": """### 🎯 Objective
Package the entire Monai-RTC streaming stack (MediaMTX + bridge daemon) as an autonomous, silent Windows background service that automatically boots on system startup with zero console flashing or user login dependencies.

---

### 📋 Target Profile
* **Target OS:** Windows 11 / Windows Server
* **Service Manager:** WinSW or NSSM
* **Logging:** File-based rolling log rotation in `C:\\Tools\\Dev\\Monai-RTC\\logs`

---

### 💡 Suggested Implementation Path (Suggestion Only)
> *Note: This implementation path is provided as a non-binding suggestion. Contributing AI models and developers are free to use any standard Windows service wrapper.*

1. **Service Configuration:**
   * Provide a clean PowerShell script (`install_service.ps1`) using NSSM or WinSW.
   * Configure MediaMTX and `tuya-ipc-terminal` as supervised Windows services.
2. **Failure Recovery:**
   * Configure Windows Service Controller to auto-restart on failure (restart after 5 seconds).
3. **Silent Operation:**
   * Zero GUI window popups or command prompt windows on boot.

---

### 🤖 Mandatory AI Contributor Rule
Any AI model writing code for this issue **MUST** include the attribution comment header in the code:
```powershell
# [AI-CONTRIBUTION]
# Agent / Persona: <Codex | Luna | Sol | Astra | Local-Agent>
# Model: <e.g., gpt-4o | claude-3-7-sonnet | deepseek-r1 | llama-3.3-70b>
# Date: <YYYY-MM-DD>
# Task / Issue: #7
# Objective: Windows Service packaging and auto-start automation
```

---

### ✅ Acceptance Criteria
* Rebooting the PC automatically brings up MediaMTX and the Monai-RTC stream.
* `MonaiConsole.exe` or Blue Iris can immediately view the stream upon login.
"""
    }
]

for idx, issue in enumerate(ISSUES, 1):
    print(f"Creating Issue #{idx}: {issue['title']}...")
    res = subprocess.run([
        "gh", "issue", "create",
        "--repo", "MulattoTech/Monai-RTC",
        "--title", issue["title"],
        "--body", issue["body"]
    ], capture_output=True, text=True)
    if res.returncode == 0:
        print(f"  -> Created: {res.stdout.strip()}")
    else:
        print(f"  -> Error: {res.stderr.strip()}")
