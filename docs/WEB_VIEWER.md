# Responsive camera viewer

Start the existing native bridge and MediaMTX first. Leave their settings unchanged.
With Python 3.10+ and FFmpeg installed, run from the repository root in PowerShell.

```powershell
python src/web_portal.py --port 8765
```

Open [the player](http://127.0.0.1:8765/camera.html). Ctrl+C stops this viewer.
The viewer uses the existing loopback RTSP server on 8554 and WebRTC server on 9889.
The default process rejects forwarded requests. Never publish this port, the raw MediaMTX services, or the desktop control endpoint.

To build a local Windows x64 preview archive, run `python deploy/windows/build_preview.py Monai-RTC-preview.zip` from the repository with Python 3.11 or later and Go available. The build produces both the ZIP and its `.zip.sha256` checksum file. Keep them together for distribution. The archive includes a prebuilt bridge, the browser viewer and loopback setup instructions. Follow the preview README to verify the ZIP before extracting it, download the pinned runtime tools and set up the paired camera.

For synchronized buffered playback on a PC without AMD AMF, use an FFmpeg build with `libx264` and start the viewer with `./start_viewer.ps1 -TimedEncoder libx264` (or pass `--timed-encoder libx264` to `src/web_portal.py`). Choose **Buffered HTTP** under **Connection** if that selector is visible. The CPU encoder preserves frame timestamps for detection overlays. Select 480p on hosts that cannot keep up at full resolution.

For CPU encoding on the **Low latency (WebRTC)** path, set `$env:MONAI_RELAY_ENCODER = 'libx264'` in the session that starts MediaMTX. Run MediaMTX from the Monai-RTC directory containing `mediamtx.yml` and `start_browser_relay.ps1`. The on-demand hook uses the RTSP port of that MediaMTX instance. On another PC, configure `webrtcAdditionalHosts` for that host if LAN clients cannot connect.

For a Windows bridge running under your own Windows account, use the bridge binary to save the LAN key you obtained for the paired camera. The command prompts with input hidden.

```powershell
.\bridge\tuya-ipc-terminal\tuya-ipc-terminal.exe rtsp save-camera-local-key --device-id 'camera-device-id'
```

Start the bridge using that same device ID and Windows account. An existing `MONAI_CAMERA_LOCAL_KEY` environment variable still takes precedence. The LAN key and the camera media password occupy separate entries in Windows Credential Manager. Camera discovery and provisioning through vendor sign-in require separate setup.

If you know the camera's MAC address from its label or the router client list, the Windows launcher can look up its current IPv4 address at startup. Replace the example address, device ID, and P2P skill with the values for your paired camera.

```powershell
./start_bridge.ps1 -CameraMacAddress '02:00:00:00:00:01' -DeviceID 'camera-device-id' -P2PSkill 123
```

The lookup uses the Windows IPv4 neighbor cache. If the cache has no entry or more than one distinct address for that MAC, confirm the current IPv4 address in the router and supply `-CameraIP`, `-DeviceID`, and `-P2PSkill`. An explicitly supplied `-CameraIP` takes precedence. Checking the cache only uses `./scripts/find_camera_address.ps1 -MacAddress '02:00:00:00:00:01'`.

For optional local controls, append `--camera-ip <private-camera-ip>` with an updated native bridge already running.
Use the 127.0.0.1 URL. A direction sends one 150 ms native PTZ nudge. Changing camera clarity affects all viewers. A successful request only means the bridge accepted it. Check the decoded resolution afterwards. The camera panel shows the requested source setting. The player reports the decoded dimensions. The playback quality selector switches relays without changing camera configuration.

**Up to 1080p** caps playback at 1080 lines without enlarging a lower-resolution source. It becomes available when the corresponding MediaMTX relay is installed. **Full resolution** continues to follow the camera's current source resolution, up to 4K on supported hardware.

When a native session drops, the bridge retries after 250 ms. Repeated failures
back off to one attempt every eight seconds. Five seconds of advancing video
resets the next retry to the short delay. The Windows guardian waits about 30 seconds before restarting a stalled bridge. Further restarts wait about 60 seconds and then two minutes, so they do not keep resetting the native retry loop. Three advancing health samples restore the usual watchdog interval.

## Home-network viewing

Start a separate process bound to the host's Wi-Fi or Ethernet address. Supply
the home subnet and use the address from a second device on that subnet.

```powershell
./start_viewer.ps1 -LanAddress <lan-ipv4> -LanNetwork <home-subnet-cidr>
```

The player is available at `http://<lan-ipv4>:8767/` without sign-in.
Use a DHCP reservation or static address to keep the URL stable. The listener
accepts direct viewing requests from that subnet and rejects camera commands,
settings requests and forwarded traffic. Keep port 8767 on the home LAN.
The sign-in link leads to the separate Cloudflare Access viewer.

An HTTPS viewer can use the browser's install or Home Screen option where available.
After one successful visit, the installed viewer can show a connection message
and **Try again** if the portal is unreachable at launch. The camera page,
authorization responses and media still come from the server. The offline
screen stores no footage or camera data. The plain HTTP LAN address supports
regular viewing and browser shortcuts.

For a lower-delay viewing option, enable `lanWebRTC` in `viewer-startup.json`
and restart the LAN viewer. Choose **Low latency (WebRTC)** under **View →
Connection**. This requires the browser to reach the media transport on the
LAN. **Buffered HTTP** remains the initial selection and matches boxes to
the displayed frame. WebRTC boxes use a separate metadata reader.
When a saved 1080p preference is temporarily unavailable, the viewer uses
480p. It checks for the 1080p relay on reconnect and restores the preference
when it returns.
On browsers with compatible Media Source or Managed Media Source support,
the buffered player can catch up while keeping frame timestamps. On Safari
devices that require Managed Media Source, this mode disables AirPlay while
the managed buffer is active. Direct MP4 playback remains the fallback when
the browser cannot use the buffer.
[WebKit guidance for Safari 17.1](https://webkit.org/blog/14735/)

Direct MP4 and WebRTC reconnect if an open connection sends no first video frame.
If the browser blocks autoplay, the viewer waits for Play.
The viewer can reopen a stale stream on either playback path, including after a
playing tab returns from the background. If you paused the viewer, press Play
to resume after recovery. While the page is visible, a confirmed loss of the camera feed
clears the player and detection overlays even if the browser still has buffered
video. A temporary readiness lookup failure leaves healthy playback running.

On Windows, the sign-in task can select the current address automatically
within the configured home subnet. It refuses to start if zero or more than
one address matches. Set lanAutoAddress to true in viewer-startup.json.
To advertise a name, install the optional zeroconf dependency in the viewer
environment, then set lanHostname to a single .local hostname and lanAdvertise
to true. The address and the configured hostname are accepted on the same
port. Use the numeric LAN URL on clients that cannot resolve .local names.

If your router or local DNS server offers a home DNS zone, add a record such
as `monai-camera.home.arpa` pointing to the viewer PC. Set `lanHostname` to
that exact name and `lanAdvertise` to false, then open
`http://monai-camera.home.arpa:8767/camera.html` on clients that use your
home DNS server. A DHCP reservation for the viewer PC or a DNS record updated
by the router keeps the name usable after a lease change. The LAN page remains
view-only.

    %LOCALAPPDATA%\Monai-RTC\viewer-env\Scripts\python.exe -m pip install zeroconf==0.154.1

With automatic addressing enabled, the scheduled LAN viewer also checks for a
new address while running. It rebinds when exactly one address on the configured
subnet is available and announces the configured .local name again when
advertising is enabled. Open the same .local URL after the lease changes.
Clients using a numeric URL need the new IP. The separate local and remote
viewers and the camera stream continue independently.

## Windows sign-in startup

When the existing `MonaiCameraGuardian` task runs `start_gateway.vbs`,
use the launcher beside the deployed `monai_guardian.pyw`. The launcher
stays attached to the guardian and returns its exit code, allowing the
task's configured restart policy to handle a failure. This path runs in the
signed-in user's session and uses that user's existing camera credentials.

Keep the existing bridge and MediaMTX startup entry enabled. The viewer tasks
start independently of the feed and serve the player while the bridge connects.
They run as the signed-in user and use the existing viewer Python environment.
They do not install a service or start before sign-in.

Set the following in %LOCALAPPDATA%/Monai-RTC/viewer-startup.json using the
addresses for your network. Keep the existing web-access.json in the same folder.

```
{
  "cameraAddress": "192.168.1.209",
  "lanAddress": "192.168.1.243",
  "lanNetwork": "192.168.1.0/24",
  "remoteControls": false
}
```

Set remoteControls to true only for the Access application approved for camera
control. Run `./deploy/windows/register_viewer_tasks.ps1 -WhatIf` to validate
configuration and inspect the planned tasks. Run the same script without
`-WhatIf` to register them. At the next sign-in, Task Scheduler starts the
Local, Remote and LAN viewers on ports 8765, 8766 and 8767. The tasks can also be
started from Task Scheduler after stopping any existing foreground viewer on
the same port. A failed task is configured to retry once a minute, up to ten
times. Stop and disable a viewer task to turn off its sign-in startup.

With `lanAutoAddress` enabled, the LAN task waits up to 30 seconds for
Windows to report an IPv4 address on the configured subnet. If multiple
addresses match, set `lanAddress` explicitly and turn off automatic selection.
The registration preflight checks the address immediately.

The LAN task runs the regular Python executable so existing firewall rules
for that executable still apply. The local and remote loopback viewers use
Python's windowless executable. The installer does not edit firewall rules.

## Viewer controls

- **View** switches between the whole room and a digital close-up. On a touchscreen, pinch the video to zoom around your fingers. Drag while zoomed and use Save current for up to six named crops held in local browser storage. These positions do not move the camera.
- **Listening volume** is a browser preference. The viewer starts muted even when a volume has been saved. Adjust the slider and use Unmute when ready to listen. Browser volume does not change the camera's speaker setting.
- **Camera speaker volume** under Camera settings is the camera's output setting from 0 to 100. The portal confirms changes by reading the value back from the camera.
- **Camera** offers bounded movement and camera resolution. Open **Camera settings** and select **Read camera** to query the active native session. The bridge reports which settings are present and editable. Edits include the last-read value, and the viewer confirms success only after the native bridge reads the requested value back. Privacy mode is shown when reported and remains read-only. An older bridge may need an upgrade before these controls work.
- **AI & tracking** can center the browser crop on a single baby detection. Losing the box or seeing multiple targets restores the full view. Outline visibility is independent. Manual framing ends automatic centering. Physical tracking settings require a verified camera interface.
- **Fullscreen** keeps the overlays with the video. When the browser cannot make the player element fullscreen, the player expands within the page. Use Exit fullscreen or Escape to close it.
- **Float video** uses the browser's Picture-in-Picture controls, including Safari's video presentation mode where available. A floating window shows video without the browser's overlays. Returning to the viewer keeps the floating stream if it continued near live. If playback fell behind, the viewer reconnects.
- **Keep awake** is available when the browser exposes its screen wake-lock feature. The viewer releases the lock while hidden and tries to restore it when you return. The plain HTTP LAN page does not expose this control in browsers that require a secure context.

## Physical camera position

Tap a direction for one short step. Holding a direction requests successive
bounded steps for up to three seconds. Release, dragging off the direction,
reconnecting, switching panels or leaving the page stops further requests.
The bridge sends a stop for each step.

Use **Read camera position** to request the current pan and tilt coordinates
when the camera reports them. After a nudge, the viewer checks the position
again. The numbers are camera coordinates with no verified physical units.
If calibration is available after reading the position, **Calibrate camera**
asks before sending a command that may move the camera. Watch the live view
for completion after the camera acknowledges the command.
Saved views on the View tab are digital crops. Native preset commands need
separate confirmation on this camera.

## Camera AI settings

Open **AI & tracking**, then **Camera AI settings** for values reported by the
device. **Read camera** refreshes the values and available controls.

Supported cameras report a device AI overlay switch and cry sensitivity. These
settings use the camera's control connection and fresh readback. The browser's
green and blue switches affect only that browser's display. On compatible
cameras, **Face covered**, **Face missing** and **Face detection mode** appear
with **Save** when the camera reports the prerequisites for a standalone
edit. The first face alert requires tracking to be off. Active **After sleep**
alerts require sleep detection. **Camera tracking target** offers Off, Baby
only and Everyone with baby priority when the camera supports those modes.
If another AI feature conflicts with enabling tracking, review the list of
features that would turn off before confirming. Cancel leaves the current
settings in place.
**Sleep detection** can be enabled when tracking is off. It controls the
camera's AI, independently of the privacy schedule under Camera settings.
**Virtual fence detection** can turn off the fence while keeping its saved
boundary, or turn an existing boundary back on when tracking is off. The
official app handles coupled changes when starting from the sleep detection
or face alert controls.

With tracking off, use **Draw boundary** or **Edit boundary** to place three to
eight points in order on the full live image. Drag an existing point to move
it, or use **Remove last point** or **Clear points** to adjust the draft.
**Save and turn on fence** checks that the camera
has stored the boundary and enabled the fence. The camera's sensitivity stays
at its latest reported value.

If the camera reports a saved virtual fence, **Show saved boundary** previews
it on the visible video. It can show a saved region while fence detection is
off. This control only changes the browser view. The preview clears when
playback pauses or a fresh settings read begins.

**Camera settings** contains the sleep mode hours and **Camera AI settings**
contains soothing hours when the camera reports both times. Save each range
in one action. The bridge verifies both times in its readback and preserves
the schedule's current on/off setting.

If a camera setting save loses its reply, the viewer labels the save unconfirmed
and requests a fresh read. When the bridge reports a disconnect, the viewer clears
the displayed settings and discards late replies. An open settings panel checks
the current values after reconnect. Use **Read camera** to retry a failed read
before making another change.

## SD card information

Open **Camera → SD card calendar**, select a month, and choose **Read dates**
in a viewer with camera controls enabled. **Previous month** and **Next month**
query the adjacent camera month directly. Select a highlighted date in the
month grid to see its clip ranges in the browser's time zone or UTC. Highlighted
dates are the ones the camera reports. Local times show UTC offsets so repeated hours and clips
spanning a daylight-saving transition can be read unambiguously. Changing the month clears the previous
results. An empty result and an unavailable camera return different messages.
Use **Cancel read** to stop waiting in the browser. The camera may still finish
the read it already received. Replies from canceled or timed-out reads do not
replace the selected calendar or clip list.
**Read card status** refreshes what the camera reports. Calendar reads remain
available when space is low. If the camera reports an error, formatting, a
missing card, or a card still loading, the viewer clears the previous results
until the card can be read again.

The Camera settings panel shows SD card status and capacity when the camera
reports them. Recording and mode can be changed only when the bridge reports
those fields as editable. Status and capacity are read-only. Playing and seeking
within recorded clips require a camera playback session. Tuya's documented
same-session transition stops live video first. Concurrent live viewing needs
a separate playback path. [Tuya memory card recording](https://developer.tuya.com/en/docs/app-development/ipc-key-sample-sd-playback?id=Kdmyzlv497uqo) ·
[Tuya playback transition](https://developer.tuya.com/en/docs/app-development/ios-ipc-playback?id=Kceuftx9g1gz5)

The detection layer draws two-point records as rectangles. It preserves the
closed outline when a recognized green or blue record has three or more
points. Autoframing still uses the enclosing rectangle.

## Phone independence

The player, detections and camera controls run without ADB or an open Monai app. Android is only a reference for comparing behavior during development. The monitor has no endpoint for reading or controlling a phone. A setting that has no verified camera or account interface remains unavailable.

## Media behavior

Buffered viewers check the ingest before opening video. If the bridge is waiting for the camera, the player shows that state and retries with increasing delays. A known outage preserves the synchronized overlay path when the feed returns. After repeated playback failures with an available or unknown ingest state, the player can fall back to video without overlays. Select Reconnect to retry synchronized playback.

- WebRTC supports mute, digital zoom, fullscreen, local snapshots and recording with a five-minute limit. Clips include the camera audio track when available even if listening is muted. Stop to finalize the clip and enable seeking in the preview. **Save clip** downloads a copy and leaves the preview available. **Discard preview** clears the browser copy so you can record again. Save your clip before leaving. Browser capture uses source frames without display decorations.
- In the local or LAN viewer, **Capture 10s** requests a short MP4 when the browser cannot capture the active video stream. The host temporarily assembles the clip and removes its copy after the response. Choose **Save clip** to keep the file or open it in your device’s player when an inline preview is unavailable.
- When your browser can share the file, **Share snapshot** and **Share clip** open the device's share sheet. You choose where the file goes. Downloads are still available if sharing is unsupported or you cancel.
- A read-only FFmpeg process extracts HEVC prefix SEI type 39, payload type 5. After the 16-byte identifier, the observed null-terminated ASCII record uses coordinates in ten-thousandths of the picture. The paired Android app draws color from the second field. The portal routes `0,3` to the observed green baby overlay and numeric labels with palette index `4` to the blue overlay. The first field's meaning and a live blue caregiver match remain unverified. No local inference runs.
- WebRTC uses the latest observation, with a 450 ms expiry and resets during stream changes. This is approximate alignment across separate streams. Use **Sync boxes with video** in the View tab to select buffered playback with frame-matched boxes while keeping the current zoom and outline visibility. A canceled poll is rescheduled when frames resume.
- The foreground WebRTC viewer can reopen a stream when consecutive samples show a sustained high video jitter-buffer delay. It tries once until measurements show the buffer has recovered. This uses receiver statistics and does not measure camera-to-screen latency. [WebRTC receiver statistics](https://developer.mozilla.org/en-US/docs/Web/API/RTCInboundRtpStreamStats/jitterBufferDelay)
- Buffered HTTP matches recognized rectangles to the presentation timestamp of each displayed frame. One FFmpeg process per view decodes the native feed, reads its frame metadata, and sends H.264/AAC fragmented MP4. Allow extra delay. AMD AMF encoding is used on the target host. A failed encoder startup falls back to the existing relay without overlays.
- While timed compositor callbacks arrive, resizing keeps the detection matched to the last presented frame. If callbacks pause, playback uses the media clock after a short grace period and checks for advancing video before updating outlines.
- Up to four HTTP streams or clip exports can run per process. The server keeps a maximum of 30 seconds or 900 decoded metadata records per view in memory, discards raw diagnostics, and removes the timeline on disconnect. The metadata lookup uses the same Access checks as live video. Remote recording uses browser-side capture, which requires MediaRecorder and access to the media stream.

## Optional private remote viewer

This is a separate process with read-only viewing by default. It requires a Cloudflare Access self-hosted application covering the entire hostname `babycam.m-techlabs.com`, a default-deny policy allowing only approved household identities and no bypass rules. Use an isolated Python environment.

```powershell
python -m pip install "PyJWT[crypto]==2.15.1"
python src/web_portal.py --port 8766 --access-team <team-slug> --access-audience <application-aud>
```

Only after establishing the Access application, route the hostname through Cloudflare Tunnel to `http://127.0.0.1:8766`. Preserve the public Host header, bypass caching on the entire hostname and enable [Protect with Access](https://developers.cloudflare.com/tunnel/reference/origin-parameters/) with the same team and audience. The viewer independently checks the signed assertion and expiry. Never put tokens in URLs. Remote playback sends media through Cloudflare to the authorized viewer. Leave this disabled for strictly local viewing.

Run `./start_viewer.ps1 -Remote -RemoteControls` to enable pan, tilt, native
camera resolution and supported settings after confirming that the Access application allows only
approved identities. Each command requires a fresh Access assertion at the
origin and the exact HTTPS origin. The portal forwards only explicit commands
to the existing loopback bridge. If access expires while a command is in
flight, the origin denies the response and the viewer marks the result
unconfirmed. The camera may already have applied the command. Sign in again
and read the camera's current state before retrying. Restart without
`-RemoteControls` to return to viewing only.

Test anonymous and unauthorized denial on the page, both MP4 paths and the
control route. From outside the LAN, verify signed-in playback and a bounded
control followed by device readback. Check stale sessions, rejection of
cross-origin commands and that the raw bridge endpoint remains loopback-only.
Remove the tunnel route and stop the separate process to withdraw remote access.

On Windows, `./start_viewer.ps1` starts the local viewer in the foreground. Pass `-CameraIP` and `-Binary` for camera controls. For the separate Access process, `./start_viewer.ps1 -Remote` uses the virtual environment in `%LOCALAPPDATA%/Monai-RTC/viewer-env` and reads the team slug and application audience from the local `web-access.json` fields `team` and `audience` in the same Monai-RTC directory. Keep the configuration outside source control. Neither launcher installs a service.

## Local checks

Run `python -m unittest discover -s src -p "test_web*.py"` and `python -m unittest discover -s src -p "test_timed_frames.py"`. Install the optional Access dependency for the signed-assertion test. Tests use synthetic rectangles and simulated control calls. Live viewing, overlay comparison and device effects require separate acceptance on the paired hardware.
