# [AI-CONTRIBUTION]
# Agent / Persona: Codex
# Model: gpt-6.1-sol
# Date: 2026-10-07
# Task / Issue: #7
# Objective: Require target P2P configuration and hidden service consoles.

$ErrorActionPreference = 'Stop'
$serviceXmlPath = Join-Path $PSScriptRoot '..\MonaiRTC.xml'
$installScriptPath = Join-Path $PSScriptRoot '..\install_services.ps1'
$service = [xml](Get-Content -Raw -LiteralPath $serviceXmlPath)
$arguments = [string]$service.service.arguments
if ($arguments -notmatch '--p2p-skill\s+%MONAI_CAMERA_P2P_SKILL%') {
	throw 'MonaiRTC service arguments must pass MONAI_CAMERA_P2P_SKILL to lan-start.'
}
if ([string]$service.service.hidewindow -ne 'true') {
	throw 'MonaiRTC service must hide the bridge console window.'
}

$mediaServiceXmlPath = Join-Path $PSScriptRoot '..\MonaiMediaMTX.xml'
$mediaService = [xml](Get-Content -Raw -LiteralPath $mediaServiceXmlPath)
if ([string]$mediaService.service.hidewindow -ne 'true') {
	throw 'MonaiMediaMTX service must hide the MediaMTX console window.'
}

$installer = Get-Content -Raw -LiteralPath $installScriptPath
if ($installer -notmatch 'MONAI_CAMERA_P2P_SKILL' -or
    $installer -notmatch 'TryParse' -or
    $installer -notmatch 'p2pSkill\s+-le\s+0') {
    throw 'Service installation must require a positive integer MONAI_CAMERA_P2P_SKILL.'
}
if ($installer -notmatch 'GetByteCount\(\$localKey\)\s+-ne\s+16') {
    throw 'Service installation must reject a MONAI_CAMERA_LOCAL_KEY that is not exactly 16 UTF-8 bytes.'
}
$cameraConfigPath = Join-Path $PSScriptRoot '..\..\..\config\cameras.json'
$cameraConfig = Get-Content -Raw -LiteralPath $cameraConfigPath | ConvertFrom-Json
foreach ($camera in $cameraConfig.cameras) {
    if ($null -ne $camera.PSObject.Properties['localKey']) {
        throw 'Camera local keys must be provisioned through the protected environment, not checked into config/cameras.json.'
    }
}
foreach ($scriptName in @('test_control_led.py', 'test_control_ptz.py')) {
    $hardwareTestPath = Join-Path $PSScriptRoot "..\..\..\research\$scriptName"
    $hardwareTest = Get-Content -Raw -LiteralPath $hardwareTestPath
    if ($hardwareTest -notmatch 'MONAI_CAMERA_LOCAL_KEY' -or $hardwareTest -match '(?m)^\s*key\s*=\s*["''][^"'']{16}["'']') {
        throw "Hardware test $scriptName must read the camera key from MONAI_CAMERA_LOCAL_KEY rather than embed it."
    }
}

Write-Output 'Service contract valid: target P2P skill is required and forwarded.'
