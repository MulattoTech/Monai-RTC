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
    if ($neighbors.Count -eq 0) {
        Write-Error 'No matching neighbors' -ErrorId 'CmdletizationQuery_NotFound'
    }
    $neighbors | Where-Object { -not $_.State -or $_.State -in $State }
}

$probe = [pscustomobject]@{ Count = 0; Neighbors = @(); Targets = @() }
function Test-Connection {
    [CmdletBinding()]
    param([string]$ComputerName, [int]$Count, [switch]$Quiet)
    if ($ComputerName -ne '192.168.5.7' -or $Count -ne 1 -or -not $Quiet) {
        throw 'Unexpected camera address probe.'
    }
    $probe.Count += 1
    $script:neighbors = $probe.Neighbors
    return $false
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
Assert-Throws { & $lookup -MacAddress '020000000001' -RequireReachable -PrivateOnly } 'absent from the Windows neighbor cache'
$neighbors += [pscustomobject]@{ LinkLayerAddress = '02-00-00-00-00-01'; IPAddress = '192.168.5.8'; State = 'Reachable' }
if ((& $lookup -MacAddress '020000000001' -RequireReachable -PrivateOnly) -ne '192.168.5.8') {
    throw 'The preview did not select the private match.'
}
$neighbors = $neighbors[0..2]
Assert-Throws { & $lookup -MacAddress '020000000003' } 'absent from the Windows neighbor cache'
Assert-Throws { & $lookup -MacAddress 'FF:FF:FF:FF:FF:FF' } 'unicast hardware address'
Assert-Throws { & $bridge -CameraMacAddress '020000000001' } 'device ID and P2P skill'

$neighbors += [pscustomobject]@{ LinkLayerAddress = '02-00-00-00-00-01'; IPAddress = '192.0.2.9' }
Assert-Throws { & $lookup -MacAddress '02-00-00-00-00-01' } 'multiple IP addresses'
Assert-Throws { & $bridge -CameraMacAddress '020000000001' -DeviceID 'example-camera' -P2PSkill 123 } 'multiple IP addresses'

$probeArgs = @{ MacAddress = '020000000001'; CameraIPHint = '192.168.5.7' }
Assert-Throws { & $lookup @probeArgs } 'multiple IP addresses'
$neighbors = @($neighbors[0])
if ((& $lookup @probeArgs) -ne '192.0.2.7' -or $probe.Count -ne 0) {
    throw 'The hint was probed despite a cached match or ambiguity.'
}
Assert-Throws { & $lookup -MacAddress '020000000001' -CameraIPHint '203.0.113.7' } 'private IPv4 address'

$neighbors = @()
$probe.Neighbors = @([pscustomobject]@{ LinkLayerAddress = '02-00-00-00-00-02'; IPAddress = '192.168.5.7' })
Assert-Throws { & $lookup @probeArgs } 'absent from the Windows neighbor cache'
if ($probe.Count -ne 1) { throw 'Expected a single probe for the mismatched MAC.' }
$probe.Neighbors = @([pscustomobject]@{ LinkLayerAddress = '02-00-00-00-00-01'; IPAddress = '192.168.5.7' })
if ((& $lookup @probeArgs) -ne '192.168.5.7' -or $probe.Count -ne 2) {
    throw 'The cache did not recover the matching address after the probe.'
}

function Get-NetIPConfiguration { $adapters }

function New-Object([string]$TypeName) {
    if ($TypeName -ne 'System.Net.NetworkInformation.Ping') { throw 'Unexpected probe implementation.' }
    $client = [pscustomobject]@{}
    $client | Add-Member ScriptMethod SendPingAsync {
        param($Address, $Timeout, $Payload, $Options)
        if ($Options.Ttl -ne 1 -or $Timeout -gt 400) { throw 'The probe exceeded its local scope.' }
        $probe.Targets += $Address.IPAddressToString
        $script:neighbors += $foundNeighbors
        [Threading.Tasks.Task]::CompletedTask
    }
    $client | Add-Member ScriptMethod Dispose {}
    $client
}

$adapters = @([pscustomobject]@{
    InterfaceIndex = 7; NetAdapter = [pscustomobject]@{ Status = 'Up' }; IPv4DefaultGateway = '192.168.5.1'
    IPv4Address = [pscustomobject]@{ IPAddress = '192.168.5.2'; PrefixLength = 29; AddressState = 'Preferred' }
})
$probe.Targets = @()
$neighbors = @()
$foundNeighbors = @(
    [pscustomobject]@{ LinkLayerAddress = '02-00-00-00-00-01'; IPAddress = '192.168.5.4'; InterfaceIndex = 7 },
    [pscustomobject]@{ LinkLayerAddress = '02-00-00-00-00-01'; IPAddress = '192.168.5.5'; InterfaceIndex = 8 }
)
if ((& $lookup -MacAddress '020000000001' -ProbeLocalSubnet) -ne '192.168.5.4') {
    throw 'Did not recover the camera on the selected interface.'
}
$expectedProbes = '192.168.5.1', '192.168.5.3', '192.168.5.4', '192.168.5.5', '192.168.5.6'
if (($probe.Targets -join ',') -ne ($expectedProbes -join ',')) {
    throw "Unexpected probes for the selected on-link subnet: $($probe.Targets -join ',')."
}

$neighbors = @(
    [pscustomobject]@{ LinkLayerAddress='02-00-00-00-00-01'; IPAddress='192.168.5.3'; InterfaceIndex=7; State='Stale' }
)
$foundNeighbors = @(
    [pscustomobject]@{ LinkLayerAddress='02-00-00-00-00-01'; IPAddress='192.168.5.4'; InterfaceIndex=7; State='Reachable' }
)
if ((& $lookup -MacAddress '020000000001' -ProbeLocalSubnet -RequireReachable -Quiet) -ne '192.168.5.4') {
    throw 'Reconnect did not discard the old stale address for the same camera.'
}

$probe.Targets = @()
$neighbors = @()
$adapters += [pscustomobject]@{
    InterfaceIndex = 8; NetAdapter = [pscustomobject]@{ Status = 'Up' }; IPv4DefaultGateway = '192.168.6.1'
    IPv4Address = [pscustomobject]@{ IPAddress = '192.168.6.2'; PrefixLength = 29; AddressState = 'Preferred' }
}
Assert-Throws { & $lookup -MacAddress '020000000001' -ProbeLocalSubnet } 'absent from the Windows neighbor cache'
if ($probe.Targets.Count -ne 0) { throw 'Probed ambiguous local networks without a matching IP hint.' }
Write-Output 'Camera address lookup passed.'
