param([string]$Go = 'go', [string]$PreviewRoot)

$ErrorActionPreference = 'Stop'
$root = (Resolve-Path "$PSScriptRoot\..\..\..").Path
$source = if ($PreviewRoot) { (Resolve-Path -LiteralPath $PreviewRoot).Path } else { Join-Path $root 'deploy\windows\preview' }
$lookup = if ($PreviewRoot) { Join-Path $source 'scripts\find_camera_address.ps1' } else { Join-Path $root 'scripts\find_camera_address.ps1' }
$stage = [IO.Path]::GetFullPath((Join-Path ([IO.Path]::GetTempPath()) ('monai-guided-test-' + [guid]::NewGuid())))
$setup = Join-Path $stage 'setup_camera.ps1'
$profile = Join-Path $stage 'camera-settings.json'
$calls = Join-Path $stage 'bridge-calls.txt'

function Read-Host([string]$Prompt) {
    if (-not $answers.Count) { throw "Unexpected setup prompt: $Prompt" }
    $prompts.Add($Prompt)
    $answers.Dequeue()
}
function Get-NetNeighbor {
    [CmdletBinding()]
    param([string]$AddressFamily, [string[]]$State)
    if ($cameraFound) {
        if ($cameraState -in $State) {
            [pscustomobject]@{ LinkLayerAddress = '02-00-00-00-00-01'; IPAddress = '192.168.5.4' }
        }
    } else {
        Write-Error 'Fixture camera absent' -ErrorId 'CmdletizationQuery_NotFound'
    }
}
function Get-NetIPConfiguration { @() }
function Set-Answers([string[]]$Values) {
    $answers.Clear()
    $prompts.Clear()
    foreach ($answer in $Values) { $answers.Enqueue($answer) }
}

$answers = [Collections.Generic.Queue[string]]::new()
$prompts = [Collections.Generic.List[string]]::new()
$cameraFound = $true
$cameraState = 'Reachable'
try {
    New-Item -ItemType Directory -Path "$stage\bridge\tuya-ipc-terminal", "$stage\scripts" | Out-Null
    Copy-Item -LiteralPath (Join-Path $source 'setup_camera.ps1') -Destination $setup
    Copy-Item -LiteralPath $lookup -Destination "$stage\scripts\find_camera_address.ps1"
    $stub = Join-Path $stage 'bridge-stub.go'
    @"
package main
import ("os"; "strings")
func main() {
    f, err := os.OpenFile("bridge-calls.txt", os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
    if err != nil { os.Exit(1) }
    defer f.Close()
    if _, err := f.WriteString(strings.Join(os.Args[1:], " ") + "\n"); err != nil { os.Exit(1) }
    if len(os.Args) > 2 && os.Args[2] == "save-camera-password" {
        if _, err := os.Stat("fail-password"); err == nil { os.Exit(2) }
    }
}
"@ | Set-Content -LiteralPath $stub -Encoding ascii
    & $Go build -o "$stage\bridge\tuya-ipc-terminal\tuya-ipc-terminal.exe" $stub
    if ($LASTEXITCODE) { throw 'Could not build the isolated bridge fixture.' }

    Set-Answers @('02:00:00:00:00:01', 'fixture-camera', 'fixture-account', '123', 'N')
    & $setup
    if ((Test-Path -LiteralPath $profile) -or (Test-Path -LiteralPath $calls) -or
        $prompts[-1] -notmatch 'fixture-camera at 192\.168\.5\.4') {
        throw 'Setup did not confirm the detected camera before touching credentials.'
    }

    Set-Answers @('02:00:00:00:00:01', 'fixture-camera', 'fixture-account', '123', 'Y')
    & $setup
    $saved = Get-Content -LiteralPath $profile -Raw | ConvertFrom-Json
    if ($saved.cameraMacAddress -ne '02:00:00:00:00:01' -or $saved.cameraIpHint -ne '192.168.5.4' -or $saved.cameraIp) {
        throw 'The confirmed MAC profile was not saved correctly.'
    }
    try { & $setup; throw 'Expected guided setup to reject an existing profile.' }
    catch { if ($_.Exception.Message -notlike 'A camera profile already exists.*') { throw } }

    Move-Item -LiteralPath $profile -Destination (Join-Path $stage 'confirmed-mac.json')
    $manualAnswers = @('02:00:00:00:00:01', '192.168.5.9', 'fixture-camera', 'fixture-account', '123', 'yes')
    $cameraState = 'Stale'
    Set-Answers ($manualAnswers[0..3] + @($manualAnswers[4], 'no'))
    & $setup
    if ((Test-Path -LiteralPath $profile) -or $prompts[-1] -notmatch 'fixture-camera at 192\.168\.5\.9') {
        throw 'A stale match did not fall back to the manual address.'
    }
    $cameraFound = $false
    $failPassword = Join-Path $stage 'fail-password'
    New-Item -ItemType File -Path $failPassword | Out-Null
    Set-Answers $manualAnswers
    try { & $setup; throw 'Expected the password prompt failure to stop setup.' }
    catch { if ($_.Exception.Message -notlike 'The camera media password could not be provisioned.*') { throw } }
    if (Test-Path -LiteralPath $profile) { throw 'An interrupted setup left a camera profile.' }
    Remove-Item -LiteralPath $failPassword
    Set-Answers $manualAnswers
    & $setup
    $saved = Get-Content -LiteralPath $profile -Raw | ConvertFrom-Json
    if ($saved.cameraIp -ne '192.168.5.9' -or $saved.cameraMacAddress -or $saved.deviceId -ne 'fixture-camera' -or
        $saved.accountUid -ne 'fixture-account' -or $saved.p2pSkill -ne 123) {
        throw 'Manual fallback did not save only the selected address and camera identity.'
    }
    $expected = @('rtsp save-camera-local-key --device-id fixture-camera --if-missing',
        'rtsp save-camera-password --prompt --device-id fixture-camera --if-missing',
        'rtsp check-camera-credentials --device-id fixture-camera')
    if (((Get-Content -LiteralPath $calls) -join '|') -ne (($expected + $expected[0..1] + $expected) -join '|')) {
        throw 'Setup did not use the existing hidden credential prompts and verification.'
    }
    Write-Output 'Guided camera setup passed.'
} finally {
    if ((Test-Path -LiteralPath $stage) -and (Resolve-Path -LiteralPath $stage).Path -eq $stage) {
        Remove-Item -LiteralPath $stage -Recurse -Force
    }
}
