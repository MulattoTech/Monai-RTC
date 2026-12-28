param(
    [Parameter(Mandatory)]
    [ValidatePattern('^(?:[0-9A-Fa-f]{12}|(?:[0-9A-Fa-f]{2}-){5}[0-9A-Fa-f]{2}|(?:[0-9A-Fa-f]{2}:){5}[0-9A-Fa-f]{2})$')]
    [string]$MacAddress,
    [ipaddress]$CameraIPHint
)

$normalizedMac = $MacAddress -replace '[:-]'
if ($normalizedMac -eq '000000000000' -or [Convert]::ToInt32($normalizedMac.Substring(0, 2), 16) % 2 -ne 0) {
    throw 'Enter the unicast hardware address of your camera.'
}

if ($CameraIPHint -and $CameraIPHint.IPAddressToString -notmatch '^(?:10\.|172\.(?:1[6-9]|2[0-9]|3[01])\.|192\.168\.)') {
    throw 'The camera IP hint must be a private IPv4 address.'
}

function Find-CameraNeighbor {
    try {
        Get-NetNeighbor -AddressFamily IPv4 -State Reachable, Stale, Delay, Probe, Permanent -ErrorAction Stop |
            Where-Object { ($_.LinkLayerAddress -replace '[:-]') -eq $normalizedMac } |
            Select-Object -ExpandProperty IPAddress -Unique
    } catch {
        if ($_.FullyQualifiedErrorId -notlike 'CmdletizationQuery_NotFound*,Get-NetNeighbor') { throw }
    }
}

$addresses = @(Find-CameraNeighbor)
if ($addresses.Count -eq 0 -and $CameraIPHint) {
    # The probe can populate the neighbor cache even when the camera ignores ICMP.
    $null = Test-Connection -ComputerName $CameraIPHint.IPAddressToString -Count 1 -Quiet -ErrorAction SilentlyContinue
    $addresses = @(Find-CameraNeighbor)
}
if ($addresses.Count -eq 0) {
    throw 'The camera MAC address is absent from the Windows neighbor cache. Check the router client list and supply -CameraIP.'
}
if ($addresses.Count -ne 1) {
    throw 'The camera MAC address matches multiple IP addresses. Check the current address in the router client list and supply -CameraIP.'
}

$addresses[0]
