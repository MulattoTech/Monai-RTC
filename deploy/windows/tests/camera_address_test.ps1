$ErrorActionPreference = 'Stop'
$root = (Resolve-Path "$PSScriptRoot\..\..\..").Path
$lookup = Join-Path $root 'scripts\find_camera_address.ps1'
$bridge = Join-Path $root 'start_bridge.ps1'

function Get-NetNeighbor {
    [CmdletBinding()]
    param([string]$AddressFamily, [string[]]$State)
    if ($AddressFamily -ne 'IPv4' -or $State -contains 'Unreachable' -or $State -contains 'Incomplete') {
        throw 'Unexpected neighbor lookup filters.'
    }
    $neighbors
}

function Assert-Throws([scriptblock]$Action, [string]$Expected) {
    try {
        & $Action
    } catch {
        if ($_.Exception.Message -like "*$Expected*") { return }
        throw
    }
    throw "Expected error containing '$Expected'."
}

$neighbors = @(
    [pscustomobject]@{ LinkLayerAddress = '02-00-00-00-00-01'; IPAddress = '192.0.2.7' }
    [pscustomobject]@{ LinkLayerAddress = '02-00-00-00-00-01'; IPAddress = '192.0.2.7' }
    [pscustomobject]@{ LinkLayerAddress = '02-00-00-00-00-02'; IPAddress = '192.0.2.8' }
)
if ((& $lookup -MacAddress '02:00:00:00:00:01') -ne '192.0.2.7') { throw 'Incorrect camera selection.' }
Assert-Throws { & $lookup -MacAddress '020000000003' } 'absent from the Windows neighbor cache'
Assert-Throws { & $lookup -MacAddress 'FF:FF:FF:FF:FF:FF' } 'unicast hardware address'
Assert-Throws { & $bridge -CameraMacAddress '020000000001' } 'device ID and P2P skill'

$neighbors += [pscustomobject]@{ LinkLayerAddress = '02-00-00-00-00-01'; IPAddress = '192.0.2.9' }
Assert-Throws { & $lookup -MacAddress '02-00-00-00-00-01' } 'multiple IP addresses'
Assert-Throws { & $bridge -CameraMacAddress '020000000001' -DeviceID 'example-camera' -P2PSkill 123 } 'multiple IP addresses'
Write-Output 'Camera address lookup passed.'
