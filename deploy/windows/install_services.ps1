# [AI-CONTRIBUTION]
# Agent / Persona: Codex
# Model: gpt-6.1-sol
# Date: 2026-10-07
# Task / Issue: #7
# Objective: Install MediaMTX and Monai-RTC as restartable Windows services.

[CmdletBinding()]
param(
    [string]$RepoRoot = (Resolve-Path (Join-Path $PSScriptRoot '..\..')).Path
)

$ErrorActionPreference = 'Stop'
$serviceDir = Join-Path $RepoRoot 'services'
$logsDir = Join-Path $RepoRoot 'logs'
$winswSource = Join-Path $RepoRoot 'tools\WinSW-x64.exe'
$mediaMTX = Join-Path $RepoRoot 'mediamtx.exe'
$bridge = Join-Path $RepoRoot 'bridge\tuya-ipc-terminal\tuya-ipc-terminal.exe'

$identity = [Security.Principal.WindowsIdentity]::GetCurrent()
$principal = [Security.Principal.WindowsPrincipal]::new($identity)
if (-not $principal.IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)) {
    throw 'Run this script from an elevated PowerShell session.'
}
foreach ($path in @($winswSource, $mediaMTX, $bridge)) {
    if (-not (Test-Path -LiteralPath $path -PathType Leaf)) {
        throw "Required file is missing: $path"
    }
}
if ([string]::IsNullOrWhiteSpace([Environment]::GetEnvironmentVariable('MONAI_ACCOUNT_UID', 'Machine'))) {
    throw 'Configure MONAI_ACCOUNT_UID in the machine environment before installing the services.'
}
$localKey = [Environment]::GetEnvironmentVariable('MONAI_CAMERA_LOCAL_KEY', 'Machine')
if ([string]::IsNullOrWhiteSpace($localKey)) {
    throw 'Configure MONAI_CAMERA_LOCAL_KEY in the machine environment before installing the services.'
}
if ([System.Text.Encoding]::UTF8.GetByteCount($localKey) -ne 16) {
    throw 'MONAI_CAMERA_LOCAL_KEY must contain exactly 16 UTF-8 bytes before installing the services.'
}
$p2pSkillText = [Environment]::GetEnvironmentVariable('MONAI_CAMERA_P2P_SKILL', 'Machine')
[int]$p2pSkill = 0
if (-not [int]::TryParse($p2pSkillText, [ref]$p2pSkill) -or $p2pSkill -le 0) {
    throw 'Configure MONAI_CAMERA_P2P_SKILL as the positive target-camera value in the machine environment before installing the services.'
}

New-Item -ItemType Directory -Force -Path $serviceDir, (Join-Path $logsDir 'mediamtx'), (Join-Path $logsDir 'bridge') | Out-Null
Copy-Item -LiteralPath $winswSource -Destination (Join-Path $serviceDir 'MonaiMediaMTX.exe') -Force
Copy-Item -LiteralPath $winswSource -Destination (Join-Path $serviceDir 'MonaiRTC.exe') -Force
Copy-Item -LiteralPath (Join-Path $PSScriptRoot 'MonaiMediaMTX.xml') -Destination (Join-Path $serviceDir 'MonaiMediaMTX.xml') -Force
Copy-Item -LiteralPath (Join-Path $PSScriptRoot 'MonaiRTC.xml') -Destination (Join-Path $serviceDir 'MonaiRTC.xml') -Force

Push-Location $serviceDir
try {
    & (Join-Path $serviceDir 'MonaiMediaMTX.exe') install
    if ($LASTEXITCODE -ne 0) { throw 'WinSW failed to install the MediaMTX service.' }
    & (Join-Path $serviceDir 'MonaiRTC.exe') install
    if ($LASTEXITCODE -ne 0) { throw 'WinSW failed to install the Monai-RTC service.' }
} finally {
    Pop-Location
}

& sc.exe config MonaiMediaMTX start= auto | Out-Null
if ($LASTEXITCODE -ne 0) { throw 'Could not configure MediaMTX for automatic startup.' }
& sc.exe config MonaiRTC start= auto depend= MonaiMediaMTX | Out-Null
if ($LASTEXITCODE -ne 0) { throw 'Could not configure Monai-RTC startup and MediaMTX dependency.' }
& sc.exe start MonaiMediaMTX | Out-Null
if ($LASTEXITCODE -ne 0) { throw 'Could not start the MediaMTX service.' }
& sc.exe start MonaiRTC | Out-Null
if ($LASTEXITCODE -ne 0) { throw 'Could not start the Monai-RTC service.' }

Write-Output 'Installed and started MonaiMediaMTX and MonaiRTC. Service logs are under the repository logs directory.'
