param(
    [Parameter(Mandatory)]
    [ValidatePattern('^(?:[0-9A-Fa-f]{12}|(?:[0-9A-Fa-f]{2}-){5}[0-9A-Fa-f]{2}|(?:[0-9A-Fa-f]{2}:){5}[0-9A-Fa-f]{2})$')]
    [string]$MacAddress
)

$normalizedMac = $MacAddress -replace '[:-]'
if ($normalizedMac -eq '000000000000' -or [Convert]::ToInt32($normalizedMac.Substring(0, 2), 16) % 2 -ne 0) {
    throw 'Enter the unicast hardware address of your camera.'
}

$addresses = @(
    Get-NetNeighbor -AddressFamily IPv4 -State Reachable, Stale, Delay, Probe, Permanent -ErrorAction Stop |
        Where-Object { ($_.LinkLayerAddress -replace '[:-]') -eq $normalizedMac } |
        Select-Object -ExpandProperty IPAddress -Unique
)
if ($addresses.Count -eq 0) {
    throw 'The camera MAC address is absent from the Windows neighbor cache. Check the router client list and supply -CameraIP.'
}
if ($addresses.Count -ne 1) {
    throw 'The camera MAC address matches multiple IP addresses. Check the current address in the router client list and supply -CameraIP.'
}

$addresses[0]
