param([Parameter(Mandatory)][string]$DeviceID)

$ErrorActionPreference = 'Stop'
$bridge = Join-Path $PSScriptRoot 'bridge/tuya-ipc-terminal/tuya-ipc-terminal.exe'

Push-Location $PSScriptRoot
try {
    & $bridge rtsp save-camera-local-key --device-id $DeviceID
    if ($LASTEXITCODE -ne 0) { throw 'The camera local key was not saved.' }
    & $bridge rtsp save-camera-password --prompt --device-id $DeviceID
    if ($LASTEXITCODE -ne 0) { throw 'The local key was saved. Run the media password command to finish provisioning.' }
    & $bridge rtsp check-camera-credentials --device-id $DeviceID
    if ($LASTEXITCODE -ne 0) { throw 'The Windows credential check did not pass.' }
} finally {
    Pop-Location
}
