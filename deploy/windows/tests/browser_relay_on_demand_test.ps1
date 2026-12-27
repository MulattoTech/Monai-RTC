# [AI-CONTRIBUTION] Agent: ChatGPT; Model: GPT-6; Date: 2026-10-09
# Regression checks: only an active viewer starts the requested GPU encoder.
$ErrorActionPreference = 'Stop'
$root = (Resolve-Path (Join-Path $PSScriptRoot '..\..\..')).Path
$configText = Get-Content -Raw -LiteralPath (Join-Path $root 'mediamtx.yml')
$relayScript = Join-Path $root 'start_browser_relay.ps1'
$browser = [regex]::Match($configText, '(?ms)^  MonaiBabyCameraBrowser:\s*\r?\n(.*?)(?=^  \S|\z)').Groups[1].Value
$low = [regex]::Match($configText, '(?ms)^  MonaiBabyCamera480:\s*\r?\n(.*?)(?=^  \S|\z)').Groups[1].Value
if (-not $browser -or -not $low) { throw 'Both browser stream paths must exist.' }

foreach ($entry in @(@('full', $browser), @('480p', $low))) {
    $variant = $entry[0]
    $section = $entry[1]
    if ($section -match 'runOnInit') { throw "The $variant stream must not run on init." }
    if ($section -notmatch ('(?m)^\s+runOnDemand:.*-File \./start_browser_relay\.ps1 -Variant ' + [regex]::Escape($variant) + '\s*$')) {
        throw "The $variant stream must start its own on-demand encoder."
    }
    if ($section -notmatch 'runOnDemandStartTimeout: 35s' -or
        $section -notmatch 'runOnDemandCloseAfter: 8s') {
        throw "The $variant stream must have bounded startup and idle cleanup."
    }
}
$fullArguments = (& $relayScript -Variant full -DryRun | Out-String)
$lowArguments = (& $relayScript -Variant '480p' -DryRun | Out-String)
$bothArguments = (& $relayScript -Variant both -DryRun | Out-String)

if ($fullArguments -notmatch '/MonaiBabyCameraBrowser' -or $fullArguments -match '/MonaiBabyCamera480') {
    throw 'Full-quality request must publish only the full-quality path.'
}
if ($lowArguments -notmatch '/MonaiBabyCamera480' -or $lowArguments -match '/MonaiBabyCameraBrowser') {
    throw '480p request must publish only the 480p path.'
}
if ($lowArguments -notmatch 'scale=-2:480:' -or $fullArguments -match 'scale=-2:480:') {
    throw 'Scaling must be limited to the 480p variant.'
}
if ($bothArguments -notmatch '/MonaiBabyCamera480' -or $bothArguments -notmatch '/MonaiBabyCameraBrowser') {
    throw 'Manual default must retain both historical outputs.'
}
$previousEncoder = $env:MONAI_RELAY_ENCODER
$previousPort = $env:RTSP_PORT
try {
    $env:MONAI_RELAY_ENCODER = 'libx264'
    $env:RTSP_PORT = '18554'
    $cpuArguments = & $relayScript -Variant '480p' -DryRun
    if ($cpuArguments -notmatch '-c:v libx264' -or $cpuArguments -match '-usage lowlatency' -or
        $cpuArguments -notmatch '18554/MonaiBabyCamera ' -or $cpuArguments -notmatch '18554/MonaiBabyCamera480$') {
        throw 'The on-demand relay must use the configured CPU encoder and MediaMTX port.'
    }
    if ((& $relayScript -Encoder h264_amf -Variant '480p' -DryRun) -notmatch '-c:v h264_amf') {
        throw 'An explicitly selected encoder must override the environment.'
    }
} finally {
    $env:MONAI_RELAY_ENCODER = $previousEncoder
    $env:RTSP_PORT = $previousPort
}
Write-Output 'PASS: on-demand variants, portable relay command, encoder selection and RTSP port.'
