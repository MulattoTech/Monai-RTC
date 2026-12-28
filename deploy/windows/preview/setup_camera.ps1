[CmdletBinding(DefaultParameterSetName = 'Credentials')]
param(
    [Parameter(Mandatory, ParameterSetName = 'Credentials')]
    [Parameter(Mandatory, ParameterSetName = 'Address')]
    [Parameter(Mandatory, ParameterSetName = 'HardwareAddress')]
    [ValidateNotNullOrEmpty()][string]$DeviceID,
    [Parameter(Mandatory, ParameterSetName = 'Address')][ipaddress]$CameraIP,
    [Parameter(Mandatory, ParameterSetName = 'HardwareAddress')]
    [Parameter(Mandatory, ParameterSetName = 'Discovery')]
    [string]$CameraMacAddress,
    [Parameter(ParameterSetName = 'HardwareAddress')]
    [Parameter(ParameterSetName = 'Discovery')][ipaddress]$CameraIPHint,
    [Parameter(Mandatory, ParameterSetName = 'Discovery')][switch]$DiscoverAddress,
    [Parameter(Mandatory, ParameterSetName = 'Address')]
    [Parameter(Mandatory, ParameterSetName = 'HardwareAddress')]
    [ValidateNotNullOrEmpty()][string]$AccountUID,
    [Parameter(Mandatory, ParameterSetName = 'Address')]
    [Parameter(Mandatory, ParameterSetName = 'HardwareAddress')]
    [ValidateRange(1, 2147483647)][int]$P2PSkill,
    [Parameter(ParameterSetName = 'Address')]
    [Parameter(ParameterSetName = 'HardwareAddress')]
    [switch]$UseSavedCredentials,
    [Parameter(Mandatory, ParameterSetName = 'Import')]
    [ValidateNotNullOrEmpty()][string]$ImportProfile
)

$ErrorActionPreference = 'Stop'
if ($DiscoverAddress) {
    $lookup = @{ MacAddress = $CameraMacAddress; ProbeLocalSubnet = $true }
    if ($CameraIPHint) { $lookup.CameraIPHint = $CameraIPHint }
    & "$PSScriptRoot\scripts\find_camera_address.ps1" @lookup
    return
}
$bridge = Join-Path $PSScriptRoot 'bridge/tuya-ipc-terminal/tuya-ipc-terminal.exe'
$profilePath = Join-Path $PSScriptRoot 'camera-settings.json'
$saveProfile = $PSCmdlet.ParameterSetName -ne 'Credentials'
$importing = $PSCmdlet.ParameterSetName -eq 'Import'
if ($importing) {
    if (Test-Path -LiteralPath $profilePath) { throw 'Import requires a fresh folder without a camera profile.' }
    try {
        $data = Get-Content -LiteralPath $ImportProfile -Raw | ConvertFrom-Json
    } catch {
        throw 'Unable to read the previous camera profile.'
    }
    $fields = @($data.PSObject.Properties.Name)
    $addressField = if ($fields -ccontains 'cameraIp') { 'cameraIp' } else { 'cameraMacAddress' }
    $required = @('deviceId', 'accountUid', 'p2pSkill', $addressField)
    if ($addressField -eq 'cameraMacAddress' -and $fields -ccontains 'cameraIpHint') {
        $required += 'cameraIpHint'
        $parsedHint = $null
        if ($data.cameraIpHint -isnot [string] -or -not [ipaddress]::TryParse($data.cameraIpHint, [ref]$parsedHint)) {
            throw 'The camera IP hint must be a private IPv4 address.'
        }
        $CameraIPHint = $parsedHint
    }
    $skill = 0
    if ($fields.Count -ne $required.Count -or @($required | Where-Object { $fields -cnotcontains $_ }).Count -gt 0 -or
        $data.deviceId -isnot [string] -or [string]::IsNullOrWhiteSpace($data.deviceId) -or
        $data.accountUid -isnot [string] -or $data.$addressField -isnot [string] -or
        -not [int]::TryParse([string]$data.p2pSkill, [ref]$skill) -or $skill -lt 1) {
        throw 'The previous camera profile is invalid.'
    }
    $DeviceID = $data.deviceId
    $AccountUID = $data.accountUid
    $P2PSkill = $skill
    if ($addressField -eq 'cameraIp') {
        $parsedIP = $null
        if (-not [ipaddress]::TryParse($data.cameraIp, [ref]$parsedIP)) { throw 'Enter the paired camera IPv4 address.' }
        $CameraIP = $parsedIP
    } else {
        $CameraMacAddress = $data.cameraMacAddress
    }
}
if ($CameraIP -and $CameraIP.AddressFamily -ne [System.Net.Sockets.AddressFamily]::InterNetwork) {
    throw 'Enter the paired camera IPv4 address.'
}
if ($CameraIPHint -and $CameraIPHint.IPAddressToString -notmatch '^(?:10\.|172\.(?:1[6-9]|2[0-9]|3[01])\.|192\.168\.)') {
    throw 'The camera IP hint must be a private IPv4 address.'
}
if (($importing -and $addressField -eq 'cameraMacAddress') -or $PSCmdlet.ParameterSetName -eq 'HardwareAddress') {
    if ($CameraMacAddress -notmatch '^(?:[0-9A-Fa-f]{12}|(?:[0-9A-Fa-f]{2}-){5}[0-9A-Fa-f]{2}|(?:[0-9A-Fa-f]{2}:){5}[0-9A-Fa-f]{2})$') {
        throw 'Enter the paired camera MAC address.'
    }
    $normalizedMac = $CameraMacAddress -replace '[:-]'
    if ($normalizedMac -eq '000000000000' -or [Convert]::ToInt32($normalizedMac.Substring(0, 2), 16) % 2 -ne 0) {
        throw 'Enter the unicast hardware address of your camera.'
    }
}
if ($saveProfile -and [string]::IsNullOrWhiteSpace($AccountUID)) { throw 'Enter the camera account UID.' }

Push-Location $PSScriptRoot
try {
    if (-not ($UseSavedCredentials -or $importing)) {
        & $bridge rtsp save-camera-local-key --device-id $DeviceID --if-missing
        if ($LASTEXITCODE -ne 0) { throw 'The camera local key could not be provisioned.' }
        & $bridge rtsp save-camera-password --prompt --device-id $DeviceID --if-missing
        if ($LASTEXITCODE -ne 0) { throw 'The camera media password could not be provisioned. Run setup again to resume.' }
    }
    & $bridge rtsp check-camera-credentials --device-id $DeviceID
    if ($LASTEXITCODE -ne 0) { throw 'Both camera credentials must be saved for this device and Windows user.' }
    if ($saveProfile) {
        $pending = Join-Path $PSScriptRoot ('.camera-settings-' + [guid]::NewGuid().ToString('N') + '.tmp')
        try {
            $settings = [ordered]@{ deviceId = $DeviceID; accountUid = $AccountUID; p2pSkill = $P2PSkill }
            if ($CameraIP) { $settings['cameraIp'] = $CameraIP.IPAddressToString }
            else {
                $settings['cameraMacAddress'] = $CameraMacAddress
                if ($CameraIPHint) { $settings['cameraIpHint'] = $CameraIPHint.IPAddressToString }
            }
            $settings | ConvertTo-Json | Set-Content -LiteralPath $pending -Encoding UTF8
            if (-not $importing -and [IO.File]::Exists($profilePath)) { [IO.File]::Replace($pending, $profilePath, [NullString]::Value) }
            else { [IO.File]::Move($pending, $profilePath) }
            Write-Host 'Camera settings saved. Run .\start_camera.ps1 to reuse this profile.'
        } finally {
            if ([IO.File]::Exists($pending)) { [IO.File]::Delete($pending) }
        }
    }
} finally {
    Pop-Location
}
