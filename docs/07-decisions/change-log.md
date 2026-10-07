# Change Log

Purpose: Chronological record of durable project behavior, requirement, implementation, and operation changes.
Read when: You need recent durable changes or must record a state-changing task.
Skip when: You only need the active task or current state.

## 2026-10-07

- Owner-requested closeout: stop implementation after publishing this checkpoint to private main. Rebuilt the README and added ROADMAP.md with detailed completed engineering workstreams, thirteen deferred deliverables, acceptance gates and a mapping from the original seven closed issues. Future direction includes a common Monai/Wyze/Axis dashboard and Sprout Track, Baby Buddy, HomeKit or similar connectors; none of those integrations is claimed implemented.
- Final verification: Go tests/vet/build, 15 Python tests and isolated HEVC+L16 RTSP transport pass. Rebuilt native runtime serves 3840x2160 HEVC; compatible browser relays serve 3840x2160 and 854x480 H264 with Opus. Qt audio writes 257,024 bytes in an 8-second probe without overruns/errors. Audio fidelity remains unresolved against the clear official app.
- Closeout fixes: preserve partial PCM writes, use the actual QtAudio enum namespace and an explicit zero-argument state slot, and bound FFmpeg startup probing. Disabled the unimplemented lullaby button. Restored diagnostic Android root flags to disabled. Preserved target runtime recovery records under the owner-authorized private recovery directory.
- Current APK correction: DP248 action 2 is stop/close (closeBarPermanently); action 1 pauses and action 0 plays/resumes. Physical catalog playback and talk remain unverified.

- Audio receive: native query2 returned [0,1,129,3,1,0]. Verified16kHz mono PCM16; convert little-endian PT99/ms to network L16 PT97/16kHz. Native RTSP exposes HEVC+LPCM; browser relays expose H264+Opus. Decode48000samples/3s succeeded. User hears audio but reports hollow/distorted quality in console AND Pixel browser; official Monai sounds clear. A4000sample exact roundtrip match and sequence/timestamp checks narrow remaining diagnosis; audio is not accepted complete.
- Qt audio: use resolved FFmpeg plus selectable QAudioSink output, microphone/output settings, gain and bounded limiter.13Python tests and Go tests/vet pass. Microphone transmission remains pending.
- Documentation: added PROTOCOL_REFERENCE.md preserving wire framing/conversions, target DP mapping, APK method provenance, talk packet layout and camera-fleet adapter/overlay boundaries. Explicit owner requirement: common Monai/Wyze/Axis interface and future baby-awake overlay; do not claim other-camera support yet.

- PTZ repair: direction-only control caused continuous motor motion. Added typed DP116 stop, bounded movement, release/EOF handling, a fresh stop context on cancellation, and asynchronous STATUS-frame filtering. Hardware ACKs and owner physical acceptance now confirm stopping. Full Go tests/vet and9Python tests passed.
- Pixel Wi-Fi diagnosis: LAN-IP HTTP and WebRTC work; router DNS has no bare Windows hostname. Owner confirmed moving video at http://192.168.1.243/camera.html.
- Audio remains active: PT99 live measurements show512bytes/16ms and PCM-like samples; query metadata before publishing audio. User requests listen, selectable microphone/talk, and lullabies; existing placeholders are not acceptance.

- Browser/quality milestone: native 2/4/8 produced 848x480, 1920x1080, 3840x2160. Implemented typed loopback quality control, real Qt6 selector, hidden/error-reporting PTZ worker, H264 AMF full/480p relay, and tracked/deployed camera page. User confirmed BOTH browser modes work on wife's computer.
- Corrected camera HEVC PT95 to dynamic PT96 and millisecond timestamps to 90kHz. MediaMTX now recognizes H265 and caches parameters. AMF periodic forced IDR frames allow browser readers to join.
- Fixed observed Pion concurrent-close panic with shared endpoint ownership; 50 regression repetitions pass. Correlate session-tagged LAN events and tolerate UHD reassembly bursts. Latest native Qt6 runtime decoded 117 frames at 3840x2160 in 10s. Audio, physical PTZ, service lifecycle and full AI/settings parity remain pending; static APK capability inventory is recorded in architecture.


- Native independent video milestone: exact target runtime credential, LAN command32 answer, controlled ICE, authenticated AES/KCP, HEVC PT95, MediaMTX and Qt6. Fresh vault-backed launch decoded 382 frames at 1920x1080 in30.05s after phone playback and diagnostic Android stopped. Earlier no-LAN-answer/no-live-video conclusions are superseded.
- Added explicit Windows Credential Manager provisioning/fallback and private camera recovery JSON/restorer, with owner authorization for plaintext private GitHub history. Values remain excluded from output. Preserved reusable target-bound Frida trace source.
- User requests push/sync into main, full Qt6 Monai control/AI/configuration parity, working PTZ/quality controls, H264 browser compatibility, and verified 480p/4K. These expanded behaviors are tracked as pending until independently verified.


- Authorized diagnostic runtime: created a separate `Pie64_4` Android instance from copied boot/root disks and a fresh data image, preserving the original emulator data and physical phone. Enabled diagnostic root only for that instance, installed official Monai APK splits from the phone, and verified a Frida 17.23.0 loopback connection. Monai requires Play account licensing before staying open; user sign-in is pending. No target RTC credential or native camera frames have been obtained from this step.
- UI helper diagnosis: supported Computer Use retries and client reset still return native pipe error 2 although a helper process exists. Host/session recovery is required; no manual helper binary or alternate UI automation was introduced.

- Change: Preserved inherited work in local commit `f54ea57` and integrated native media startup from `bc8c8cf` into MQTT. The merged receiver retains per-segment authentication; startup ACK handling now shares it and rejects partially authenticated batches. MQTT can use issued native TLS credentials while preserving their client, account, and username identities; partial native configuration fails before connection.
- Verification: Three integration regressions first reproduced rejected per-segment startup ACKs, empty candidate markers, and missing local-key preflight. Focused and full Go tests pass after fixes; a duplicate test introduced by the merge was removed after confirming both bodies were identical. Real native authentication and camera frames remain pending.
- Runtime boundary: User confirmed exclusive authorship. The target media password is absent. The connected Pixel is now unlocked with Monai foregrounded; the non-debuggable app's existing logs expose no usable RTC configuration. Requested an existing authenticated local export without asking for secrets in chat. No credential changes, camera reset, or external publication occurred.
- Change: Console LIVE status now requires a decoded frame, with immediate disconnected status on decode failure. Regressions first reproduced false LIVE and a retry sleep outlasting shutdown, then passed after fixes. Decoder opens/reads now have one-second timeouts and retry waits are interruptible. All six Python tests pass; a real nonresponsive RTSP socket stopped in 1.094 seconds. The visible console check exited 0 with both workers stopped, zero decoded frames, and ingest-pending status. RTSP remains 404.
- Runtime update: User confirmed official-app live video on the unlocked phone and authorized tracing. App diagnostics report P2P success but no target authentication material; external log/crash directories are empty and private data is inaccessible to the non-debuggable app's ADB shell. Continue scoped read-only archived-session analysis; official-app playback is not bridge proof.
- Authorization diagnostic and correction: Saved web credentials received CONNACK 0 and SUBACK 128 for the configured numeric Monai UID, but SUBACK 1 for both the authenticated native Tuya UID and web MSID. The initial inference of a blanket native-topic restriction was incorrect. SDK routing now uses the saved `LoginResult.Uid` while retaining the issued broker login; its regression failed before the fix. A bounded native-UID MQTT offer still received no messages/answer in 20 seconds. Web home/room/shared reads succeeded without the target device; target RTC configuration remains unresolved.
- Archive/UI boundary: Whole archived VHDX and scoped memory-record correlation found no exact target device/local-key binding; ambiguous RTC passwords were not tried. User checked Settings/Feedback and found only a support email form, with no generated diagnostic export. No email was sent.

- Change: Fixed console discovery-thread shutdown by bounding idle UDP reads to 200 ms, below the window's one-second shutdown wait; also closes the socket if binding fails.
- Verification: A real-socket regression reproduced the old thread exceeding the close deadline, then passed after the fix. All four Python tests pass. A six-second visible console probe exited 0 with video/discovery workers stopped; RTSP still returned 404 and zero frames were decoded.
- Remaining blocker: Saved local sessions are unchanged and no authenticated Monai/OEM export was found in the scoped project research inventory. Live MQTT answer/media acceptance still needs target authorization or handshake evidence; no unchanged offer was retried.

- Change: Added MQTT Protocol 302 signaling as the `rtsp lan-start` default, with the legacy TCP path available through `--signaling lan`. The MQTT adapter uses the camera-associated saved session, bounded broker operations, correlated answer/candidate dispatch, and camera-only UDP host candidates. It passes the answer media key to the existing RTP pipeline. Local launcher now selects MQTT and resolves `.tuya-data` from the project root; all local session files and capture logs are ignored.
- Change: Added support for separately authenticated KCP segments within one UDP datagram and matching per-segment ACK tags. Capture structure supports this boundary in 6,407 camera PUSH packets (542 with multiple segments); actual HMAC/decryption remains unverified without a target session key. A decimal-versus-hex audit mistake was corrected before any header-layout implementation change.
- Verification: Full `go test ./... -count=1`, `go vet ./...`, Go 1.23.9 executable build, three Python status tests, Go formatting, PowerShell launcher syntax, and `git diff --check` pass. Regression tests reproduced rejected `tuya` answer SDP, per-segment HMAC failure, and an indented-candidate filter bypass before the respective fixes. Independent review checked MQTT lifecycle/routing and capture framing.
- Live result: Stored generic Tuya credentials connected/subscribed and published the offer plus host candidate; no camera answer arrived in 20 seconds. The same account's camera-config API returns `success=false`. RTSP DESCRIBE remains 404, OpenCV opens/decodes no stream, and a visible six-second console probe reported zero frames and exited status 1. No live-video success or clean GUI acceptance is claimed.
- Remaining blocker: Need authenticated Monai/OEM signaling or target-specific handshake evidence; existing web MSID routing is internally consistent but unproven for this target. Do not repeat unchanged offers, wait for TCP answers, or label the stream live. No commit, push, service installation, or credential changes were made.

- Change: `OfferAndAwaitAnswer` now handles an answer or candidate carried in the initial command-32 ACK payload instead of discarding that payload.
- Verification: The new inline-answer regression test failed before the change and passed after it. `go test ./... -count=1`, `go vet ./...`, and `git diff --check` pass. A live retry using the user-provided runtime settings still timed out awaiting an answer and recorded zero STUN datagrams.
- Remaining risk: Target LAN `token`, `tcp_token`, and `log` fields and sub-device identity are not provisioned; the camera has not returned an answer/candidate or UDP media. GitHub marks issues #1–#7 closed, but end-to-end acceptance remains unverified.

- Security correction: Removed the camera local key from the tracked camera profile, README example, architecture notes, and hardware test scripts. The hardware tests now require `MONAI_CAMERA_LOCAL_KEY`; the service contract checks that no key is embedded in the profile or scripts.
- Verification: The contract test failed while `config/cameras.json` still held a key, then passed after cleanup. A local scan against the prior configured value found no occurrences in tracked working files; Python syntax checks pass.
- Remaining risk: GitHub `main` still serves a camera config containing this key; the repository is currently private, and repository history may retain it. No remote write, history rewrite, or camera re-pair/rotation was performed.

- Evidence correction: Compared the archived LAN offer's `header.to` and `header.from` against the configured Monai device identifiers and saved Tuya UID; neither matches. The capture is related-device evidence, not target confirmation. Restored optional LAN ID overrides and the issue-requested `stream_type: 0` rather than treating the unrelated capture as authoritative.
- Verification: The LAN runner offer test now covers environment-configured identity fields, `stream_type: 0`, and preservation of `token`, `tcp_token`, and `log` JSON.
- Remaining risk: The Monai target's account UID, P2P skill, identity fields, token contents, answer, ICE checks, and media still require target-specific evidence.

- Change: Service installation now checks that the machine `MONAI_CAMERA_LOCAL_KEY` is exactly 16 UTF-8 bytes before copying or installing services.
- Verification: Extended the service-contract test; it failed before the preflight change and passes afterward. Installer, uninstaller, and contract-test PowerShell AST parsing pass. No service installation was performed.
- Remaining risk: Service installation, SCM startup, and reboot behavior remain unverified, and the target account UID/P2P skill are still unavailable.

- Change: Made LAN session shutdown close the TCP socket before waiting for in-flight authenticated reads/writes, then erase the derived key under a session lock.
- Verification: The new close/read regression test failed first with frame authentication failure, then passed after synchronization. Full Go tests, `go vet`, Windows build, service contract test, MediaMTX RTP/RTSP smoke test, and `git diff --check` pass. The race detector remains unavailable because the current Go toolchain has CGO disabled and no C compiler is configured.
- Remaining risk: Live Type32 answer/ICE and camera UDP media still require the Monai account UID and confirmed target-camera offer values.

- Verification: Added a supervised retry regression that simulates one network-failed attempt, restores connectivity, and confirms a successful retry in under two seconds. Repeated focused runs and the full Go suite pass.
- Remaining risk: This exercises retry scheduling with a simulated attempt; it does not prove camera handshake or Wi-Fi recovery timing on hardware.

- Evidence correction: The archived LAN-tagged Type32 capture uses `msg.token` (array of objects with string `urls`) rather than `msg.udp_token`. Updated the offer builder, environment name to `MONAI_LAN_TOKEN_JSON`, tests, and architecture notes to match the captured LAN field while keeping cloud WebRTC token fields separate.
- Change: Routed audio RTP to the same MediaMTX UDP source port as video and removed the separate audio-ingest CLI setting. MediaMTX's RTP source is one UDP listener that dispatches tracks by RTP payload type.
- Verification: Regression tests failed first on the incorrect `udp_token` field and on the separate audio setting. The updated offer tests pass; the isolated MediaMTX smoke test now reads interleaved H.264 and PCMU RTP after RTSP video/audio setup.
- Remaining risk: Live Type32 answer/ICE, camera video, and Monai audio codec mapping remain unverified.

- Change: Documented the repeatable isolated MediaMTX RTP/RTSP smoke-test command in the README.
- Verification: The PowerShell smoke test passed (`DESCRIBE=200`, `SETUP=200`, `PLAY=200`, interleaved video RTP received); the service contract test and `git diff --check` passed.
- Remaining risk: Synthetic RTP proves transport wiring only; camera signaling, media decoding, and live playback are still unverified.

- Evidence: Ran an isolated MediaMTX v1.21.1 instance on alternate ports using the repository RTP path settings; synthetic RTP made the path online with H.264/G.711 tracks, RTSP `DESCRIBE`/`SETUP`/`PLAY` returned 200, and interleaved video RTP reached the client. The temporary process was stopped; the existing port-8554 service remained intact.
- Remaining risk: Synthetic transport does not prove camera media framing, valid decoded video, or live playback.
- Change: Bound the route-local UDP socket explicitly for Pion ICE and requested a 4 MiB receive buffer for bursty media traffic.
- Verification: Added tests for receive-buffer configuration and error propagation; synthetic ICE peer exchange, full Go tests, vet, and Windows amd64 build pass.
- Remaining risk: The OS-effective buffer size, raw packet loss, and Monai camera media framing remain unverified on hardware.
- Change: Set `hidewindow=true` for both WinSW services to enforce silent startup and added service-contract assertions for each wrapper.
- Verification: The contract test failed before the XML change, then passed; both WinSW XML files and the installer PowerShell parse successfully.
- Remaining risk: SCM installation, reboot startup, and actual live-stream availability remain unverified.
- Change: Set issue #4 active-stream stall detection to 750 ms with 100 ms polling, preserved a five-second first-video startup grace, and bounded reconnect backoff to 250–500 ms.
- Verification: Regression tests failed before the policy changes, then passed. The local detection-plus-wait budget is at most 1.35 s before a new session attempt; full Go tests, vet, and Windows amd64 build pass.
- Remaining risk: Handshake and ICE establishment are outside that local budget; <2 s end-to-end recovery on the camera/network remains unverified.
- Change: Updated WinSW bridge arguments and installer preflight to require and pass the target camera's positive `MONAI_CAMERA_P2P_SKILL`.
- Verification: Added a service contract test that failed before the XML/installer change and passes now; WinSW XML parsing and PowerShell AST parsing pass.
- Remaining risk: No service was installed or exercised through SCM/reboot; the target P2P skill is still unknown.
- Change: Added the LAN `stream_type` field and set its current runner value to HD (`0`); session and trace IDs remain fresh per offer.
- Verification: The new offer-field regression test failed before the field existed and passes with `stream_type: 0` serialized.
- Remaining risk: The camera has not returned a signaling answer or media for this complete offer.
- Change: Corrected Tuya 3.5 response-sequence handling, wired the LAN stream runner and MediaMTX RTP ingest path, and added heartbeat/reconnect monitoring, audio RTP forwarding, local PTZ dispatch, truthful frame-read telemetry, and WinSW packaging.
- Evidence: `go test ./... -count=1`, `go vet ./...`, Windows amd64 build, and live 3/4/5 session negotiation pass.
- Remaining risk: Physical Type32 answer, ICE, camera UDP media, RTSP playback, audio/PTZ/latency acceptance, and service lifecycle remain unverified.
- Change: Removed the implicit `p2p_skill=1635` fallback and made `rtsp lan-start` require an explicit target-camera value.
- Reason: `1635` was observed on a related camera only; the Monai target's value is unconfirmed, and a Type32 ACK without an answer does not validate it.
- Verification: Added a regression test that failed when a missing skill was accepted and passed after adding the guard.
- Remaining risk: Target P2P skill, Monai UID provenance, full Type32 answer, ICE, live media, and RTSP playback remain unverified.
- Evidence update: The current bridge issues command 10 (`DP_QUERY`) after 3/4/5 because that command was accepted live and returned device state; command 16 (`DP_QUERY_NEW`) previously ended in EOF. This supersedes the earlier command-10 removal note below.
- Change: Added environment-only pass-through for captured native LAN offer fields and preserved arbitrary JSON shapes for `udp_token`.
- Verification: Added a regression test that initially failed to compile because the runner could not pass these fields, then passed after implementing the mapping; focused bridge tests pass.
- Remaining risk: No target-camera capture supplied these values, and live Type32, ICE, media, and RTSP behavior remain unverified.
- Evidence: A redacted read-only WebRTC config request with the archived generic Tuya session returned HTTP 200 but API `success=false`, with no target Moto ID or ICE metadata. Credentials and response text were not emitted.

## 2026-10-06

- Change: Removed the generic DP_QUERY preflight after a live camera returned EOF. The bridge now sends IPC_LAN_302 directly after commands 3/4/5, matching the Monai issue acceptance path.
- Evidence: Fresh live 3/4/5 negotiation passes; synthetic direct Type32 ACK/answer exchange passes. Live Type32 remains pending the Monai UID.
- Remaining risk: The live offer envelope, camera UDP video, and RTSP playback have not yet been verified.
- Change: Added H.264 RTP parsing for single-NAL, STAP-A, and FU-A packets; validates SPS/PPS identifiers, logs the first valid sequence headers, and tracks RTP sequence gaps. The console live badge now uses the decoded frame height.
- Evidence: Added H.264 parser, malformed-packet, receive-counter, and HUD badge tests; Go and Python unit tests pass.
- Remaining risk: No live camera NAL, UDP loss, PTZ, resolution, or latency evidence has been captured.
- Change: Added command-specific 15-byte version-header handling for outgoing and incoming payloads.
- Evidence: Added regression coverage for command header exceptions and a synthetic direct session/offer/answer exchange; `go test ./... -count=1` and `go vet ./...` pass.
- Remaining risk: Live Type32, media, and RTSP remain unverified.

