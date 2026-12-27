# Monai-RTC Windows preview

This preview includes a prebuilt Windows x64 bridge and the web viewer. Start each PowerShell session from the extracted folder. On Windows 10 or 11, run setup once with an Internet connection and enough space for the tools and temporary downloads.

```powershell
.\setup_runtime.ps1
```

Setup downloads pinned Windows builds of Python, MediaMTX and FFmpeg, verifies the ZIP checksums, and places the tools in this preview's `runtime` folder. It runs under your Windows account. The upstream builds and checksums come from [Python](https://www.python.org/downloads/release/python-31411/), [MediaMTX](https://github.com/bluenviron/mediamtx/releases/tag/v1.23.0), and [the FFmpeg publisher](https://github.com/GyanD/codexffmpeg/releases/tag/8.1.1).

Obtain your paired camera's device ID, P2P skill, account UID, LAN key, and media password through the authorized provisioning method available to you. Enter the LAN key and media password at the hidden prompts. Replace the example device ID with your camera's ID.

```powershell
.\setup_camera.ps1 -DeviceID 'camera-device-id'
```

Both credentials go to Windows Credential Manager for the current Windows user. If setup stops after saving the key, resume with `rtsp save-camera-password --prompt --device-id 'camera-device-id'` using `tuya-ipc-terminal.exe` in `bridge/tuya-ipc-terminal`.

In the first PowerShell session, start the media server.

```powershell
.\start_runtime.ps1 -Service Media
```

In the second session, set `MONAI_ACCOUNT_UID` for your account and replace the illustrative address, device ID, and P2P skill with your camera's settings.

```powershell
.\start_camera.ps1 -CameraIP '192.0.2.10' -DeviceID 'camera-device-id' -P2PSkill 123
```

You can supply `-CameraMacAddress` instead if Windows already has the camera in its IPv4 neighbor cache. Check the router client list for its current address if the cache lookup fails.

In the third session, start the local viewer.

```powershell
.\start_runtime.ps1 -Service Viewer
```

Open [the camera viewer](http://127.0.0.1:8765/camera.html). Select **Buffered HTTP** under **Connection** to use frame-synchronized detection data. Use 480p if the PC cannot encode full resolution in real time. Ctrl+C stops each process in its own session. This preview binds its media and viewer ports to loopback.
