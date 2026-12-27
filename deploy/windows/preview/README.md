# Monai-RTC Windows preview

This local preview includes a prebuilt Windows x64 bridge and the web viewer. Install Python 3.10 or newer, MediaMTX 1.23, and an FFmpeg build with `libx264` and `libopus` before starting. The commands below assume the tools are on `PATH`. Start each PowerShell session from the extracted folder.

Obtain your paired camera's device ID, P2P skill, account UID, LAN key, and media password through the authorized provisioning method available to you. Save the LAN key with hidden terminal input.

```powershell
.\bridge\tuya-ipc-terminal\tuya-ipc-terminal.exe rtsp save-camera-local-key --device-id 'camera-device-id'
```

For the media password, set `MONAI_CAMERA_PASSWORD` in the current process from your local secret source and run `rtsp save-camera-password --device-id 'camera-device-id'` using the same executable. Remove the process variable after provisioning. The two credentials stay in Windows Credential Manager for this Windows user. Do not paste either value into a command argument or store it in a setup script.

In the first PowerShell session, start the media server.

```powershell
$env:MONAI_RELAY_ENCODER = 'libx264'
mediamtx.exe .\mediamtx.yml
```

In the second session, set `MONAI_ACCOUNT_UID` for your account and replace the illustrative address, device ID, and P2P skill with your camera's settings.

```powershell
.\start_camera.ps1 -CameraIP '192.0.2.10' -DeviceID 'camera-device-id' -P2PSkill 123
```

You can supply `-CameraMacAddress` instead if Windows already has the camera in its IPv4 neighbor cache. Check the router client list for its current address if the cache lookup fails.

In the third session, start the local viewer.

```powershell
python.exe .\src\web_portal.py --timed-encoder libx264
```

Open [the camera viewer](http://127.0.0.1:8765/camera.html). Select **Buffered HTTP** under **Connection** to use frame-synchronized detection data. Use 480p if the PC cannot encode full resolution in real time. Ctrl+C stops each process in its own session. This preview binds its media and viewer ports to loopback.
