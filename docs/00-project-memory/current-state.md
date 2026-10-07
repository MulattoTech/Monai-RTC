# Current State

Purpose: Current project phase, stable facts, blockers, and next recommended actions.
Read when: Starting or resuming project work.
Skip when: Only reading historical decisions or one-off command output.

## Phase

LAN bridge implementation; issue #1 is in live protocol verification.

## Current Top Objective

Complete all open Monai-RTC GitHub tasks, beginning with the LAN Protocol 32 stream path.

## Stable Facts

- Monai-RTC is the active repository. `C:\Tools\Dev\monai-service` is archival research only.
- GitHub issues #1–#7 remain open; no issue or branch has been published or closed.
- The camera's authenticated Tuya 3.5 commands 3/4/5 handshake succeeds with the current Go implementation.
- A live command-10 DP_QUERY is accepted after session negotiation and returns valid device state.
- A live Type32 exchange returns its status-0 transport ACK, but the camera has not sent an answer or candidate on the same TCP session.
- LAN Type32 offer JSON emits the archived capture's `msg.token` field plus `sub_dev_id`; the target camera has not confirmed that complete offer.

## What Exists

- Go implementation for Tuya 3.5 framing, LAN 302 signaling, route-specific ICE host SDP, AES/KCP media ingest, RTP forwarding to MediaMTX, and a `rtsp lan-start` command.

## What Works

- Repeatable MediaMTX transport smoke test: `pwsh -NoProfile -File deploy/windows/tests/mediamtx_rtsp_smoke_test.ps1 -MediaMTXPath (Get-Command mediamtx.exe).Source` passed `DESCRIBE`, video/audio `SETUP`, `PLAY`, and received interleaved video/audio RTP; synthetic packets do not verify camera decoding or Monai audio codec mapping.
- Full `go test ./... -count=1` and `go vet ./...` pass, including synthetic media/RTP pipeline tests.
- LAN session cleanup now closes the signaling socket, waits for authenticated frame reads/writes to finish, then zeroes the session key; the deterministic read/close regression test passed after reproducing an authentication failure before the fix.
- An isolated MediaMTX v1.21.1 instance using the repository RTP path configuration on alternate ports accepted synthetic H.264 and PCMU RTP on the shared RTP source port, reported the stream online with H.264/G.711 tracks, returned RTSP `DESCRIBE` and both `SETUP` requests plus `PLAY` with 200, and sent interleaved video/audio RTP to the client. The temporary instance was stopped; the existing port-8554 process remained running. Synthetic transport does not prove camera decoding, live playback, or Monai audio codec compatibility.
- Windows amd64 cross-build, Python syntax compilation, WinSW XML parsing, and PowerShell script parsing pass.
- The Windows service installer rejects a camera local key unless its UTF-8 encoding is exactly 16 bytes; the service contract regression test and script AST checks pass. Services have not been installed.
- Live 3/4/5 session negotiation passes.
- Local heartbeat/reconnect logic and video-stall detection are implemented and covered by Go tests.
- The supervised retry test now simulates a failed stream attempt followed by restored connectivity and verifies recovery on attempt two in under two seconds; camera/network recovery remains unverified.
- The media watchdog allows five seconds for the first video packet, then checks every 100 ms and starts recovery after 750 ms without subsequent video; reconnect backoff is bounded to 250–500 ms. The local detection-plus-wait budget is at most 1.35 s, excluding handshake and ICE establishment, so end-to-end <2 s recovery remains unverified.
- Audio KCP RTP packets are forwarded to the same MediaMTX RTP ingest port as video; the static SDP declares PCMU and PCMA on that source.
- The UDP receiver logs parsed SPS/PPS identifiers and tracks H.264 NAL parse errors and RTP sequence gaps. This is local instrumentation only; no live Monai NAL evidence exists yet.
- The route-local ICE media socket is bound before signaling and requests a 4 MiB UDP receive buffer. Synthetic peer connectivity passes; the effective Windows buffer size and real-camera packet loss remain unmeasured.
- The desktop console dispatches PTZ DP 119 over the local bridge, displays measured frame-read wait with glass-to-glass latency labeled unmeasured, shows the decoded video height in its live badge, and uses `ffplay` for RTSP audio playback.
- WinSW service definitions, install/uninstall scripts, and a Windows build script are present. Both services explicitly hide their child console windows, and the bridge service forwards and requires machine `MONAI_CAMERA_P2P_SKILL`; no service was installed or started.
- The LAN STUN responder reports safe counters for all datagrams, camera-originated datagrams, binding requests, username-bearing checks, invalid packets, and successful replies.

## Known Issues

- The local key has been removed from all tracked working-tree files, but GitHub `main` still contains it in the camera config. The repository is currently private, and history may also retain it. No remote edit or camera re-pair/rotation has been performed.
- The live Type32 status-0 ACK is followed by a 20-second answer timeout. The LAN STUN responder received zero datagrams, and RTSP DESCRIBE returned 404 because no media publisher created the path.
- The only locally available UID came from the saved Tuya login record in the archival checkout. Its identity as the Monai app account's `result.uid` is not confirmed.
- In the current process, user, and machine environments, the Monai account UID, camera local key, target P2P skill, and native offer fields are not provisioned; no live attempt can be made from this session without those values.
- A redacted read-only WebRTC config request using that archived generic Tuya session returned HTTP 200 with API `success=false`; it supplied no target `moto_id` or ICE metadata. The response body and all credentials were kept out of output.
- The archived LAN-tagged offer capture has empty `moto_id` and `sub_dev_id`, no `stream_type`, `msg.token` as an array of objects with string `urls`, and also `msg.tcp_token` and `msg.log`. Its device ID and account UID do not match the Monai target, so it is related-device evidence only. The builder retains the issue-requested `stream_type: 0`; target identity and token fields remain unverified.
- The bridge now rejects a missing LAN `p2p_skill`; the prior default `1635` came from a related camera and was not confirmed for this target.
- The LAN offer accepts raw `token`, `tcp_token`, and `log` JSON plus optional `moto_id` and `sub_dev_id` through environment variables; the local STUN token is sent under `msg.token` by default. The default stream selector is the issue-requested `stream_type: 0`.
- The camera's AES/KCP/IMM framing remains unverified. No authenticated live UDP media or RTSP playback has been observed.
- The Monai audio codec/payload mapping is unverified; AAC is not configured in the current MediaMTX SDP.
- Physical PTZ response, <250 ms glass-to-glass latency, audio playback, and uninterrupted console playback remain unverified.
- Windows service lifecycle remains open; the services have not been installed or exercised through reboot.

## Current Blockers

- Need to confirm whether the available saved UID is the UID returned by the Monai app account's own login response. An email address is not a substitute.
- Need the Monai app account `result.uid`, target P2P skill, and any target-specific native identity/token/log values. The archived offer and saved Tuya UID do not belong to the same device/account identity; the generic saved Tuya API response does not provide target values.
- Need a target-camera Type32 answer/candidate exchange, successful ICE checks, authenticated UDP H.264, and MediaMTX RTSP readback.

## Next Recommended Actions

- Obtain the Monai app `result.uid` and target P2P skill / native offer values, then perform one live Type32 attempt with the issue-compatible LAN envelope.
- Continue the Type32 diagnosis without guessing the target P2P skill, optional token contents, or SDP fields.
- Continue through issues #2–#7 only with observed media/protocol behavior where required.

## Last Updated

2026-10-07
