# Monai-RTC Windows preview

This preview includes a prebuilt Windows x64 bridge and the web viewer. Before extracting a downloaded preview, save the ZIP and its matching `.zip.sha256` file from the same distribution. In PowerShell, change the filename below to match the ZIP you downloaded.

```powershell
$archive = '.\Monai-RTC-preview.zip'
$destination = '.\Monai-RTC-preview'
$expected = (Get-Content -LiteralPath "$archive.sha256" -Raw).Trim()
$actual = (Get-FileHash -LiteralPath $archive -Algorithm SHA256).Hash
if ($expected -notmatch '^[0-9a-fA-F]{64}$' -or $actual -ne $expected) {
    throw 'The Monai-RTC ZIP checksum does not match. Download both files again.'
}
if (Test-Path -LiteralPath $destination) {
    throw 'Choose a fresh extraction folder.'
}
Expand-Archive -LiteralPath $archive -DestinationPath $destination -ErrorAction Stop
Set-Location -LiteralPath $destination
```

Start each PowerShell session from the extracted folder. On Windows 10 or 11, run setup once with an Internet connection and enough space for the tools and temporary downloads.

```powershell
.\setup_runtime.ps1
```

Setup downloads pinned Windows builds of Python, MediaMTX and FFmpeg, verifies the ZIP checksums, and places the tools in this preview's `runtime` folder. It runs under your Windows account. The upstream builds and checksums come from [Python](https://www.python.org/downloads/release/python-31411/), [MediaMTX](https://github.com/bluenviron/mediamtx/releases/tag/v1.23.0), and [the FFmpeg publisher](https://github.com/GyanD/codexffmpeg/releases/tag/8.1.1).

If Windows PowerShell reports an execution-policy error, use `Get-ExecutionPolicy -List` to identify the applicable policy. Under `RemoteSigned`, an extraction tool may leave an Internet zone marker on a script. If you trust the download source, verified the ZIP and reviewed the blocked script, you can remove the marker from that specific file, for example `Unblock-File -LiteralPath .\setup_runtime.ps1`. If your policy requires signed scripts or disables scripts, use an administrator-approved installation. [Microsoft guidance on execution policies](https://learn.microsoft.com/en-us/powershell/module/microsoft.powershell.core/about/about_execution_policies?view=powershell-5.1)

On first use, run guided camera setup.

```powershell
.\setup_camera.ps1
```

Enter the camera's MAC address from its label or your router if you know it.
Setup looks for a single reachable private IPv4 match. If there is no match or you leave
the MAC blank, enter the address from your router's client list. Confirm
the selected device and address before entering credentials.

Setup also asks for your paired camera's device ID, P2P skill and account UID.
Obtain those values, the LAN key and the media password through your authorized
camera provisioning source. The LAN key and media password use separate hidden
prompts. Address lookup can run before you have the credentials:

```powershell
.\setup_camera.ps1 -DiscoverAddress -CameraMacAddress '02:00:00:00:00:01'
```

For scripted setup, specify the non-secret profile values explicitly.
Replace these illustrative values with the ones for your camera.

```powershell
.\setup_camera.ps1 -CameraIP '192.0.2.10' -DeviceID 'camera-device-id' -AccountUID 'camera-account-uid' -P2PSkill 123
```

Both credentials go to Windows Credential Manager for the current Windows user. Setup saves the address, device ID, account UID and P2P skill in `camera-settings.json` alongside the extracted files. Keep that profile local. If setup stops during credential entry, run setup again. It reuses valid entries for the selected camera and prompts for missing values.

The bundled bridge is for an already-paired camera on the local network. It does not create a Tuya account session store in the preview folder.

Start the saved camera profile, media server and viewer together.

```powershell
.\monai-preview.exe
```

Open [the camera viewer](http://127.0.0.1:8765/camera.html) once the launcher reports it is listening. The preview launcher enables camera controls on that loopback page. Select **Buffered HTTP** under **Connection** to use frame-synchronized detection data. Use 480p if the PC cannot encode full resolution in real time. Ctrl+C in the launcher stops the services it started. The preview binds its media and viewer ports to loopback. If the launcher reports a port conflict, leave the existing deployment running unless you intend to replace it.

During setup, you can save `-CameraMacAddress` in place of `-CameraIP`. MAC lookup
first checks the Windows IPv4 neighbor cache. On a cache miss it can refresh
neighbors on a single connected private IPv4 subnet with a /24 through /30
prefix, then select only an exact match for the supplied MAC. This does not
require account credentials. If multiple eligible interfaces disagree, the
camera is on an isolated or larger network, or the lookup fails, check the
router client list. Use `./monai-preview.exe -camera-ip 192.0.2.10` for a one-time
override, replacing the example with the camera's current address.

When saving a MAC address, you can also supply `-CameraIPHint` with the camera's last known private IPv4 address. If the cache has no match, the launcher probes that one address and checks the cache again. It proceeds only if Windows reports exactly one address for the saved MAC.

After repeated failed connections with a MAC-based profile, the bridge checks
Windows for a reachable address for that MAC and, when possible, refreshes
neighbors on the local subnet. If the camera moved, the bridge reconnects to
the new address while the portal stays open. A saved IP or one-time IP override
continues to use the supplied address.

To save a corrected IP or switch to the camera's known MAC address, repeat the camera setup command with the new address and add `-UseSavedCredentials`. Use the same device ID, account UID and P2P skill. Setup checks both entries in Windows Credential Manager before saving the new profile, so you can keep the existing keys without entering them again.

If you already have authorized Tuya cloud access to this specific camera, you
can pipe a successful device-information response into the bridge's
`rtsp save-camera-local-key --device-id <id> --device-info-stdin` command.
It checks the returned ID and stores the LAN key in Windows Credential
Manager. Rerun camera setup to reuse the imported key. This method still requires a separately obtained camera media password
and the correct LAN address, account UID and P2P skill. Tuya cloud access
to an existing Monai-paired camera has yet to be verified. [Tuya device-information API](https://developer.tuya.com/en/docs/cloud/d00d20c097?id=Kag2xtiyewd3r)

To explicitly replace a saved credential, run the bundled bridge's
`rtsp save-camera-local-key --device-id <id>` or
`rtsp save-camera-password --prompt --device-id <id>` command. Both commands
accept the replacement with input hidden.

To troubleshoot individual components, start each service in a separate PowerShell session.

```powershell
# First session
.\start_runtime.ps1 -Service Media
# Second session
.\start_camera.ps1 -ProfileCameraIP '192.0.2.10'
# Third session
.\start_runtime.ps1 -Service Viewer -EnableLocalControls
```

`start_camera.ps1 -CheckOnly` verifies the profile and confirms both vault entries without opening a camera connection.

The launcher reports the camera feed separately from the viewer. **Camera feed ready** means MediaMTX reports an active camera stream. Check that video advances in the browser to confirm playback.

The viewer offers **Full resolution**, **Up to 1080p**, and **Up to 480p**. These settings apply to the current browser and leave camera source quality unchanged.

If the web viewer or camera bridge stops, the preview tries to restart that service while the other services continue running. After three failed attempts the preview exits and reports the failure. Press Ctrl+C to stop the launcher during a retry.

## Viewing from another device on the home network

Start the preview with the viewer PC's private IPv4 address and home subnet.
The launcher starts the local viewer and the read-only LAN viewer together.

```powershell
.\monai-preview.exe -lan-address 192.168.1.25 -lan-network 192.168.1.0/24
```

If the preview is already running, start the LAN viewer separately.

```powershell
.\start_runtime.ps1 -Service LanViewer -LanAddress 192.168.1.25 -LanNetwork 192.168.1.0/24
```

Open the URL printed by the script on another device on that subnet. Port
8767 provides live viewing without sign-in. The standalone preview keeps its
navigation on your LAN. Use the loopback viewer on the host PC for camera
controls. If your home DNS resolves a name to the viewer
PC, pass it as `-LanHostname` when starting the viewer separately. Windows firewall policy must allow the LAN
connection before other devices can connect. Stop the LAN viewer with Ctrl+C.

## Upgrade or remove the preview

Verify and extract the newer ZIP to a fresh folder, then run its runtime setup. In that folder, import the previous release's profile under the same Windows account.

```powershell
.\setup_camera.ps1 -ImportProfile 'C:\Path\To\Previous Preview\camera-settings.json'
```

Import checks that both camera credentials already exist in Windows Credential Manager. It saves only the connection settings and stops if the new folder already has a camera profile. To switch versions, stop the old launcher with Ctrl+C, then start the new one. Keep the old folder until playback is verified so you can switch back if needed.

To remove a preview, stop its launcher, move out any files you want to keep, and remove its extracted folder. The Windows vault entries are shared by previews using the same camera and user. Remove those entries in Credential Manager only when you no longer need them for any installation.
