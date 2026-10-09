# [AI-CONTRIBUTION] Agent: ChatGPT; Model: GPT-6; Date: 2026-10-09
# Verifies the FFmpeg wrapper's Windows Job Object kills children if the
# on-demand launcher is force-terminated. Does not access the camera/GPU.
$ErrorActionPreference = 'Stop'
$repo = (Resolve-Path (Join-Path $PSScriptRoot '..\..\..')).Path
$script = Join-Path $repo 'start_browser_relay.ps1'
$folder = Join-Path $env:TEMP ('monai-relay-test-' + [guid]::NewGuid().ToString('N'))
New-Item -ItemType Directory -Path $folder | Out-Null
$fake = Join-Path $folder 'MonaiFakeFFmpeg.exe'
$wrapper = $null
$child = $null
try {
    Add-Type -TypeDefinition @'
using System;
using System.Threading;
public static class MonaiFakeFFmpeg {
    public static void Main(string[] args) { Thread.Sleep(30000); }
}
'@ -OutputAssembly $fake -OutputType ConsoleApplication

    $wrapper = Start-Process -FilePath 'powershell.exe' -WindowStyle Hidden -PassThru -ArgumentList @(
        '-NoProfile', '-ExecutionPolicy', 'Bypass', '-File',
        ('"' + $script + '"'), '-FFmpegPath', ('"' + $fake + '"'), '-Variant', 'full'
    ) -RedirectStandardOutput (Join-Path $folder 'relay.out') -RedirectStandardError (Join-Path $folder 'relay.err')
    $deadline = (Get-Date).AddSeconds(15)
    do {
        Start-Sleep -Milliseconds 300
        $child = Get-CimInstance Win32_Process |
            Where-Object { $_.ParentProcessId -eq $wrapper.Id -and $_.Name -eq 'MonaiFakeFFmpeg.exe' } |
            Select-Object -First 1
    } until ($child -or (Get-Date) -gt $deadline -or $wrapper.HasExited)
    if (-not $child) { throw 'Relay did not start its fake child (job setup/startup failed).' }
    # Allow the wrapper to finish attaching the just-created child to its job.
    Start-Sleep -Seconds 2
    if ($wrapper.HasExited) { throw 'Relay wrapper terminated unexpectedly before cleanup test.' }

    Stop-Process -Id $wrapper.Id -Force
    Start-Sleep -Milliseconds 1200
    if (Get-Process -Id $child.ProcessId -ErrorAction SilentlyContinue) {
        $parentAlive = [bool](Get-Process -Id $wrapper.Id -ErrorAction SilentlyContinue)
        $diagnostics = Get-Content -Raw -LiteralPath (Join-Path $folder 'relay.out') -ErrorAction SilentlyContinue
        $errors = Get-Content -Raw -LiteralPath (Join-Path $folder 'relay.err') -ErrorAction SilentlyContinue
        throw "Force-terminated relay left its FFmpeg child running. ParentAlive=$parentAlive; Job=$diagnostics; Errors=$errors"
    }
    Write-Output 'PASS: closing the relay launcher also kills its child; no orphan encoder.'
}
finally {
    if ($wrapper -and -not $wrapper.HasExited) { Stop-Process -Id $wrapper.Id -Force }
    if ($child) { Stop-Process -Id $child.ProcessId -Force -ErrorAction SilentlyContinue }
    if ($wrapper) { $wrapper.Dispose() }
    Remove-Item -LiteralPath $folder -Recurse -Force -ErrorAction SilentlyContinue
}
