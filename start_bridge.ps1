# [AI-CONTRIBUTION]
# Agent / Persona: Codex
# Model: GPT-6
# Date: 2026-10-07
# Task / Issue: #1, #2
# Objective: Launch verified native LAN media using protected local credentials.
param(
    [string]$CameraIP = '192.168.1.209',
    [string]$DeviceID = 'ebbf5f6d98fba329a5ia3j',
    [ValidateRange(1, 2147483647)][int]$P2PSkill = 1603,
    [ValidateSet('lan', 'mqtt')][string]$Signaling = 'lan',
    [ValidateSet(2, 4, 8)][int]$Clarity = 8,
    [string]$CameraMacAddress
)

$ErrorActionPreference = 'Stop'
if ($CameraMacAddress -and -not $PSBoundParameters.ContainsKey('CameraIP')) {
    if (-not $PSBoundParameters.ContainsKey('DeviceID') -or -not $PSBoundParameters.ContainsKey('P2PSkill')) {
        throw 'Supply the device ID and P2P skill for the camera when using -CameraMacAddress.'
    }
    $CameraIP = & "$PSScriptRoot\scripts\find_camera_address.ps1" -MacAddress $CameraMacAddress
}
foreach ($name in @('MONAI_CAMERA_LOCAL_KEY', 'MONAI_ACCOUNT_UID',
        'MONAI_MOTO_ID', 'MONAI_MQTT_BROKER_URL', 'MONAI_MQTT_CLIENT_ID',
        'MONAI_MQTT_USERNAME', 'MONAI_MQTT_PASSWORD')) {
    if (-not [Environment]::GetEnvironmentVariable($name, 'Process')) {
        [Environment]::SetEnvironmentVariable($name, [Environment]::GetEnvironmentVariable($name, 'User'), 'Process')
    }
}

Push-Location $PSScriptRoot
try {
    & "$PSScriptRoot\bridge\tuya-ipc-terminal\tuya-ipc-terminal.exe" rtsp lan-start `
        --signaling $Signaling `
        --clarity $Clarity `
        --camera-ip $CameraIP `
        --device-id $DeviceID `
        --p2p-skill $P2PSkill
    if ($LASTEXITCODE -ne 0) { throw "Monai bridge exited with code $LASTEXITCODE." }
} finally {
    Pop-Location
}
