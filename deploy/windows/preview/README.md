# Monai-RTC Windows preview

This preview includes a prebuilt Windows x64 bridge and the web viewer. Start each PowerShell session from the extracted folder. On Windows 10 or 11, run setup once with an Internet connection and enough space for the tools and temporary downloads.

```powershell
.\setup_runtime.ps1
```

Setup downloads pinned Windows builds of Python, MediaMTX and FFmpeg, verifies the ZIP checksums, and places the tools in this preview's `runtime` folder. It runs under your Windows account. The upstream builds and checksums come from [Python](https://www.python.org/downloads/release/python-31411/), [MediaMTX](https://github.com/bluenviron/mediamtx/releases/tag/v1.23.0), and [the FFmpeg publisher](https://github.com/GyanD/codexffmpeg/releases/tag/8.1.1).

Obtain your paired camera's device ID, P2P skill, account UID, LAN key, and media password through the authorized provisioning method available to you. Replace the illustrative values below and enter the LAN key and media password at the hidden prompts.

```powershell
.\setup_camera.ps1 -CameraIP '192.0.2.10' -DeviceID 'camera-device-id' -AccountUID 'camera-account-uid' -P2PSkill 123
```

Both credentials go to Windows Credential Manager for the current Windows user. Setup saves the address, device ID, account UID and P2P skill in `camera-settings.json` alongside the extracted files. Keep that profile local. If setup stops during credential entry, run setup again to finish saving the profile.

In the first PowerShell session, start the media server.

```powershell
.\start_runtime.ps1 -Service Media
```

In the second session, start the camera bridge with the saved profile.

```powershell
.\start_camera.ps1
```

During setup, you can save `-CameraMacAddress` in place of `-CameraIP`. The launcher then looks up the MAC address in the Windows IPv4 neighbor cache. If the cache lookup fails or DHCP changes a saved IP, confirm the current address in your router and pass `-ProfileCameraIP '192.0.2.10'` for that launch. `-CheckOnly` verifies the profile and confirms both vault entries without opening a camera connection.

In the third session, start the local viewer.

```powershell
.\start_runtime.ps1 -Service Viewer
```

Open [the camera viewer](http://127.0.0.1:8765/camera.html). Select **Buffered HTTP** under **Connection** to use frame-synchronized detection data. Use 480p if the PC cannot encode full resolution in real time. Ctrl+C stops each process in its own session. This preview binds its media and viewer ports to loopback.
