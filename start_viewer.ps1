[CmdletBinding()]
param(
    [switch]$Remote,
    [switch]$RemoteControls,
    [string]$LanAddress,
    [string]$LanNetwork,
    [string]$CameraIP,
    [string]$Binary = (Join-Path $PSScriptRoot 'bridge/tuya-ipc-terminal/tuya-ipc-terminal.exe'),
    [ValidateSet('h264_amf', 'libx264')][string]$TimedEncoder = 'h264_amf'
)
$ErrorActionPreference = 'Stop'
$root = Join-Path $env:LOCALAPPDATA 'Monai-RTC'
$server = Join-Path $PSScriptRoot 'src/web_portal.py'
$encoderArgs = @('--timed-encoder', $TimedEncoder)
if ($RemoteControls -and -not $Remote) { throw 'RemoteControls requires Remote.' }
if ($LanAddress -or $LanNetwork) {
    if ($Remote -or $CameraIP -or -not $LanAddress -or -not $LanNetwork) {
        throw 'LAN mode requires both LAN arguments and uses a separate read-only listener.'
    }
    & python.exe $server --port 8767 --lan-address $LanAddress --lan-network $LanNetwork @encoderArgs
} elseif ($Remote) {
    if ($CameraIP) { throw 'The remote viewer uses the existing loopback bridge.' }
    $settings = Get-Content -Raw -LiteralPath (Join-Path $root 'web-access.json') | ConvertFrom-Json
    $python = Join-Path $root 'viewer-env/Scripts/python.exe'
    $viewerArgs = @('--port','8766','--access-team',$settings.team,'--access-audience',$settings.audience)
    if ($RemoteControls) { $viewerArgs += '--access-controls' }
    & $python $server @viewerArgs @encoderArgs
} elseif ($CameraIP) {
    & python.exe $server --port 8765 --camera-ip $CameraIP --binary $Binary @encoderArgs
} else {
    & python.exe $server --port 8765 @encoderArgs
}
if ($LASTEXITCODE -ne 0) { throw "Viewer stopped with exit code $LASTEXITCODE." }
