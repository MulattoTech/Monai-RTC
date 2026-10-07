# [AI-CONTRIBUTION]
# Agent / Persona: Codex
# Model: GPT-6
# Date: 2026-10-07
# Task / Issue: Browser compatibility
# Objective: Install the tracked camera page in the existing local home portal.
param([string]$PortalDirectory = 'C:\Users\Dylan\home-portal')
$ErrorActionPreference = 'Stop'
if (-not (Test-Path -LiteralPath $PortalDirectory -PathType Container)) { throw 'Home portal directory does not exist.' }
$destination = Join-Path $PortalDirectory 'camera.html'
$backup = Join-Path $PortalDirectory 'camera.pre-monai-rtc.html'
if ((Test-Path -LiteralPath $destination) -and -not (Test-Path -LiteralPath $backup)) {
    Copy-Item -LiteralPath $destination -Destination $backup
}
Copy-Item -LiteralPath (Join-Path $PSScriptRoot 'web\camera.html') -Destination $destination -Force
Write-Output 'Installed camera page with full-resolution and 480p H264 playback.'
