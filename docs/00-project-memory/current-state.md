# Current State

Purpose: Current project phase, stable facts, blockers, and next recommended actions.
Read when: Starting or resuming project work.
Skip when: Only reading historical decisions or one-off command output.

## Phase

MQTT signaling integration and live media verification. GitHub issues #1–#7 are marked closed, but camera-to-RTSP acceptance is not proven.

## Current Top Objective

Obtain a target-camera answer over MQTT Protocol 302, then verify direct LAN UDP media, MediaMTX RTSP, and decoded console frames. The latest user directive supersedes waiting for an answer over TCP 6668.

## Native media integration (2026-10-07)

- The user confirmed sole authorship and primary PMM ownership transferred to `codex-monai-stream`. Inherited MQTT/console edits were preserved in local commit `f54ea57`; native startup integration uses sibling commit `bc8c8cf` while preserving primary per-segment KCP authentication. The child claim remains pending integration and live verification.
- MQTT now invokes native AUTH/version/video-start on KCP conversation 0, requires the 16-byte device local key and `MONAI_CAMERA_PASSWORD`, and joins all media workers before clearing session keys. Startup ACKs accept individually authenticated segments atomically. Empty trickle completion markers are accepted, the offer key is hex encoded, BUNDLE is declared, and ICE accepts the camera's controlling role.
- The sibling's recorded diagnostic obtained a TCP command-32 answer and controlled ICE after correcting the bare GCM JSON and SDP fields. This supersedes its earlier transport-only ACK observation for that diagnostic, but does not prove media or the requested MQTT route. Primary work retains MQTT as the requested default; no further TCP waiting attempt was made during this integration.
- Native TLS MQTT credentials can be supplied through `MONAI_MQTT_BROKER_URL`, `MONAI_MQTT_CLIENT_ID`, `MONAI_MQTT_USERNAME`, `MONAI_MQTT_PASSWORD`, and the matching `MONAI_ACCOUNT_UID`; native mode also requires the target moto ID. Partial inputs fail without falling back to another account. Saved web sessions remain supported.
- Full Go tests, vet, and the Go 1.23.9 Windows build pass after integration and native-UID correction. The target's current RTC configuration and media password remain unavailable. Separately issued native broker credentials are optional; the existing saved credentials can subscribe to the authenticated native UID as described below. The connected phone is unlocked, but the installed app is not debuggable and its current logs contain no RTC configuration/password fields. No credentials were printed or saved.
- The console reports LIVE only after a decoded frame, and reports interruption immediately when decoding fails. All six Python tests pass. Decoder opens/reads have one-second timeouts and retry waits are interruptible. A real socket accepting RTSP without replying stopped in 1.094 seconds, within the combined window-close wait. A six-second visible console check reported zero frames, disconnected/ingest-pending status, both workers stopped, and exit code 0. MediaMTX still returns RTSP 404; camera playback through this bridge remains unverified.
- The user confirmed live video in the official app on the unlocked connected phone and authorized tracing. Current app diagnostics show P2P connection success, but no target RTC password or MQTT credentials. External app log/crash folders are empty; Android denies private app access because the installed app is not debuggable. Existing research/session artifacts are being inspected read-only; the official app's playback does not establish bridge acceptance.
- Identity correction: The configured numeric Monai account ID received MQTT SUBACK 128. The user-provided native Tuya UID matches the saved authenticated `LoginResult.Uid`; both that native answer topic and the web MSID topic received SUBACK 1 with the same issued web credentials. The initial inference that all native answer topics were unavailable was too broad. The native SDK adapter now uses the authenticated login UID for offer/answer routing while preserving its issued web transport client ID, username, and password. A regression reproduced the previous MSID substitution and passes after the correction.
- A subsequent bounded MQTT offer using the native UID successfully subscribed/published but received no messages or target answer within 20 seconds. It sent a session disconnect and closed all resources; no media password was guessed. Fresh web home/room/shared inventory requests succeeded but contained no target device ID; the web camera-config request remains unsupported/denied for this target. Correct target moto/configuration and media-password acceptance remain unresolved.
- Read-only correlation found no exact target device ID or device local key (ASCII/UTF-16) anywhere in the 10.9 GB archived VHDX. Existing `memory_hits.txt` also lacks target ID, MAC, and raw/hex/Base64 local-key correlation. Password-shaped RTC records remain ambiguously associated with related product data and were not used. No emulator was started or archive changed. The user checked Settings/Feedback: it opens a standard support email form with optional user attachments, not a diagnostic export. No message was sent.
- Current stop condition: no remaining supported local retrieval path is evidenced for the target RTC configuration/password. A current authenticated Monai/OEM configuration export or supported SDK access is required before another changed-condition media attempt. Static APK inspection found bundled SDK QR-login functions but no Monai account-authorization UI wired to them; pairing QR flows were not used. Do not retry identical offers or treat app playback, granted subscriptions, or local tests as bridge completion.

## Latest MQTT Checkpoint (2026-10-07)

- `rtsp lan-start` defaults to MQTT signaling; `--signaling lan` retains the prior TCP path. MQTT selects the camera-associated saved session from the project-root `.tuya-data`, obtains current broker credentials, binds the host media endpoint, subscribes before publishing, sends a Protocol 302 offer with `path: mqtt` and explicit P2P skill, and publishes host candidates. A provisioned moto ID bypasses the unavailable generic web camera-config lookup.
- The first MQTT checkpoint used the saved web session's WSS broker transport and MSID for `header.from` and the answer subscription. The later identity diagnostic above confirmed native-UID subscription authorization, and current SDK routing uses `LoginResult.Uid`. Broker authorization still does not establish target-camera signaling acceptance.
- Live run on 2026-10-07 obtained MQTT credentials, connected/subscribed, and published the offer/candidate; no camera answer arrived within 20 seconds. The generic Tuya web portal returns HTTP 200/success=true for app info and MQTT credentials, but HTTP 200/success=false for this camera's configuration. MQTT timeout does not establish whether identity, authorization, moto ID, or offer compatibility is responsible.
- Incoming MQTT events are correlated to protocol, session, device, recipient, and optional moto/path fields. Answer and trickle candidates are restricted to the configured camera's UDP host address. The MQTT attempt is bounded on failure and does not repeatedly republish an unchanged failing offer; automatic recovery after a working session remains future live work.
- The SDP endpoint accepts both `imm` and `tuya` AES/KCP transport names. The MQTT offer uses the user-directed `tuya` / `AES/KCP 3` form and a hex-encoded media key. The receiver uses the answer key; actual key direction and codec compatibility still require a successful target handshake.
- Capture inspection: the supplied file is 7,180,076 bytes, with 7,007 frames and 6,992 UDP frames. All 6,407 camera packets with KCP PUSH at byte 4 structurally walk as standard 24-byte KCP headers with a 20-byte tag after each segment; 542 contain multiple segments. Earlier decimal-filter offset conclusions were invalid and discarded. The receiver now authenticates independently tagged segments before processing them and emits matching per-segment ACK tags; legacy aggregate-tag tests remain supported. Capture structure does not verify the actual HMAC key/algorithm or decrypted video.
- Latest live readback: RTSP DESCRIBE returned 404; OpenCV could not open/decode the stream. The initial visible console probe exited status 1. Follow-up reproduced the discovery UDP read outlasting the one-second window-close wait; reducing its socket polling timeout to 200 ms fixed shutdown. A fresh six-second visible console probe exited 0 with both workers stopped, but still reported zero decoded frames and disconnected status. Clean shutdown is proven; live playback is not.
- All preexisting uncommitted work is preserved. No service installation, publication, credential replacement, or camera setting changes were performed.
- Local validation: full Go tests and vet passed; the binary was rebuilt with Go 1.23.9. Six Python tests pass, including real-socket discovery shutdown, interruptible retry, and decoder-open-without-frames regressions that failed before their fixes. Formatting, diff whitespace, and launcher syntax checks passed. These are local checks, not camera acceptance.

## Stable Facts

- Monai-RTC is the active repository. `C:\Tools\Dev\monai-service` is archival research only.
- GitHub `main` is at `02c41cce7dbebd4f0ac5c98a90c8936b9b48ac6c`, with issues #1–#7 marked closed. Their closure notes and the architecture evidence boundary do not establish a live camera-to-RTSP stream.
- The camera's authenticated Tuya 3.5 commands 3/4/5 handshake succeeds with the current Go implementation.
- A live command-10 DP_QUERY is accepted after session negotiation and returns valid device state.
- Earlier primary Type32 attempts received only a status-0 transport ACK. The integrated sibling records a later answer and ICE success after wire/SDP corrections; primary MQTT and live-media acceptance remain pending.
- LAN Type32 offer JSON emits the archived capture's `msg.token` field plus `sub_dev_id`; the target camera has not confirmed that complete offer.
- The Windows user environment now has user-provided values for the Monai account UID, P2P skill, camera key, and moto ID; their literal values are intentionally absent from project files and output. `MONAI_SUB_DEVICE_ID` and `MONAI_LAN_TOKEN_JSON`, `MONAI_LAN_TCP_TOKEN_JSON`, and `MONAI_LAN_LOG_JSON` are not set.

## What Exists

- Go implementation for Tuya 3.5 framing, LAN 302 signaling, route-specific ICE host SDP, AES/KCP media ingest, RTP forwarding to MediaMTX, and a `rtsp lan-start` command.

## What Works

- Repeatable MediaMTX transport smoke test: `pwsh -NoProfile -File deploy/windows/tests/mediamtx_rtsp_smoke_test.ps1 -MediaMTXPath (Get-Command mediamtx.exe).Source` passed `DESCRIBE`, video/audio `SETUP`, `PLAY`, and received interleaved video/audio RTP; synthetic packets do not verify camera decoding or Monai audio codec mapping.
- Full `go test ./... -count=1` and `go vet ./...` pass, including synthetic media/RTP pipeline tests.
- The regression test for an answer embedded in the initial Type32 response failed before the handler change and passes after it; the full Go suite and `go vet ./...` pass on the changed source.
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
- The user-provided Monai account UID is available in the Windows user environment, but has not been independently matched to the Monai app login response's `result.uid`.
- A live `rtsp lan-start` attempt using the supplied UID, skill, moto ID, and key reached the Type32 answer wait and timed out; the ICE/STUN responder counted zero datagrams. The retry after adding inline ACK event handling produced the same result.
- A redacted read-only WebRTC config request using that archived generic Tuya session returned HTTP 200 with API `success=false`; it supplied no target `moto_id` or ICE metadata. The response body and all credentials were kept out of output.
- The archived LAN-tagged offer capture has empty `moto_id` and `sub_dev_id`, no `stream_type`, `msg.token` as an array of objects with string `urls`, and also `msg.tcp_token` and `msg.log`. Its device ID and account UID do not match the Monai target, so it is related-device evidence only. The builder retains the issue-requested `stream_type: 0`; target identity and token fields remain unverified.
- The bridge now rejects a missing LAN `p2p_skill`; the prior default `1635` came from a related camera and was not confirmed for this target.
- The LAN offer accepts raw `token`, `tcp_token`, and `log` JSON plus optional `moto_id` and `sub_dev_id` through environment variables; the local STUN token is sent under `msg.token` by default. The default stream selector is the issue-requested `stream_type: 0`.
- The camera's AES/KCP/IMM framing remains unverified. No authenticated live UDP media or RTSP playback has been observed.
- The Monai audio codec/payload mapping is unverified; AAC is not configured in the current MediaMTX SDP.
- Physical PTZ response, <250 ms glass-to-glass latency, audio playback, and uninterrupted console playback remain unverified.
- Windows service lifecycle remains open; the services have not been installed or exercised through reboot.

## Current Blockers

- Need an authenticated Monai/OEM session or target-specific MQTT handshake evidence. The available generic Tuya session connects to MQTT but has not produced a camera answer. A request for the path to any existing local Monai session/export is pending; do not ask for secrets in chat.
- Need successful MQTT answer/candidate exchange, direct ICE checks, authenticated/decrypted H.264, RTSP 200 with decoded frames, and live console playback. The referenced `memory_hits.txt` contains zero occurrences of the target device ID and is not target identity proof.

## Next Recommended Actions

- Reconcile a valid Monai session or a target MQTT offer/answer against the current adapter, then perform one bounded MQTT attempt. Do not resume TCP answer guessing or blindly repeat the unchanged MQTT offer.
- Once signaling returns an answer, verify ICE, authenticated UDP H.264, and real-camera RTSP readback before treating issues #1–#3 as acceptance-complete.
- Continue through issues #2–#7 only with observed media/protocol behavior where required.

## Last Updated

2026-10-07
