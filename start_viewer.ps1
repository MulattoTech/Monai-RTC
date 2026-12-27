[CmdletBinding()]
param(
    [switch]$Remote,
    [string]$LanAddress,
    [string]$LanNetwork,
    [string]$CameraIP,
    [string]$Binary = (Join-Path $PSScriptRoot 'bridge/tuya-ipc-terminal/tuya-ipc-terminal.exe')
)
$ErrorActionPreference = 'Stop'
$root = Join-Path $env:LOCALAPPDATA 'Monai-RTC'
$server = Join-Path $PSScriptRoot 'src/web_portal.py'
if ($LanAddress -or $LanNetwork) {
    if ($Remote -or $CameraIP -or -not $LanAddress -or -not $LanNetwork) {
        throw 'LAN mode requires both LAN arguments and uses a separate read-only listener.'
    }
    & python.exe $server --port 8767 --lan-address $LanAddress --lan-network $LanNetwork
} elseif ($Remote) {
    if ($CameraIP) { throw 'The remote viewer cannot control the camera.' }
    $settings = Get-Content -Raw -LiteralPath (Join-Path $root 'web-access.json') | ConvertFrom-Json
    $python = Join-Path $root 'viewer-env/Scripts/python.exe'
    & $python $server --port 8766 --access-team $settings.team --access-audience $settings.audience
} elseif ($CameraIP) {
    & python.exe $server --port 8765 --camera-ip $CameraIP --binary $Binary
} else {
    & python.exe $server --port 8765
}
if ($LASTEXITCODE -ne 0) { throw "Viewer stopped with exit code $LASTEXITCODE." }
