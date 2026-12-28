[CmdletBinding(DefaultParameterSetName = 'Credentials')]
param(
    [Parameter(Mandatory)][ValidateNotNullOrEmpty()][string]$DeviceID,
    [Parameter(Mandatory, ParameterSetName = 'Address')][ipaddress]$CameraIP,
    [Parameter(Mandatory, ParameterSetName = 'HardwareAddress')]
    [ValidatePattern('^(?:[0-9A-Fa-f]{12}|(?:[0-9A-Fa-f]{2}-){5}[0-9A-Fa-f]{2}|(?:[0-9A-Fa-f]{2}:){5}[0-9A-Fa-f]{2})$')]
    [string]$CameraMacAddress,
    [Parameter(Mandatory, ParameterSetName = 'Address')]
    [Parameter(Mandatory, ParameterSetName = 'HardwareAddress')]
    [ValidateNotNullOrEmpty()][string]$AccountUID,
    [Parameter(Mandatory, ParameterSetName = 'Address')]
    [Parameter(Mandatory, ParameterSetName = 'HardwareAddress')]
    [ValidateRange(1, 2147483647)][int]$P2PSkill,
    [Parameter(ParameterSetName = 'Address')]
    [Parameter(ParameterSetName = 'HardwareAddress')]
    [switch]$UseSavedCredentials
)

$ErrorActionPreference = 'Stop'
$bridge = Join-Path $PSScriptRoot 'bridge/tuya-ipc-terminal/tuya-ipc-terminal.exe'
$saveProfile = $PSCmdlet.ParameterSetName -ne 'Credentials'
if ($CameraIP -and $CameraIP.AddressFamily -ne [System.Net.Sockets.AddressFamily]::InterNetwork) {
    throw 'Enter the paired camera IPv4 address.'
}
if ($saveProfile -and [string]::IsNullOrWhiteSpace($AccountUID)) { throw 'Enter the camera account UID.' }

Push-Location $PSScriptRoot
try {
    if (-not $UseSavedCredentials) {
        & $bridge rtsp save-camera-local-key --device-id $DeviceID
        if ($LASTEXITCODE -ne 0) { throw 'The camera local key was not saved.' }
        & $bridge rtsp save-camera-password --prompt --device-id $DeviceID
        if ($LASTEXITCODE -ne 0) { throw 'The local key was saved. Run the media password command to finish provisioning.' }
    }
    & $bridge rtsp check-camera-credentials --device-id $DeviceID
    if ($LASTEXITCODE -ne 0) { throw 'Both camera credentials must be saved for this device and Windows user.' }
    if ($saveProfile) {
        $profilePath = Join-Path $PSScriptRoot 'camera-settings.json'
        $pending = Join-Path $PSScriptRoot ('.camera-settings-' + [guid]::NewGuid().ToString('N') + '.tmp')
        try {
            $settings = [ordered]@{ deviceId = $DeviceID; accountUid = $AccountUID; p2pSkill = $P2PSkill }
            if ($CameraIP) { $settings['cameraIp'] = $CameraIP.IPAddressToString }
            else { $settings['cameraMacAddress'] = $CameraMacAddress }
            $settings | ConvertTo-Json | Set-Content -LiteralPath $pending -Encoding UTF8
            if ([IO.File]::Exists($profilePath)) { [IO.File]::Replace($pending, $profilePath, [NullString]::Value) }
            else { [IO.File]::Move($pending, $profilePath) }
            Write-Host 'Camera settings saved. Run .\start_camera.ps1 to reuse this profile.'
        } finally {
            if ([IO.File]::Exists($pending)) { [IO.File]::Delete($pending) }
        }
    }
} finally {
    Pop-Location
}
