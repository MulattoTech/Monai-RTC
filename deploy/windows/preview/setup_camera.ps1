[CmdletBinding(DefaultParameterSetName = 'Guided')]
param(
    [Parameter(ParameterSetName = 'Guided')][switch]$Guided,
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
$privateIPv4 = '^(?:10\.|172\.(?:1[6-9]|2[0-9]|3[01])\.|192\.168\.)'
$creating = $PSCmdlet.ParameterSetName -eq 'Guided'
if ($creating) {
    if (Test-Path -LiteralPath $profilePath) {
        throw 'A camera profile already exists. Use start_camera.ps1 or run explicit camera setup with the updated values.'
    }

    $location = @{}
    $mac = (Read-Host 'Camera MAC from the label or router (Enter to use an IP address)').Trim()
    if ($mac) {
        try {
            $found = & "$PSScriptRoot\scripts\find_camera_address.ps1" -MacAddress $mac -ProbeLocalSubnet
            $candidate = [ipaddress]$found
            if ($candidate.IPAddressToString -notmatch $privateIPv4) { throw 'Camera address is outside the private LAN.' }
            $location = @{ CameraMacAddress = $mac; CameraIPHint = $candidate }
        } catch {
            Write-Host 'No single address could be confirmed for that MAC. Enter the current IP from your router.'
        }
    }
    if ($location.Count -eq 0) {
        $manual = (Read-Host 'Camera IPv4 address').Trim()
        $ip = $null
        if (-not [ipaddress]::TryParse($manual, [ref]$ip) -or
            $ip.IPAddressToString -ne $manual -or $manual -notmatch $privateIPv4) {
            throw 'Enter the paired camera private IPv4 address.'
        }
        $location = @{ CameraIP = $ip }
    }

    Write-Host 'Use the device ID, account UID and P2P skill from your authorized camera provisioning source.'
    $device = (Read-Host 'Camera device ID').Trim()
    $account = (Read-Host 'Camera account UID').Trim()
    $skillText = (Read-Host 'Camera P2P skill').Trim()
    $confirmedSkill = 0
    if (-not $device -or -not $account -or -not [int]::TryParse($skillText, [ref]$confirmedSkill) -or $confirmedSkill -lt 1) {
        throw 'A device ID, account UID and positive camera P2P skill are required.'
    }
    $selectedAddress = if ($location.CameraIPHint) { $location.CameraIPHint } else { $location.CameraIP }
    if ((Read-Host "Set up device $device at ${selectedAddress}? [y/N]").Trim() -notmatch '^(y|yes)$') {
        Write-Host 'Camera setup canceled.'
        return
    }
    $DeviceID = $device
    $AccountUID = $account
    $P2PSkill = $confirmedSkill
    $CameraIP = $location.CameraIP
    $CameraMacAddress = $location.CameraMacAddress
    $CameraIPHint = $location.CameraIPHint
}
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
if ($CameraIPHint -and $CameraIPHint.IPAddressToString -notmatch $privateIPv4) {
    throw 'The camera IP hint must be a private IPv4 address.'
}
if ($CameraMacAddress -or ($importing -and $addressField -eq 'cameraMacAddress') -or $PSCmdlet.ParameterSetName -eq 'HardwareAddress') {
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
            if (-not $creating -and -not $importing -and [IO.File]::Exists($profilePath)) { [IO.File]::Replace($pending, $profilePath, [NullString]::Value) }
            else { [IO.File]::Move($pending, $profilePath) }
            Write-Host 'Camera settings saved. Run .\start_camera.ps1 to reuse this profile.'
        } finally {
            if ([IO.File]::Exists($pending)) { [IO.File]::Delete($pending) }
        }
    }
} finally {
    Pop-Location
}
