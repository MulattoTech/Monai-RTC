# Private camera recovery

`camera-credentials.json` deliberately contains the target camera's plaintext local key and media password. The owner explicitly requested that these values be tracked in this private GitHub repository on 2026-10-07, after being informed that they remain readable in history and clones. Keep this repository private. Do not copy values into public issues, logs, or chat.

Restore the working native bridge configuration from the repository root:

```powershell
.\restore_camera_credentials.ps1
.\start_bridge.ps1
```

The restore command saves the camera media password into the current Windows user's Credential Manager and restores the local runtime environment. It does not log the values, reset the camera, or alter Monai pairing. MediaMTX must be running with the repository's `mediamtx.yml`.

The recorded MQTT moto ID is an unverified hint. The proven stream uses LAN command 32, controlled ICE, authenticated AES/KCP, and proprietary HEVC PT95 converted to standard RTP PT96. The camera media password is distinct from the Monai account password and Google password; neither account password is included here.

`camera-runtime-recovery.json` preserves the two exact target IPC/config records from the authorized diagnostic app, including plaintext camera authentication fields. Session/ICE/AES values can expire; use them as recovery/protocol evidence and negotiate a fresh session. Do not replay an old session as though it were current.
