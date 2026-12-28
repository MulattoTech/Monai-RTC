# Monai-RTC

See [the responsive viewer](docs/WEB_VIEWER.md) for local startup, detection metadata, browser recording and private remote access requirements.

### A local camera bridge for a shared baby-monitoring dashboard

[![Video](https://img.shields.io/badge/video-4K%20%2B%20480p-22c55e)](#what-works)
[![Desktop](https://img.shields.io/badge/desktop-Qt%206-38bdf8)](#desktop-console)
[![Transport](https://img.shields.io/badge/transport-RTSP%20%2B%20WebRTC-6366f1)](#streams)

Bring a Monai Baby Monitor into a local desktop console, browser, or RTSP-compatible
viewer without keeping a phone or Android emulator running.

**Direction:** one dashboard for Monai and Wyze cameras, with room for Axis and
connections to Sprout Track, Baby Buddy, HomeKit, or a similar home platform.
The working Monai bridge and protocol research are the foundation. Those dashboard
integrations and other camera adapters are future work.

[Quick start](#quick-start) · [Roadmap](docs/ROADMAP.md) · [Streams](#streams) · [Protocol reference](docs/PROTOCOL_REFERENCE.md) · [Current state](docs/00-project-memory/current-state.md)

---

## What works

| Capability | Current status |
| --- | --- |
| Independent native video | Verified with phone live view and diagnostic Android closed |
| Camera resolution | Measured 848×480, 1920×1080, and 3840×2160 |
| Browser viewing | H.264 full-resolution and 480p feeds; verified on another PC and Pixel Wi-Fi |
| Camera quality selector | Native 480p / 1080p / 4K requests, with actual decoded dimensions |
| Pan and tilt | Physical movement verified; release sends STOP, with a 1.5-second cap |
| Audio transport | PCM reaches RTSP; Opus reaches browsers. **Audible quality remains unresolved** |
| Desktop audio devices | Selectable output/microphone and listening gain; microphone transmission is pending |
| Recovery | Private camera credentials, target runtime records, restore script, and protocol documentation preserved |

### Known unfinished work

Audio sounds hollow/distorted compared with the official app, including on the
Pixel webpage. Increasing gain improves volume but does not resolve fidelity.
Transport checks show unchanged PCM samples and no sequence gaps in the measured
capture. This remains an open defect.

Talk-back, built-in/custom lullaby playback, full AI/settings controls, safe settings
defaults, the baby-awake overlay, and installed-service/reboot acceptance are unfinished.
The relevant APK mappings and speaker packet layout are documented; they are not
presented as working features. Work was stopped at the owner's request after this
checkpoint was published.

## How the video reaches your screen

```mermaid
flowchart LR
    Camera[Monai camera] -->|LAN signaling and direct UDP| Native[Go bridge]
    Native -->|Authenticate and decrypt AES/KCP| Media[HEVC video and PCM audio]
    Media -->|Standard RTP| MTX[MediaMTX]
    MTX -->|RTSP: HEVC and L16| Desktop[Qt6 console / NVR]
    MTX --> Encode[FFmpeg: H.264 and Opus]
    Encode --> Full[Full resolution]
    Encode --> Low[480p]
    Full --> Web[Browser / dashboard]
    Low --> Web
```

The verified signaling path is **Tuya 3.5 LAN command 32**, followed by direct LAN
ICE and encrypted UDP media. MQTT signaling exists as an optional implementation
but has not received a verified answer from this camera. Video does not depend on
the diagnostic Android instance.

See the [protocol reference](docs/PROTOCOL_REFERENCE.md) for packet layouts, key
roles, startup commands, timestamp and byte-order conversions, PTZ stop behavior,
music/AI data points, and the exact APK provenance.

## Quick start

### Requirements

The current deployment was built with Go 1.23.9 and Python 3.12 on Windows.
It uses MediaMTX, FFmpeg, PySide6, OpenCV, and NumPy. Browser encoding currently
uses an AMD GPU through AMF; the relay script also offers an explicit `libx264`
option for a separately configured deployment.

```powershell
python -m pip install PySide6 opencv-python numpy
Set-Location bridge/tuya-ipc-terminal
go build -o tuya-ipc-terminal.exe .
Set-Location ../..
```

### Restore this camera's credentials

This is a private repository. Its owner explicitly requested plaintext camera
recovery material to be preserved here. See [private/README.md](private/README.md).

```powershell
./restore_camera_credentials.ps1
```

The restore script provisions the current Windows user. Runtime code reads the
camera password from Windows Credential Manager and the local key from the user
environment. Ephemeral ICE/AES/session records are evidence, not reusable sessions.

### Start the media services

Run MediaMTX from the repository root, then start the bridge in another terminal:

```powershell
mediamtx.exe ./mediamtx.yml
```

```powershell
./start_bridge.ps1
```

The launcher defaults to 4K (`-Clarity 8`). Use `4` for 1080p or `2` for 480p.
MediaMTX starts each browser encoder **only when a viewer requests that quality**.
The full-resolution and 480p feeds run independently; switching to 480p does not
also start a 4K encoder. FFmpeg stops roughly 8 seconds after the last reader
leaves that feed. The Qt desktop console uses the native HEVC path and does not
need either browser encoder. The MediaMTX gateway can remain running at Windows
login without consuming GPU resources for unused browser feeds.

On a different host, update the relay script paths in `mediamtx.yml` and set
`MONAI_FFMPEG` if FFmpeg is not discovered. The on-demand script uses a Windows
kill-on-close job to prevent orphaned FFmpeg processes after viewer disconnects.
These defaults describe the current single-camera installation.

### Desktop console

```powershell
pythonw.exe ./src/monai_console.py
```

Use the quality selector to change the camera stream. Press and release PTZ arrows
for movement. Listening starts muted; **Audio devices…** selects the output and
stores the microphone choice for future talk support. Gain controls playback level.
Unavailable lullaby and home-position controls are disabled.

### Browser and phone

For the existing home-portal deployment:

```powershell
./deploy_browser.ps1
```

Open **http://192.168.1.243/camera.html** on the local network. This address was
verified on a Pixel over Wi-Fi. `http://MulattoTechBox/camera.html` also works on
Windows machines that resolve that hostname; the router does not currently provide
that name to Android.

On another installation, serve `web/camera.html` from your gateway and configure
its MediaMTX address. The page's quality selector changes only that viewer's feed.
The native camera quality selector affects every viewer.

## Streams

| Path | Video | Audio | Intended use |
| --- | --- | --- | --- |
| `rtsp://127.0.0.1:8554/MonaiBabyCamera` | Native HEVC, up to 4K | L16, 16 kHz mono | Desktop / RTSP viewer / NVR |
| `rtsp://127.0.0.1:8554/MonaiBabyCameraBrowser` | H.264, actual camera resolution | Opus | Full-resolution browser relay |
| `rtsp://127.0.0.1:8554/MonaiBabyCamera480` | H.264, 480 lines | Opus | Lower-bandwidth browser relay |

Use the gateway's LAN address instead of `127.0.0.1` from another device.
MediaMTX serves WebRTC on port **9889**. RTP ingest and desktop control stay on
loopback ports **10000** and **10001**.

## Remote & Internet Access (Cloudflare Tunnel / M-TechLabs.com)

To expose this monitor securely over the public internet (e.g. for viewing on mobile devices outside the local Wi-Fi via `m-techlabs.com`):

### 1. Ingress Architecture
* **Web UI (Port 80):** Served by Nginx container `home-portal` mounting `web/` assets (`index.html`, `camera.html`, `reader.js`, `manifest.json`, icons).
* **WebRTC WHEP Signaling (Port 9889):** MediaMTX handles HTTP WHEP negotiations (`POST /.../whep`, `PATCH`, `OPTIONS`). Cloudflare Tunnel can route this over HTTPS directly (e.g. `https://babycam.m-techlabs.com/api/webrtc` -> `http://localhost:9889`).
* **Direct WebRTC Media (UDP 8189):** MediaMTX WebRTC media transport is bound to UDP port 8189. Cloudflare Tunnel HTTP routes handle WHEP signaling; for external WebRTC media traversal, configure standard STUN/TURN servers or direct public ingress.

### 2. Autonomous Service Supervisor
The background guardian daemon (`monai_guardian.pyw`) maintains:
* Automatic recovery & health monitoring for `mediamtx.exe` and `tuya-ipc-terminal.exe`.
* Expanded 8MB/16MB kernel socket buffers preventing I-frame packet drops.
* Baseline 1080p HD stream default (eliminating mobile Wi-Fi congestion) with dynamic 4K switching.
* mDNS Zeroconf responder broadcasting `mulattotechbox.local -> 192.168.1.243`.

## A shared dashboard, without camera-specific UI assumptions

The [fleet contract](docs/PROTOCOL_REFERENCE.md#5-fleet-architecture-contract)
separates camera adapters, media delivery, controls, and analysis:

- **Adapters:** camera identity, authentication, streams, PTZ, audio, settings, and capabilities.
- **Gateway:** named RTSP/WebRTC streams and compatible viewing variants.
- **Dashboard:** camera selection and common controls, with supported vendor features exposed separately.
- **Baby activity:** future Sprout Track / Baby Buddy integration and a local baby-awake analysis overlay.
- **Home integration:** a future HomeKit or other home-platform connector, with compatibility verified per target.

Wyze/Axis support depends on the actual models and available protocols. Monai's
keys, data points, and AES/KCP details stay inside its adapter. The planned overlay
should preserve original video and emit timestamped state/confidence alongside
an optional rendered view.

## Roadmap

The [expanded engineering roadmap](docs/ROADMAP.md) tracks the completed protocol,
runtime, media, browser, control, and recovery work, along with the remaining
acceptance gates. The original seven GitHub issues are historical umbrellas; their
closed state does not mean full app parity or deployment acceptance.

## Verification

```powershell
Set-Location bridge/tuya-ipc-terminal
go test ./...
go vet ./...
Set-Location ../..
python -m unittest discover -s src -p 'test_*.py'
./deploy/windows/tests/browser_relay_on_demand_test.ps1
./deploy/windows/tests/relay_job_cleanup_test.ps1
./deploy/windows/tests/mediamtx_rtsp_smoke_test.ps1 -MediaMTXPath (Get-Command mediamtx.exe).Source
```

The smoke test starts an isolated MediaMTX instance, verifies video/audio RTSP
setup and RTP delivery, and checks unchanged PCM bytes. Synthetic tests establish
transport behavior, not audible quality or physical camera acceptance. See
[current state](docs/00-project-memory/current-state.md) for the live evidence and limits.

## Repository guide

| Location | Contents |
| --- | --- |
| `bridge/tuya-ipc-terminal/` | Go signaling, cryptography, ICE, KCP, media and camera controls |
| `src/` | Qt6 console, playback, status and device controls |
| `web/` | Browser viewer |
| `research/` | Reproducible APK inspection and authorized tracing tools |
| `private/` | Owner-authorized camera recovery material |
| `deploy/windows/` | Service packaging and isolated transport checks; installed service not accepted yet |
| `docs/PROTOCOL_REFERENCE.md` | Detailed wire protocol, conversions, control mappings and fleet boundaries |
| `docs/00-project-memory/` | Durable state, verification boundaries and continuation point |

Contributor and AI attribution rules are in [CONTRIBUTING.md](CONTRIBUTING.md).
