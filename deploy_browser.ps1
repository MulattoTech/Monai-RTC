# [AI-CONTRIBUTION]
# Agent / Persona: Codex
# Model: GPT-6
# Date: 2026-10-07
# Task / Issue: Browser compatibility
# Objective: Install the tracked camera page in the existing local home portal.
param([string]$PortalDirectory = 'C:\Users\Dylan\home-portal')
$ErrorActionPreference = 'Stop'
if (-not (Test-Path -LiteralPath $PortalDirectory -PathType Container)) { throw 'Home portal directory does not exist.' }
$sourceDir = Join-Path $PSScriptRoot 'web'
Get-ChildItem -Path $sourceDir | ForEach-Object {
    Copy-Item -LiteralPath $_.FullName -Destination (Join-Path $PortalDirectory $_.Name) -Force
}
Write-Output 'Installed complete web portal assets (camera, index, PWA manifest, icons, reader.js) to home portal.'
