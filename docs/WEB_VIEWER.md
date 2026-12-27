# Responsive camera viewer

Start the existing native bridge and MediaMTX first. Leave their settings unchanged.
With Python 3.10+ and FFmpeg installed, run from the repository root in PowerShell.

```powershell
python src/web_portal.py --port 8765
```

Open [the player](http://127.0.0.1:8765/camera.html). Ctrl+C stops this viewer.
The viewer uses the existing loopback RTSP server on 8554 and WebRTC server on 9889.
The default process rejects forwarded requests. Never publish this port, the raw MediaMTX services, or the desktop control endpoint.

For optional local controls, append `--camera-ip <private-camera-ip> --binary <path-to-tuya-ipc-terminal.exe>`.
Use the 127.0.0.1 URL. A direction sends one 150 ms native PTZ nudge. Changing camera clarity affects all viewers. A successful request only means the bridge accepted it. Check the decoded resolution afterwards. The browser quality selector switches relays without changing camera configuration.

## Viewer controls

- **View** switches between the whole room and a digital close-up. Drag while zoomed and use Save current for up to six named crops held in local browser storage. These positions do not move the camera.
- **Camera** exposes bounded nudges and camera resolution on a local control-enabled process. The updated native bridge also filters a small snapshot of known speaker, indicator, sleep schedule, face, cry and soothing values from its normal connection reply. Unknown types and absent fields stay unavailable. Restarting the viewer alone cannot upgrade an older bridge. These values describe connection time and are cleared on bridge session exit.
- **AI & tracking** can center the browser crop on a single baby detection. Losing the box or seeing multiple targets restores the full view. Outline visibility is independent. Manual framing ends automatic centering. The optional Android controls below address the separate physical tracking setting.
- Floating video and screen wake controls are conditional on the browser. A floating video window does not include web overlays.

## Optional local Android controls

These controls depend on the installed Android app, its authenticated account and a single attached phone. Use the verified English Monai Baby 1.0.5 build 1033, 1080 × 2424 portrait layout and dark theme on the paired device. The adapter uses ADB, the visible Android view hierarchy and Windows OCR. It does not ask for an app password or send screen captures to the browser. The local web process must be able to run ADB. Leave the app unlocked on Live or More with one paired camera listed. Keep the phone still during a request.

Install in a dedicated environment, using a PowerShell window at the project root.

```powershell
$envDir = Join-Path $env:LOCALAPPDATA 'Monai-RTC/companion-env'
python -m venv $envDir
& (Join-Path $envDir 'Scripts/python.exe') -m pip install -r src/requirements-phone.txt
./start_viewer.ps1 -Phone -CameraIP <private-camera-ip> -Binary <native-bridge-path>
```

On **AI & tracking** or **Camera**, expand a group and select **Read from phone**. Changing a setting requires confirmation. The companion checks the current group against the last reading, applies one choice through the app and opens the group again. Re-read after five minutes or if the connection changes. A phone UI readback confirms the displayed value only. Check hardware behavior separately. If the phone locks, focus changes or verification fails, check the phone before retrying. The phone may remain on the settings page on an error.

The Android adapter is optional. Use the normal launcher to disable it. Cloudflare requests cannot invoke it. These features have household impact, especially movement, notifications, the camera speaker and night vision. The browser view switch and digital crop are independent of app controls.

## Media behavior

- WebRTC supports mute, digital zoom, fullscreen, local snapshots and recording with a five-minute limit. Clips include the camera audio track when available even if listening is muted. Save before leaving or making a new recording. Browser capture uses source frames without display decorations.
- A read-only FFmpeg process extracts HEVC prefix SEI type 39, payload type 5. After the 16-byte identifier, the observed null-terminated ASCII record is `0,3:x1,y1;x2,y2` in ten-thousandths of the picture. The observed green outline matches the paired Android app. The meaning of the individual prefix fields is unknown. Other formats are ignored. No local inference runs.
- The browser uses the latest observation, with a 450 ms expiry and resets during stream changes. This is approximate alignment across separate streams. Exact timestamps, caregiver classification, setting-off behavior and real simultaneous detections remain open.
- Buffered HTTP uses H.264 passthrough and AAC audio through fragmented MP4. It adds delay and disables live boxes. Recording depends on browser support for captureStream and MediaRecorder. Four concurrent HTTP streams are allowed per process. Streams are piped in memory. No server-side clip archive is created.

## Optional private remote viewer

This is a separate, read-only process. It requires a Cloudflare Access self-hosted application covering the entire hostname `babycam.m-techlabs.com`, a default-deny policy allowing only approved household identities and no bypass rules. Use an isolated Python environment.

```powershell
python -m pip install "PyJWT[crypto]==2.15.1"
python src/web_portal.py --port 8766 --access-team <team-slug> --access-audience <application-aud>
```

Only after establishing the Access application, route the hostname through Cloudflare Tunnel to `http://127.0.0.1:8766`. Preserve the public Host header, bypass caching on the entire hostname and enable [Protect with Access](https://developers.cloudflare.com/tunnel/reference/origin-parameters/) with the same team and audience. The viewer independently checks the signed assertion and expiry. Never put tokens in URLs. Remote playback sends media through Cloudflare to the authorized viewer. Leave this disabled for strictly local viewing.

Test anonymous and unauthorized denial on the page and both MP4 paths, then authorized playback from a non-LAN phone. Verify expiry stops video and that controls, WHEP and metadata are unreachable. Remove the tunnel route and stop the separate process to withdraw access. Signed-in external playback needs separate verification.

On Windows, `./start_viewer.ps1` starts the local viewer in the foreground. Pass `-CameraIP` and `-Binary` for camera controls. For the separate Access process, `./start_viewer.ps1 -Remote` uses the virtual environment in `%LOCALAPPDATA%/Monai-RTC/viewer-env` and reads the team slug and application audience from the local `web-access.json` fields `team` and `audience` in the same Monai-RTC directory. Keep the configuration outside source control. Neither launcher installs a service.

## Local checks

Run `python -m unittest discover -s src -p "test_web*.py"`. Install the optional Access dependency for the signed-assertion test. Tests use synthetic rectangles and simulated control calls. Live viewing, overlay comparison and device effects require separate acceptance on the paired hardware.
