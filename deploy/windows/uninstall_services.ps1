# [AI-CONTRIBUTION]
# Agent / Persona: Codex
# Model: gpt-6.1-sol
# Date: 2026-10-07
# Task / Issue: #7
# Objective: Stop and remove the Monai-RTC Windows services.

[CmdletBinding()]
param(
    [string]$RepoRoot = (Resolve-Path (Join-Path $PSScriptRoot '..\..')).Path
)

$ErrorActionPreference = 'Stop'
$serviceDir = Join-Path $RepoRoot 'services'
$identity = [Security.Principal.WindowsIdentity]::GetCurrent()
$principal = [Security.Principal.WindowsPrincipal]::new($identity)
if (-not $principal.IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)) {
    throw 'Run this script from an elevated PowerShell session.'
}

foreach ($name in @('MonaiRTC', 'MonaiMediaMTX')) {
    $wrapper = Join-Path $serviceDir "$name.exe"
    if (Test-Path -LiteralPath $wrapper -PathType Leaf) {
        & $wrapper stop
        if ($LASTEXITCODE -ne 0) { throw "WinSW failed to stop service $name." }
        & $wrapper uninstall
        if ($LASTEXITCODE -ne 0) { throw "WinSW failed to uninstall service $name." }
    }
}
Write-Output 'Stopped and removed MonaiRTC and MonaiMediaMTX. Log files were preserved.'
