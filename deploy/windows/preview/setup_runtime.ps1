$ErrorActionPreference = 'Stop'
. "$PSScriptRoot/runtime_paths.ps1"

Add-Type -AssemblyName System.IO.Compression.FileSystem
New-Item -ItemType Directory -Path $runtimeRoot -Force | Out-Null
$sha256 = [System.Security.Cryptography.SHA256]::Create()
$lock = [System.IO.File]::Open((Join-Path $runtimeRoot '.setup.lock'), 'OpenOrCreate', 'ReadWrite', 'None')
try {
    foreach ($name in 'python', 'mediamtx', 'ffmpeg') {
        if (Get-InstalledRuntime $name) { continue }
        $dependency = $runtimeDependencies.$name
        $destination = Get-RuntimeDirectory $name
        if (Test-Path -LiteralPath $destination) {
            throw "Existing $name runtime failed verification. Extract the preview to a fresh folder to repair it."
        }

        $staging = Join-Path $runtimeRoot ('.stage-' + [guid]::NewGuid().ToString('N'))
        New-Item -ItemType Directory -Path $staging | Out-Null
        $archive = Join-Path $staging 'download.zip'
        $unpacked = Join-Path $staging 'unpacked'
        try {
            Write-Host "Downloading $name $($dependency.version)"
            & "$env:SystemRoot\System32\curl.exe" -q --fail --location --proto '=https' --proto-redir '=https' `
                --retry 2 --connect-timeout 20 --max-time 240 --silent --show-error --output $archive $dependency.url
            if ($LASTEXITCODE -ne 0) { throw "Download failed for $name." }
            $stream = [System.IO.File]::OpenRead($archive)
            try {
                $actualHash = [System.BitConverter]::ToString($sha256.ComputeHash($stream)).Replace('-', '')
            } finally {
                $stream.Dispose()
            }
            if ($actualHash -ne $dependency.sha256) {
                throw "Checksum mismatch for $name. The archive was rejected."
            }
            [System.IO.Compression.ZipFile]::ExtractToDirectory($archive, $unpacked)
            if (-not (Test-Path -LiteralPath (Join-Path $unpacked $dependency.executable) -PathType Leaf)) {
                throw "The verified $name archive is missing its executable."
            }
            if ($name -eq 'python') {
                Add-Content -LiteralPath (Join-Path $unpacked 'python314._pth') -Value '../../src' -Encoding Ascii
            }
            Set-Content -LiteralPath (Join-Path $unpacked '.archive-sha256') -Value $dependency.sha256 -Encoding Ascii
            [System.IO.Directory]::Move($unpacked, $destination)
            Write-Host "Verified and installed $name $($dependency.version) in this preview."
        } finally {
            if ([System.IO.File]::Exists($archive)) { [System.IO.File]::Delete($archive) }
            if (-not [System.IO.Directory]::Exists($unpacked)) { [System.IO.Directory]::Delete($staging) }
        }
    }
    Write-Host 'The preview runtime is ready.'
} finally {
    $lock.Dispose()
    $sha256.Dispose()
}
