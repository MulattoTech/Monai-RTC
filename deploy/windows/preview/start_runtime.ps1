param(
    [Parameter(Mandatory)][ValidateSet('Media', 'Viewer')][string]$Service,
    [ValidateRange(0, 65535)][int]$ViewerPort = 8765,
    [switch]$EnableLocalControls
)

$ErrorActionPreference = 'Stop'
. "$PSScriptRoot/runtime_paths.ps1"
$ffmpeg = Get-InstalledRuntime 'ffmpeg'
$program = if ($Service -eq 'Media') { Get-InstalledRuntime 'mediamtx' } else { Get-InstalledRuntime 'python' }
if (-not $ffmpeg -or -not $program) { throw 'Run .\setup_runtime.ps1 before launching the preview.' }

$previousFFmpeg = $env:MONAI_FFMPEG
$previousEncoder = $env:MONAI_RELAY_ENCODER
Push-Location $PSScriptRoot
try {
    $env:MONAI_FFMPEG = $ffmpeg
    if ($Service -eq 'Media') {
        $env:MONAI_RELAY_ENCODER = 'libx264'
        & $program '.\mediamtx.yml'
    } else {
        $viewerArgs = @('.\src\web_portal.py', '--port', $ViewerPort, '--timed-encoder', 'libx264')
        if ($EnableLocalControls) { $viewerArgs += '--local-controls' }
        & $program @viewerArgs
    }
    if ($LASTEXITCODE -ne 0) { throw "Monai $Service exited with code $LASTEXITCODE." }
} finally {
    Pop-Location
    $env:MONAI_FFMPEG = $previousFFmpeg
    $env:MONAI_RELAY_ENCODER = $previousEncoder
}
