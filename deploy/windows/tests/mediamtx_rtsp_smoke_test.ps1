# [AI-CONTRIBUTION]
# Agent / Persona: Codex
# Model: gpt-6.1-sol
# Date: 2026-10-07
# Task / Issue: #3
# Objective: Verify RTP ingest and RTSP playback transport without touching the active MediaMTX service.

[CmdletBinding()]
param(
    [string]$RepoRoot = (Resolve-Path (Join-Path $PSScriptRoot '..\..\..')).Path,
    [string]$MediaMTXPath = ''
)

$ErrorActionPreference = 'Stop'
$configPath = Join-Path $RepoRoot 'mediamtx.yml'
if (-not (Test-Path -LiteralPath $configPath -PathType Leaf)) {
    throw "MediaMTX configuration not found: $configPath"
}
if ([string]::IsNullOrWhiteSpace($MediaMTXPath)) {
    $command = Get-Command mediamtx.exe -ErrorAction SilentlyContinue
    if ($command) { $MediaMTXPath = $command.Source }
}
if (-not (Test-Path -LiteralPath $MediaMTXPath -PathType Leaf)) {
    throw 'Pass -MediaMTXPath or put mediamtx.exe on PATH.'
}

function Get-FreeTcpPort {
    $listener = [System.Net.Sockets.TcpListener]::new([System.Net.IPAddress]::Loopback, 0)
    $listener.Start()
    try { return ([System.Net.IPEndPoint]$listener.LocalEndpoint).Port }
    finally { $listener.Stop() }
}

function Get-FreeUdpPort {
    $socket = [System.Net.Sockets.UdpClient]::new([System.Net.IPEndPoint]::new([System.Net.IPAddress]::Loopback, 0))
    try { return ([System.Net.IPEndPoint]$socket.Client.LocalEndPoint).Port }
    finally { $socket.Close() }
}

function Read-Exact([System.Net.Sockets.NetworkStream]$Stream, [int]$Count) {
    $data = [byte[]]::new($Count)
    $offset = 0
    while ($offset -lt $Count) {
        $read = $Stream.Read($data, $offset, $Count - $offset)
        if ($read -le 0) { throw 'RTSP connection ended during a framed response.' }
        $offset += $read
    }
    return ,$data
}

function Read-RTSPHeader([System.Net.Sockets.NetworkStream]$Stream) {
    $bytes = [System.Collections.Generic.List[byte]]::new()
    while ($bytes.Count -lt 16384) {
        $value = $Stream.ReadByte()
        if ($value -lt 0) { throw 'RTSP connection ended before response headers.' }
        $bytes.Add([byte]$value)
        $count = $bytes.Count
        if ($count -ge 4 -and $bytes[$count - 4] -eq 13 -and $bytes[$count - 3] -eq 10 -and
            $bytes[$count - 2] -eq 13 -and $bytes[$count - 1] -eq 10) { break }
    }
    return [System.Text.Encoding]::ASCII.GetString($bytes.ToArray())
}

function Read-RTSPResponse([System.Net.Sockets.NetworkStream]$Stream) {
    $header = Read-RTSPHeader $Stream
    $body = ''
    if ($header -match '(?im)^Content-Length:\s*(\d+)') {
        $length = [int]$Matches[1]
        if ($length -gt 0) { $body = [System.Text.Encoding]::ASCII.GetString((Read-Exact $Stream $length)) }
    }
    return @{ Header = $header; Body = $body }
}

function Write-RTSPRequest([System.Net.Sockets.NetworkStream]$Stream, [string]$Request) {
    $bytes = [System.Text.Encoding]::ASCII.GetBytes($Request)
    $Stream.Write($bytes, 0, $bytes.Length)
}

function Send-RtpNal(
    [System.Net.Sockets.UdpClient]$Socket,
    [System.Net.IPEndPoint]$Target,
    [byte[]]$Nal,
    [int]$Sequence,
    [uint32]$Timestamp
) {
    $packet = [byte[]]::new(12 + $Nal.Length)
    $packet[0] = 0x80
    $packet[1] = 0xE0
    $packet[2] = [byte](($Sequence -shr 8) -band 255)
    $packet[3] = [byte]($Sequence -band 255)
    $packet[4] = [byte](($Timestamp -shr 24) -band 255)
    $packet[5] = [byte](($Timestamp -shr 16) -band 255)
    $packet[6] = [byte](($Timestamp -shr 8) -band 255)
    $packet[7] = [byte]($Timestamp -band 255)
    $packet[11] = 42
    [Array]::Copy($Nal, 0, $packet, 12, $Nal.Length)
    [void]$Socket.Send($packet, $packet.Length, $Target)
}

function Send-RtpAudio(
    [System.Net.Sockets.UdpClient]$Socket,
    [System.Net.IPEndPoint]$Target,
    [int]$Sequence,
    [uint32]$Timestamp
) {
    $packet = [byte[]]::new(172)
    $packet[0] = 0x80
    $packet[1] = 0x00 # RTP payload type 0: PCMU
    $packet[2] = [byte](($Sequence -shr 8) -band 255)
    $packet[3] = [byte]($Sequence -band 255)
    $packet[4] = [byte](($Timestamp -shr 24) -band 255)
    $packet[5] = [byte](($Timestamp -shr 16) -band 255)
    $packet[6] = [byte](($Timestamp -shr 8) -band 255)
    $packet[7] = [byte]($Timestamp -band 255)
    $packet[11] = 43
    for ($index = 12; $index -lt $packet.Length; $index++) { $packet[$index] = 0xFF }
    [void]$Socket.Send($packet, $packet.Length, $Target)
}

$rtspPort = Get-FreeTcpPort
$videoPort = Get-FreeUdpPort
$tempRoot = Join-Path $env:TEMP ('monai-mtx-smoke-' + [guid]::NewGuid().ToString('N'))
$process = $null
$udp = $null
$client = $null
New-Item -ItemType Directory -Path $tempRoot | Out-Null

try {
    $config = Get-Content -Raw -LiteralPath $configPath
    $replacements = [ordered]@{
        'rtspAddress: :8554' = "rtspAddress: 127.0.0.1:$rtspPort"
        'rtspTransports: [tcp, udp]' = 'rtspTransports: [tcp]'
        'webrtc: yes' = 'webrtc: no'
        'hls: yes' = 'hls: no'
        'source: udp+rtp://127.0.0.1:10000' = "source: udp+rtp://127.0.0.1:$videoPort"
        'm=video 10000 RTP/AVP 96' = "m=video $videoPort RTP/AVP 96"
        'm=audio 10000 RTP/AVP 0 8' = "m=audio $videoPort RTP/AVP 0 8"
    }
    foreach ($entry in $replacements.GetEnumerator()) {
        if (-not $config.Contains($entry.Key)) { throw "Expected MediaMTX setting is missing: $($entry.Key)" }
        $config = $config.Replace($entry.Key, $entry.Value)
    }

    $testConfigPath = Join-Path $tempRoot 'mediamtx-smoke.yml'
    $stdoutPath = Join-Path $tempRoot 'stdout.log'
    $stderrPath = Join-Path $tempRoot 'stderr.log'
    Set-Content -LiteralPath $testConfigPath -Value $config -Encoding utf8
    $process = Start-Process -FilePath $MediaMTXPath -ArgumentList @($testConfigPath) -WorkingDirectory $tempRoot `
        -WindowStyle Hidden -PassThru -RedirectStandardOutput $stdoutPath -RedirectStandardError $stderrPath

    $ready = $false
    for ($attempt = 0; $attempt -lt 40; $attempt++) {
        if ($process.HasExited) { throw "Temporary MediaMTX exited early: $(Get-Content -Raw $stdoutPath -ErrorAction SilentlyContinue)" }
        $probe = [System.Net.Sockets.TcpClient]::new()
        try {
            $probe.Connect('127.0.0.1', $rtspPort)
            $ready = $true
            break
        } catch {
            Start-Sleep -Milliseconds 100
        } finally {
            $probe.Dispose()
        }
    }
    if (-not $ready) { throw 'Temporary MediaMTX did not open its isolated RTSP listener.' }

    $udp = [System.Net.Sockets.UdpClient]::new()
    $udpTarget = [System.Net.IPEndPoint]::new([System.Net.IPAddress]::Loopback, $videoPort)
    $audioTarget = $udpTarget
    $nals = @(
        [byte[]](0x67, 0x42, 0x00, 0x1e, 0x95, 0xa8, 0x14, 0x01, 0x6e, 0x9b, 0x80),
        [byte[]](0x68, 0xce, 0x06, 0xe2),
        [byte[]](0x65, 0x88, 0x84, 0x21, 0xa0)
    )
    for ($index = 0; $index -lt 12; $index++) {
        Send-RtpNal $udp $udpTarget $nals[$index % 3] ($index + 1) ([uint32](9000 + 3000 * [math]::Floor($index / 3)))
        Send-RtpAudio $udp $audioTarget ($index + 1) ([uint32](160 * $index))
        Start-Sleep -Milliseconds 20
    }

    $client = [System.Net.Sockets.TcpClient]::new()
    $client.ReceiveTimeout = 3000
    $client.SendTimeout = 3000
    $client.Connect('127.0.0.1', $rtspPort)
    $stream = $client.GetStream()
    $crlf = [string][char]13 + [string][char]10
    $baseUrl = "rtsp://127.0.0.1:$rtspPort/MonaiBabyCamera"

    Write-RTSPRequest $stream ("DESCRIBE $baseUrl RTSP/1.0" + $crlf + 'CSeq: 1' + $crlf + 'Accept: application/sdp' + $crlf + $crlf)
    $describe = Read-RTSPResponse $stream
    if (-not $describe.Header.StartsWith('RTSP/1.0 200')) { throw "DESCRIBE failed: $($describe.Header.Split([string][char]10)[0])" }
    $videoSection = [regex]::Match($describe.Body, '(?ims)^m=video\b.*?(?=^m=|\z)')
    $audioSection = [regex]::Match($describe.Body, '(?ims)^m=audio\b.*?(?=^m=|\z)')
    if (-not $videoSection.Success) { throw 'DESCRIBE response SDP has no video track.' }
    if (-not $audioSection.Success) { throw 'DESCRIBE response SDP has no audio track.' }
    $videoTrack = [regex]::Match($videoSection.Value, '(?im)^a=control:(trackID=\d+)')
    $audioTrack = [regex]::Match($audioSection.Value, '(?im)^a=control:(trackID=\d+)')
    if (-not $videoTrack.Success -or -not $audioTrack.Success) { throw 'DESCRIBE response SDP has incomplete video/audio track control URLs.' }
    Write-Verbose "DESCRIBE video=$($videoTrack.Groups[1].Value) audio=$($audioTrack.Groups[1].Value)"
    Write-Verbose "DESCRIBE SDP:`n$($describe.Body)"

    $videoTrackUrl = "$baseUrl/$($videoTrack.Groups[1].Value)"
    Write-RTSPRequest $stream ("SETUP $videoTrackUrl RTSP/1.0" + $crlf + 'CSeq: 2' + $crlf +
        'Transport: RTP/AVP/TCP;unicast;interleaved=0-1' + $crlf + $crlf)
    $videoSetup = Read-RTSPResponse $stream
    if (-not $videoSetup.Header.StartsWith('RTSP/1.0 200')) { throw "Video SETUP failed: $($videoSetup.Header.Split([string][char]10)[0])" }
    if ($videoSetup.Header -notmatch '(?im)^Session:\s*([^;\r\n]+)') { throw 'Video SETUP response has no RTSP session identifier.' }
    $session = $Matches[1]
    Write-Verbose "Video SETUP=200 ($($videoSetup.Header -split '\r?\n' | Where-Object { $_ -match '(?i)^Transport:' }))"

    $audioTrackUrl = "$baseUrl/$($audioTrack.Groups[1].Value)"
    Write-RTSPRequest $stream ("SETUP $audioTrackUrl RTSP/1.0" + $crlf + 'CSeq: 3' + $crlf +
        "Session: $session" + $crlf + 'Transport: RTP/AVP/TCP;unicast;interleaved=2-3' + $crlf + $crlf)
    $audioSetup = Read-RTSPResponse $stream
    if (-not $audioSetup.Header.StartsWith('RTSP/1.0 200')) { throw "Audio SETUP failed: $($audioSetup.Header.Split([string][char]10)[0])" }
    Write-Verbose "Audio SETUP=200 ($($audioSetup.Header -split '\r?\n' | Where-Object { $_ -match '(?i)^Transport:' }))"

    Write-RTSPRequest $stream ("PLAY $baseUrl RTSP/1.0" + $crlf + 'CSeq: 4' + $crlf +
        "Session: $session" + $crlf + 'Range: npt=0.000-' + $crlf + $crlf)
    $play = Read-RTSPResponse $stream
    if (-not $play.Header.StartsWith('RTSP/1.0 200')) { throw "PLAY failed: $($play.Header.Split([string][char]10)[0])" }
    Write-Verbose 'PLAY=200'

    for ($index = 0; $index -lt 24; $index++) {
        Send-RtpNal $udp $udpTarget $nals[$index % 3] (13 + $index) ([uint32](21000 + 3000 * [math]::Floor($index / 3)))
        Send-RtpAudio $udp $audioTarget (13 + $index) ([uint32](160 * (12 + $index)))
        Start-Sleep -Milliseconds 15
    }
    $receivedVideoRtp = $false
    $receivedAudioRtp = $false
    for ($attempt = 0; $attempt -lt 64 -and (-not $receivedVideoRtp -or -not $receivedAudioRtp); $attempt++) {
        try { $marker = $stream.ReadByte() }
        catch {
            $mediaLogs = @(
                Get-Content -LiteralPath $stdoutPath -Tail 20 -ErrorAction SilentlyContinue
                Get-Content -LiteralPath $stderrPath -Tail 20 -ErrorAction SilentlyContinue
            ) -join [Environment]::NewLine
            if ($mediaLogs) { Write-Verbose "Temporary MediaMTX logs:`n$mediaLogs" }
            throw "Timed out waiting for interleaved RTP (video=$receivedVideoRtp audio=$receivedAudioRtp, MediaMTX exited=$($process.HasExited))."
        }
        if ($marker -ne 36) { throw 'RTSP PLAY did not produce an interleaved frame.' }
        $channel = $stream.ReadByte()
        $length = ([int]$stream.ReadByte() -shl 8) -bor [int]$stream.ReadByte()
        $frame = Read-Exact $stream $length
        if ($channel -eq 0 -and $frame.Length -ge 12 -and ($frame[0] -band 0xc0) -eq 0x80) {
            $receivedVideoRtp = $true
        } elseif ($channel -eq 2 -and $frame.Length -ge 12 -and ($frame[0] -band 0xc0) -eq 0x80) {
            $receivedAudioRtp = $true
        }
    }
    if (-not $receivedVideoRtp) { throw 'RTSP PLAY returned 200 but no interleaved video RTP arrived.' }
    if (-not $receivedAudioRtp) { throw 'RTSP PLAY returned 200 but no interleaved audio RTP arrived.' }

    Write-Output 'MediaMTX RTP/RTSP smoke test: PASS'
    Write-Output 'DESCRIBE=200 SETUP(video/audio)=200 PLAY=200 interleaved-video/audio-RTP=received'
    Write-Output 'Synthetic packets verify transport only; camera decoding and audio codec mapping are not tested.'
} finally {
    if ($udp) { $udp.Dispose() }
    if ($client) { $client.Dispose() }
    if ($process -and -not $process.HasExited) {
        $process.Kill()
        $process.WaitForExit(5000) | Out-Null
    }
    if (Test-Path -LiteralPath $tempRoot) {
        $tempBase = [System.IO.Path]::GetFullPath($env:TEMP).TrimEnd('\') + '\'
        $target = [System.IO.Path]::GetFullPath($tempRoot).TrimEnd('\')
        if (-not $target.StartsWith($tempBase, [System.StringComparison]::OrdinalIgnoreCase)) {
            throw 'Refusing to remove temporary test files outside the system temp directory.'
        }
        Remove-Item -LiteralPath $target -Recurse -Force
    }
}
