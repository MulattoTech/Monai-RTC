$runtimeRoot = Join-Path $PSScriptRoot 'runtime'
$runtimeDependencies = Get-Content -LiteralPath (Join-Path $PSScriptRoot 'runtime-dependencies.json') -Raw | ConvertFrom-Json

function Get-RuntimeDirectory([string]$Name) {
    Join-Path $runtimeRoot "$Name-$($runtimeDependencies.$Name.version)"
}

function Get-InstalledRuntime([string]$Name) {
    $dependency = $runtimeDependencies.$Name
    $directory = Get-RuntimeDirectory $Name
    $stamp = Join-Path $directory '.archive-sha256'
    $executable = Join-Path $directory $dependency.executable
    if ((Test-Path -LiteralPath $executable -PathType Leaf) -and
        (Test-Path -LiteralPath $stamp -PathType Leaf) -and
        (Get-Content -LiteralPath $stamp -Raw).Trim() -eq $dependency.sha256) {
        $executable
    }
}
