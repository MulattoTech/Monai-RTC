# [AI-CONTRIBUTION]
# Agent / Persona: Codex
# Model: gpt-6.1-sol
# Date: 2026-10-07
# Task / Issue: #7
# Objective: Build the Go bridge executable for the Windows service package.

[CmdletBinding()]
param(
    [string]$Version = 'dev',
    [string]$OutputPath = (Join-Path $PSScriptRoot 'tuya-ipc-terminal.exe')
)

$ErrorActionPreference = 'Stop'
$go = Get-Command go.exe -ErrorAction SilentlyContinue
if ($null -eq $go) {
    $goInstallRoot = Join-Path $env:LOCALAPPDATA 'Programs'
    $go = Get-ChildItem -LiteralPath $goInstallRoot -Directory -Filter 'Go-*' -ErrorAction SilentlyContinue |
        Sort-Object Name -Descending |
        ForEach-Object { Join-Path $_.FullName 'bin\go.exe' } |
        Where-Object { Test-Path -LiteralPath $_ -PathType Leaf } |
        Select-Object -First 1
}
if ($null -eq $go) { throw 'Go 1.23 or newer was not found on PATH or under LOCALAPPDATA\Programs.' }
$goPath = if ($go -is [string]) { $go } else { $go.Source }
$previousGOOS = $env:GOOS
$previousGOARCH = $env:GOARCH
try {
    $env:GOOS = 'windows'
    $env:GOARCH = 'amd64'
    Push-Location $PSScriptRoot
    try {
        & $goPath build -trimpath -ldflags "-s -w -X main.version=$Version" -o $OutputPath .
        if ($LASTEXITCODE -ne 0) { throw 'Windows bridge build failed.' }
    } finally {
        Pop-Location
    }
} finally {
    $env:GOOS = $previousGOOS
    $env:GOARCH = $previousGOARCH
}
Write-Output "Built $OutputPath"
