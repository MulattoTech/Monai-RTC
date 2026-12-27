[CmdletBinding(DefaultParameterSetName = 'Address')]
param(
    [Parameter(Mandatory, ParameterSetName = 'Address')][ipaddress]$CameraIP,
    [Parameter(Mandatory, ParameterSetName = 'HardwareAddress')][string]$CameraMacAddress,
    [Parameter(Mandatory)][string]$DeviceID,
    [Parameter(Mandatory)][ValidateRange(1, 2147483647)][int]$P2PSkill,
    [ValidateSet(2, 4, 8)][int]$Clarity = 4
)

$ErrorActionPreference = 'Stop'
if ($PSCmdlet.ParameterSetName -eq 'HardwareAddress') {
    $CameraIP = [ipaddress](& "$PSScriptRoot\scripts\find_camera_address.ps1" -MacAddress $CameraMacAddress)
}
if ($CameraIP.AddressFamily -ne [System.Net.Sockets.AddressFamily]::InterNetwork) {
    throw 'Enter the paired camera IPv4 address.'
}
if (-not $env:MONAI_ACCOUNT_UID) { throw 'Set MONAI_ACCOUNT_UID for the paired camera account in this session.' }

Push-Location $PSScriptRoot
try {
    & "$PSScriptRoot\bridge\tuya-ipc-terminal\tuya-ipc-terminal.exe" rtsp lan-start `
        --camera-ip $CameraIP.IPAddressToString --device-id $DeviceID --p2p-skill $P2PSkill --clarity $Clarity
    if ($LASTEXITCODE -ne 0) { throw "Monai bridge exited with code $LASTEXITCODE." }
} finally {
    Pop-Location
}
