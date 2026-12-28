param(
    [Parameter(Mandatory)][ValidateSet('Media', 'Viewer', 'LanViewer')][string]$Service,
    [ValidateRange(0, 65535)][int]$ViewerPort = 8765,
    [switch]$EnableLocalControls,
    [ipaddress]$LanAddress,
    [string]$LanNetwork,
    [string]$LanHostname
)

$ErrorActionPreference = 'Stop'
if ($Service -eq 'LanViewer') {
    if (-not $LanAddress -or -not $LanNetwork -or $EnableLocalControls) {
        throw 'LanViewer requires a private PC address and its subnet. Use Viewer for local controls.'
    }
    if (-not $PSBoundParameters.ContainsKey('ViewerPort')) { $ViewerPort = 8767 }
} elseif ($LanAddress -or $LanNetwork -or $LanHostname) {
    throw 'Use -Service LanViewer for LAN address options.'
}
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
        if ($Service -eq 'LanViewer') {
            $viewerArgs += @('--lan-address', $LanAddress.IPAddressToString, '--lan-network', $LanNetwork, '--lan-standalone')
            if ($LanHostname) { $viewerArgs += @('--lan-hostname', $LanHostname) }
        } elseif ($EnableLocalControls) {
            $viewerArgs += '--local-controls'
        }
        & $program @viewerArgs
    }
    if ($LASTEXITCODE -ne 0) { throw "Monai $Service exited with code $LASTEXITCODE." }
} finally {
    Pop-Location
    $env:MONAI_FFMPEG = $previousFFmpeg
    $env:MONAI_RELAY_ENCODER = $previousEncoder
}
