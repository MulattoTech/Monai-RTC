param(
    [Parameter(Mandatory)]
    [ValidatePattern('^(?:[0-9A-Fa-f]{12}|(?:[0-9A-Fa-f]{2}-){5}[0-9A-Fa-f]{2}|(?:[0-9A-Fa-f]{2}:){5}[0-9A-Fa-f]{2})$')]
    [string]$MacAddress,
    [ipaddress]$CameraIPHint,
    [switch]$ProbeLocalSubnet,
    [switch]$RequireReachable,
    [switch]$PrivateOnly,
    [switch]$Quiet
)

$privateIPv4 = '^(?:10\.|172\.(?:1[6-9]|2[0-9]|3[01])\.|192\.168\.)'
$normalizedMac = $MacAddress -replace '[:-]'
if ($normalizedMac -eq '000000000000' -or [Convert]::ToInt32($normalizedMac.Substring(0, 2), 16) % 2 -ne 0) {
    throw 'Enter the unicast hardware address of your camera.'
}

if ($CameraIPHint -and $CameraIPHint.IPAddressToString -notmatch $privateIPv4) {
    throw 'The camera IP hint must be a private IPv4 address.'
}

function Find-CameraNeighbor($Network) {
    $neighborStates = if ($RequireReachable) { 'Reachable', 'Permanent' } else { 'Reachable', 'Stale', 'Delay', 'Probe', 'Permanent' }
    try {
        Get-NetNeighbor -AddressFamily IPv4 -State $neighborStates -ErrorAction Stop |
            Where-Object {
                if (($PrivateOnly -and $_.IPAddress -notmatch $privateIPv4) -or
                    ($_.LinkLayerAddress -replace '[:-]') -ne $normalizedMac) { return $false }
                if (-not $Network) { return $true }
                $neighbor = Get-IPv4Number ([ipaddress]$_.IPAddress)
                $_.InterfaceIndex -eq $Network.Interface -and
                    $neighbor -gt $Network.First -and $neighbor -lt ($Network.First + $Network.Size - 1)
            } |
            Select-Object -ExpandProperty IPAddress -Unique
    } catch {
        if ($_.FullyQualifiedErrorId -notlike 'CmdletizationQuery_NotFound*,Get-NetNeighbor') { throw }
    }
}

function Get-IPv4Number([ipaddress]$Address) {
    $bytes = $Address.GetAddressBytes()
    ([long]$bytes[0] -shl 24) + ([long]$bytes[1] -shl 16) + ([long]$bytes[2] -shl 8) + $bytes[3]
}

function Find-PrivateSubnet {
    $networks = @(
        foreach ($adapter in Get-NetIPConfiguration) {
            if ($adapter.NetAdapter.Status -ne 'Up' -or -not $adapter.IPv4DefaultGateway) { continue }
            foreach ($address in $adapter.IPv4Address) {
                if ($address.IPAddress -notmatch $privateIPv4 -or $address.PrefixLength -lt 24 -or
                    $address.PrefixLength -gt 30 -or $address.AddressState -ne 'Preferred') { continue }
                $ip = Get-IPv4Number ([ipaddress]$address.IPAddress)
                $size = 1 -shl (32 - $address.PrefixLength)
                $first = $ip - $ip % $size
                [pscustomobject]@{ First = $first; Size = $size; Local = $ip; Interface = $adapter.InterfaceIndex }
            }
        }
    )
    if ($CameraIPHint) {
        $hint = Get-IPv4Number $CameraIPHint
        $onHintSubnet = @($networks | Where-Object { $hint -ge $_.First -and $hint -lt $_.First + $_.Size })
        if ($onHintSubnet.Count -gt 0) { $networks = $onHintSubnet }
    }
    if ($networks.Count -eq 1) { $networks[0] }
}

function Update-LocalNeighbors($Network) {
    $options = [System.Net.NetworkInformation.PingOptions]::new(1, $true)
    $payload = [byte[]]@(0)
    $deadline = [Diagnostics.Stopwatch]::StartNew()
    $end = $Network.First + $Network.Size - 1
    for ($batch = $Network.First + 1; $batch -lt $end -and $deadline.ElapsedMilliseconds -lt 7500; $batch += 32) {
        $clients = @()
        $tasks = @()
        try {
            for ($number = $batch; $number -lt [Math]::Min($batch + 32, $end); $number++) {
                if ($number -eq $Network.Local) { continue }
                $octets = 24, 16, 8, 0 | ForEach-Object { ($number -shr $_) -band 255 }
                $target = [ipaddress]($octets -join '.')
                if ($target.Equals($CameraIPHint)) { continue }
                $ping = New-Object System.Net.NetworkInformation.Ping
                $clients += $ping
                try {
                    $tasks += $ping.SendPingAsync($target, 400, $payload, $options)
                } catch [System.Net.NetworkInformation.PingException] {
                    # Neighbor lookup uses Windows' ARP result even if ICMP fails.
                }
            }
            try {
                $null = [Threading.Tasks.Task]::WaitAll([Threading.Tasks.Task[]]$tasks, 800)
            } catch [AggregateException] {}
        } finally {
            foreach ($ping in $clients) { $ping.Dispose() }
        }
    }
}

$addresses = @(Find-CameraNeighbor)
if ($addresses.Count -eq 0 -and $CameraIPHint) {
    # The probe can populate the neighbor cache even when the camera ignores ICMP.
    $null = Test-Connection -ComputerName $CameraIPHint.IPAddressToString -Count 1 -Quiet -ErrorAction SilentlyContinue
    $addresses = @(Find-CameraNeighbor)
}
if ($addresses.Count -eq 0 -and $ProbeLocalSubnet) {
    $network = Find-PrivateSubnet
    if ($network) {
        if (-not $Quiet) { Write-Host 'Looking for the saved camera MAC on the local IPv4 network...' }
        Update-LocalNeighbors $network
        $addresses = @(Find-CameraNeighbor $network)
    }
}
if ($addresses.Count -eq 0) {
    throw 'The camera MAC address is absent from the Windows neighbor cache. Check the router client list and supply the current camera IP.'
}
if ($addresses.Count -ne 1) {
    throw 'The camera MAC address matches multiple IP addresses. Check the current address in the router client list and supply -CameraIP.'
}

$addresses[0]
