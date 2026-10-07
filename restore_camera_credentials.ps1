# [AI-CONTRIBUTION]
# Agent / Persona: Codex
# Model: GPT-6
# Date: 2026-10-07
# Task / Issue: #1
# Objective: Restore owner-authorized private camera credentials without logging them.
[CmdletBinding()]
param([string]$CredentialPath = (Join-Path $PSScriptRoot 'private\camera-credentials.json'))

$ErrorActionPreference = 'Stop'
$config = Get-Content -Raw -LiteralPath $CredentialPath | ConvertFrom-Json
if ($config.schema -ne 'monai.camera-recovery/v1' -or
    $config.deviceId -ne 'ebbf5f6d98fba329a5ia3j' -or
    [Text.Encoding]::UTF8.GetByteCount([string]$config.localKey) -ne 16 -or
    [Text.Encoding]::UTF8.GetByteCount([string]$config.cameraPassword) -notin 1..63) {
    throw 'The private camera recovery file is invalid or belongs to another device.'
}
$binary = Join-Path $PSScriptRoot 'bridge\tuya-ipc-terminal\tuya-ipc-terminal.exe'
if (-not (Test-Path -LiteralPath $binary)) { throw 'Build the native bridge before restoring credentials.' }
$previousPassword = $env:MONAI_CAMERA_PASSWORD
try {
    $env:MONAI_CAMERA_PASSWORD = [string]$config.cameraPassword
    & $binary rtsp save-camera-password --device-id $config.deviceId
    if ($LASTEXITCODE -ne 0) { throw 'Windows camera credential provisioning failed.' }
    $settings = @{
        MONAI_CAMERA_LOCAL_KEY = [string]$config.localKey
        MONAI_ACCOUNT_UID = [string]$config.accountUid
        MONAI_CAMERA_P2P_SKILL = [string]$config.p2pSkill
        MONAI_MOTO_ID = [string]$config.motoIdHint
    }
    foreach ($entry in $settings.GetEnumerator()) {
        [Environment]::SetEnvironmentVariable($entry.Key, $entry.Value, 'User')
        [Environment]::SetEnvironmentVariable($entry.Key, $entry.Value, 'Process')
    }
} finally {
    $env:MONAI_CAMERA_PASSWORD = $previousPassword
    $config = $null
}
Write-Output 'Camera credentials restored for the current Windows user; values were not displayed.'
