# [AI-CONTRIBUTION]
# Agent / Persona: Codex
# Model: GPT-6
# Date: 2026-10-07
# Task / Issue: #1, #2
# Objective: Launch MQTT signaling and native LAN media using local session inputs.
param(
    [string]$CameraIP = '192.168.1.209',
    [string]$DeviceID = 'ebbf5f6d98fba329a5ia3j',
    [ValidateRange(1, 2147483647)][int]$P2PSkill = 1603
)

$ErrorActionPreference = 'Stop'
foreach ($name in @('MONAI_CAMERA_LOCAL_KEY', 'MONAI_CAMERA_PASSWORD', 'MONAI_ACCOUNT_UID',
        'MONAI_MOTO_ID', 'MONAI_MQTT_BROKER_URL', 'MONAI_MQTT_CLIENT_ID',
        'MONAI_MQTT_USERNAME', 'MONAI_MQTT_PASSWORD')) {
    if (-not [Environment]::GetEnvironmentVariable($name, 'Process')) {
        [Environment]::SetEnvironmentVariable($name, [Environment]::GetEnvironmentVariable($name, 'User'), 'Process')
    }
}
foreach ($name in @('MONAI_CAMERA_LOCAL_KEY', 'MONAI_CAMERA_PASSWORD')) {
    if (-not [Environment]::GetEnvironmentVariable($name, 'Process')) {
        throw "Missing $name. Provision this camera's paired Monai session locally; do not paste secrets in chat or command arguments."
    }
}

Push-Location $PSScriptRoot
try {
    & "$PSScriptRoot\bridge\tuya-ipc-terminal\tuya-ipc-terminal.exe" rtsp lan-start `
        --signaling mqtt `
        --camera-ip $CameraIP `
        --device-id $DeviceID `
        --p2p-skill $P2PSkill
    if ($LASTEXITCODE -ne 0) { throw "Monai bridge exited with code $LASTEXITCODE." }
} finally {
    Pop-Location
}
