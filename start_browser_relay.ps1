# [AI-CONTRIBUTION]
# Agent / Persona: ChatGPT
# Model: GPT-6
# Date: 2026-10-09
# Task: Make GPU transcoding viewer-activated, with bounded Windows child cleanup.
[CmdletBinding()]
param(
    [string]$FFmpegPath = $env:MONAI_FFMPEG,
    [ValidateSet('h264_amf', 'libx264')][string]$Encoder = 'h264_amf',
    [ValidateSet('both', 'full', '1080p', '480p')][string]$Variant = 'both',
    [switch]$DryRun
)
$ErrorActionPreference = 'Stop'
if (-not $PSBoundParameters.ContainsKey('Encoder') -and $env:MONAI_RELAY_ENCODER) {
    $Encoder = $env:MONAI_RELAY_ENCODER
}
$rtspPort = 8554
if ($env:RTSP_PORT -and (-not [int]::TryParse($env:RTSP_PORT, [ref]$rtspPort) -or $rtspPort -lt 1 -or $rtspPort -gt 65535)) {
    throw 'RTSP_PORT must be a valid TCP port number.'
}
$rtspBase = "rtsp://127.0.0.1:$rtspPort"
if (-not $FFmpegPath) {
    $command = Get-Command ffmpeg.exe -ErrorAction SilentlyContinue
    if ($command) { $FFmpegPath = $command.Source }
    else {
        $FFmpegPath = Get-ChildItem "$env:LOCALAPPDATA\Microsoft\WinGet\Packages\Gyan.FFmpeg*\*\bin\ffmpeg.exe" -ErrorAction SilentlyContinue |
            Sort-Object FullName -Descending | Select-Object -First 1 -ExpandProperty FullName
    }
}
if (-not $FFmpegPath -or -not (Test-Path -LiteralPath $FFmpegPath)) {
    throw 'Install FFmpeg or set MONAI_FFMPEG to its executable.'
}
$common = @('-nostdin', '-hide_banner', '-loglevel', 'error',
    '-rtsp_transport', 'tcp', '-timeout', '15000000',
    '-i', "$rtspBase/MonaiBabyCamera")
$codec = @('-c:a', 'libopus', '-ar', '48000', '-ac', '1', '-b:a', '32k',
    '-c:v', $Encoder, '-pix_fmt', 'yuv420p', '-bf', '0', '-g', '20',
    '-force_key_frames', 'expr:gte(t,n_forced*1)', '-fps_mode', 'vfr')
if ($Encoder -eq 'h264_amf') {
    $codec += @('-profile:v', 'constrained_baseline', '-usage', 'lowlatency',
        '-rc', 'cbr', '-forced_idr', '1', '-header_spacing', '1', '-async_depth', '1')
} else {
    $codec += @('-profile:v', 'baseline', '-preset', 'veryfast', '-tune', 'zerolatency')
}
$arguments = @($common)
if ($Variant -in @('both', 'full')) {
    $arguments += @('-map', '0:v:0', '-map', '0:a:0?') + $codec +
        @('-b:v', '6M', '-maxrate', '8M', '-bufsize', '1M',
          '-f', 'rtsp', '-rtsp_transport', 'tcp',
          "$rtspBase/MonaiBabyCameraBrowser")
}
if ($Variant -eq '1080p') {
    $arguments += @('-map', '0:v:0', '-map', '0:a:0?',
        '-vf', 'scale=-2:trunc(min(1080\,ih)/2)*2:flags=fast_bilinear') + $codec +
        @('-b:v', '4M', '-maxrate', '4M', '-bufsize', '1M',
          '-f', 'rtsp', '-rtsp_transport', 'tcp',
          "$rtspBase/MonaiBabyCamera1080")
}
if ($Variant -in @('both', '480p')) {
    $arguments += @('-map', '0:v:0', '-map', '0:a:0?',
        '-vf', 'scale=-2:trunc(min(480\,ih)/2)*2:flags=fast_bilinear') + $codec +
        @('-b:v', '1200k', '-maxrate', '1200k', '-bufsize', '300k',
          '-f', 'rtsp', '-rtsp_transport', 'tcp',
          "$rtspBase/MonaiBabyCamera480")
}
if ($DryRun) {
    Write-Output ($arguments -join ' ')
    return
}
function Read-Clarity {
    try { return (Invoke-RestMethod 'http://127.0.0.1:10001/quality' -TimeoutSec 1).requestedClarity }
    catch { return $null }
}

# MediaMTX may terminate a runOnDemand PowerShell wrapper on Windows before
# PowerShell executes finally. A kill-on-close Windows Job Object prevents an
# orphaned FFmpeg child from continuing to use the GPU after its viewer leaves.
if (-not ('MonaiRelayJob' -as [type])) {
    Add-Type -TypeDefinition @'
using System;
using System.Runtime.InteropServices;
public static class MonaiRelayJob {
    [StructLayout(LayoutKind.Sequential)]
    public struct IOCounters {
        public ulong ReadOperationCount, WriteOperationCount, OtherOperationCount;
        public ulong ReadTransferCount, WriteTransferCount, OtherTransferCount;
    }
    [StructLayout(LayoutKind.Sequential)]
    public struct BasicLimits {
        public long PerProcessUserTimeLimit, PerJobUserTimeLimit;
        public uint LimitFlags;
        public UIntPtr MinimumWorkingSetSize, MaximumWorkingSetSize;
        public uint ActiveProcessLimit;
        public UIntPtr Affinity;
        public uint PriorityClass, SchedulingClass;
    }
    [StructLayout(LayoutKind.Sequential)]
    public struct ExtendedLimits {
        public BasicLimits BasicLimitInformation;
        public IOCounters IoInfo;
        public UIntPtr ProcessMemoryLimit, JobMemoryLimit;
        public UIntPtr PeakProcessMemoryUsed, PeakJobMemoryUsed;
    }
    [DllImport("kernel32.dll", SetLastError = true)]
    public static extern IntPtr CreateJobObject(IntPtr attributes, string name);
    [DllImport("kernel32.dll", SetLastError = true)]
    public static extern bool SetInformationJobObject(
        IntPtr job, int infoClass, ref ExtendedLimits info, uint length);
    [DllImport("kernel32.dll", SetLastError = true)]
    public static extern bool AssignProcessToJobObject(IntPtr job, IntPtr process);
    [DllImport("kernel32.dll", SetLastError = true)]
    public static extern bool QueryInformationJobObject(
        IntPtr job, int infoClass, out ExtendedLimits info, uint length, IntPtr returnLength);
    [DllImport("kernel32.dll", SetLastError = true)]
    public static extern bool CloseHandle(IntPtr handle);
}
'@
}
$job = [MonaiRelayJob]::CreateJobObject([IntPtr]::Zero, $null)
if ($job -eq [IntPtr]::Zero) { throw 'Cannot create FFmpeg cleanup job.' }
$encoderProcess = $null
try {
    $limits = [MonaiRelayJob+ExtendedLimits]::new()
    # A nested C# struct is copied when retrieved by PowerShell: write it back.
    $basic = [MonaiRelayJob+BasicLimits]::new()
    $basic.LimitFlags = 0x2000 # JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
    $limits.BasicLimitInformation = $basic
    $size = [Runtime.InteropServices.Marshal]::SizeOf($limits)
    if (-not [MonaiRelayJob]::SetInformationJobObject($job, 9, [ref]$limits, [uint32]$size)) {
        throw "Cannot configure FFmpeg cleanup job: $([Runtime.InteropServices.Marshal]::GetLastWin32Error())"
    }
    $readback = [MonaiRelayJob+ExtendedLimits]::new()
    if (-not [MonaiRelayJob]::QueryInformationJobObject($job, 9, [ref]$readback, [uint32]$size, [IntPtr]::Zero) -or
        ($readback.BasicLimitInformation.LimitFlags -band 0x2000) -ne 0x2000) {
        throw 'FFmpeg cleanup job does not have kill-on-close enabled.'
    }

    $startInfo = [System.Diagnostics.ProcessStartInfo]::new()
    $startInfo.FileName = $FFmpegPath
    $startInfo.Arguments = ($arguments | ForEach-Object { '"' + $_ + '"' }) -join ' '
    $startInfo.UseShellExecute = $false
    $startInfo.CreateNoWindow = $true
    $encoderProcess = [System.Diagnostics.Process]::Start($startInfo)
    if (-not $encoderProcess) { throw 'FFmpeg failed to start.' }
    if (-not [MonaiRelayJob]::AssignProcessToJobObject($job, $encoderProcess.Handle)) {
        throw "Cannot attach FFmpeg to cleanup job: $([Runtime.InteropServices.Marshal]::GetLastWin32Error())"
    }
    $initialClarity = Read-Clarity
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
}
finally {
    if ($encoderProcess) {
        if (-not $encoderProcess.HasExited) {
            $encoderProcess.Kill()
            $encoderProcess.WaitForExit()
        }
        $encoderProcess.Dispose()
    }
    [void][MonaiRelayJob]::CloseHandle($job)
}
