[CmdletBinding(DefaultParameterSetName = 'Profile')]
param(
    [Parameter(Mandatory, ParameterSetName = 'Address')][ipaddress]$CameraIP,
    [Parameter(Mandatory, ParameterSetName = 'HardwareAddress')][string]$CameraMacAddress,
    [Parameter(ParameterSetName = 'HardwareAddress')][ipaddress]$CameraIPHint,
    [Parameter(Mandatory, ParameterSetName = 'Address')]
    [Parameter(Mandatory, ParameterSetName = 'HardwareAddress')][string]$DeviceID,
    [Parameter(Mandatory, ParameterSetName = 'Address')]
    [Parameter(Mandatory, ParameterSetName = 'HardwareAddress')][ValidateRange(1, 2147483647)][int]$P2PSkill,
    [Parameter(ParameterSetName = 'Profile')][switch]$CheckOnly,
    [Parameter(ParameterSetName = 'Profile')][ipaddress]$ProfileCameraIP,
    [ValidateSet(2, 4, 8)][int]$Clarity = 4
)

$ErrorActionPreference = 'Stop'
$fromProfile = $PSCmdlet.ParameterSetName -eq 'Profile'
if ($fromProfile) {
    $profilePath = Join-Path $PSScriptRoot 'camera-settings.json'
    if (-not (Test-Path -LiteralPath $profilePath -PathType Leaf)) { throw 'Run .\setup_camera.ps1 to find or enter your camera address and set up the profile.' }
    try {
        $settings = Get-Content -LiteralPath $profilePath -Raw | ConvertFrom-Json
    } catch {
        throw 'Unable to read the saved camera profile. Run camera setup or import a verified profile.'
    }
    if ($settings.deviceId -isnot [string] -or [string]::IsNullOrWhiteSpace($settings.deviceId) -or
        $settings.accountUid -isnot [string] -or [string]::IsNullOrWhiteSpace($settings.accountUid) -or
        ([bool]$settings.cameraIp -eq [bool]$settings.cameraMacAddress)) {
        throw 'Invalid camera profile. Supply a device, account, and exactly one camera address through setup.'
    }
    $skill = 0
    if (-not [int]::TryParse([string]$settings.p2pSkill, [ref]$skill) -or $skill -lt 1) {
        throw 'Invalid camera P2P skill in the saved profile. Run camera setup with a supported positive integer.'
    }
    $DeviceID = $settings.deviceId
    $P2PSkill = $skill
    $CameraMacAddress = $settings.cameraMacAddress
    if ($settings.cameraIp) { $CameraIP = [ipaddress]$settings.cameraIp }
    if ($ProfileCameraIP) {
        $CameraIP = $ProfileCameraIP
        $CameraMacAddress = $null
    }
}
if ($CameraMacAddress) {
    $lookup = @{ MacAddress = $CameraMacAddress; ProbeLocalSubnet = $true; PrivateOnly = $true }
    if ($fromProfile -and $settings.PSObject.Properties['cameraIpHint']) {
        $parsedHint = $null
        if ($settings.cameraIpHint -isnot [string] -or -not [ipaddress]::TryParse($settings.cameraIpHint, [ref]$parsedHint)) {
            throw 'The camera IP hint must be a private IPv4 address.'
        }
        $CameraIPHint = $parsedHint
    }
    if ($CameraIPHint) { $lookup.CameraIPHint = $CameraIPHint }
    $CameraIP = [ipaddress](& "$PSScriptRoot\scripts\find_camera_address.ps1" @lookup)
}
if ($CameraIP.AddressFamily -ne [System.Net.Sockets.AddressFamily]::InterNetwork) {
    throw 'Enter the paired camera IPv4 address.'
}
if (-not $fromProfile -and -not $env:MONAI_ACCOUNT_UID) { throw 'Set MONAI_ACCOUNT_UID for the paired camera account in this session.' }

$bridge = Join-Path $PSScriptRoot 'bridge/tuya-ipc-terminal/tuya-ipc-terminal.exe'
$originalUID = $env:MONAI_ACCOUNT_UID
$originalKey = $env:MONAI_CAMERA_LOCAL_KEY
$originalPassword = $env:MONAI_CAMERA_PASSWORD
Push-Location $PSScriptRoot
try {
    if ($fromProfile) {
        & $bridge rtsp check-camera-credentials --device-id $DeviceID
        if ($LASTEXITCODE -ne 0) { throw 'The Windows credentials for this camera are incomplete. Run camera setup.' }
        if ($CheckOnly) { return }
        $env:MONAI_ACCOUNT_UID = $settings.accountUid
        $env:MONAI_CAMERA_LOCAL_KEY = $null
        $env:MONAI_CAMERA_PASSWORD = $null
    }
    $connection = @('--camera-ip', $CameraIP.IPAddressToString, '--device-id', $DeviceID,
        '--p2p-skill', $P2PSkill, '--clarity', $Clarity)
    if ($CameraMacAddress) { $connection += '--camera-mac', $CameraMacAddress }
    & $bridge rtsp lan-start @connection
    if ($LASTEXITCODE -ne 0) { throw "Monai bridge exited with code $LASTEXITCODE." }
} finally {
    $env:MONAI_ACCOUNT_UID = $originalUID
    $env:MONAI_CAMERA_LOCAL_KEY = $originalKey
    $env:MONAI_CAMERA_PASSWORD = $originalPassword
    Pop-Location
}
