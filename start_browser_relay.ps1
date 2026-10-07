# [AI-CONTRIBUTION]
# Agent / Persona: Codex
# Model: GPT-6
# Date: 2026-10-07
# Task / Issue: Browser compatibility and 4K/480p
# Objective: Publish hardware-encoded H264 browser feeds from native HEVC.
[CmdletBinding()]
param([string]$FFmpegPath = $env:MONAI_FFMPEG,
      [ValidateSet('h264_amf', 'libx264')][string]$Encoder = 'h264_amf')
$ErrorActionPreference = 'Stop'
if (-not $FFmpegPath) {
    $command = Get-Command ffmpeg.exe -ErrorAction SilentlyContinue
    if ($command) { $FFmpegPath = $command.Source }
    else {
        $FFmpegPath = Get-ChildItem "$env:LOCALAPPDATA\Microsoft\WinGet\Packages\Gyan.FFmpeg*\*\bin\ffmpeg.exe" -ErrorAction SilentlyContinue |
            Sort-Object FullName -Descending | Select-Object -First 1 -ExpandProperty FullName
    }
}
if (-not $FFmpegPath -or -not (Test-Path -LiteralPath $FFmpegPath)) { throw 'Install FFmpeg or set MONAI_FFMPEG to its executable.' }
$common = @('-nostdin', '-hide_banner', '-loglevel', 'error', '-rtsp_transport', 'tcp', '-timeout', '15000000',
    '-i', 'rtsp://127.0.0.1:8554/MonaiBabyCamera')
$codec = @('-c:a', 'libopus', '-ar', '48000', '-ac', '1', '-b:a', '32k', '-c:v', $Encoder, '-pix_fmt', 'yuv420p', '-bf', '0', '-g', '20', '-force_key_frames', 'expr:gte(t,n_forced*1)', '-fps_mode', 'vfr')
if ($Encoder -eq 'h264_amf') { $codec += @('-profile:v', 'constrained_baseline', '-usage', 'lowlatency', '-rc', 'cbr', '-forced_idr', '1', '-header_spacing', '1', '-async_depth', '1') }
else { $codec += @('-profile:v', 'baseline', '-preset', 'veryfast', '-tune', 'zerolatency') }
$arguments = $common + @('-map', '0:v:0', '-map', '0:a:0') + $codec + @('-b:v', '12M', '-maxrate', '12M', '-bufsize', '2M',
    '-f', 'rtsp', '-rtsp_transport', 'tcp', 'rtsp://127.0.0.1:8554/MonaiBabyCameraBrowser') +
    @('-map', '0:v:0', '-map', '0:a:0', '-vf', 'scale=-2:480:flags=fast_bilinear') + $codec +
    @('-b:v', '1200k', '-maxrate', '1200k', '-bufsize', '300k', '-f', 'rtsp', '-rtsp_transport', 'tcp',
    'rtsp://127.0.0.1:8554/MonaiBabyCamera480')
# Restart the encoder when camera quality changes so FFmpeg cannot silently
# scale new 480p input back to its original 4K output size. MediaMTX retries it.
function Read-Clarity {
    try { return (Invoke-RestMethod 'http://127.0.0.1:10001/quality' -TimeoutSec 1).requestedClarity }
    catch { return $null }
}
$initialClarity = Read-Clarity
$startInfo = New-Object System.Diagnostics.ProcessStartInfo
$startInfo.FileName = $FFmpegPath
$startInfo.Arguments = ($arguments | ForEach-Object { '"' + $_ + '"' }) -join ' '
$startInfo.UseShellExecute = $false
$startInfo.CreateNoWindow = $true
$encoderProcess = [System.Diagnostics.Process]::Start($startInfo)
try {
    while (-not $encoderProcess.WaitForExit(1000)) {
        $currentClarity = Read-Clarity
        if ($null -eq $initialClarity) { $initialClarity = $currentClarity }
        elseif ($null -ne $currentClarity -and $currentClarity -ne $initialClarity) {
            $encoderProcess.Kill()
            $encoderProcess.WaitForExit()
            exit 0
        }
    }
    exit $encoderProcess.ExitCode
} finally {
    if (-not $encoderProcess.HasExited) { $encoderProcess.Kill(); $encoderProcess.WaitForExit() }
    $encoderProcess.Dispose()
}
