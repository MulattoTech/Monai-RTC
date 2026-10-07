# Current State

Purpose: Current project facts, acceptance boundary, blockers and next actions.
Read when: Resuming Monai-RTC work.
Skip when: Only inspecting unrelated historical evidence.

## Phase

Direct camera LAN signaling and ICE verified; media-start implementation awaiting target authentication and live video validation.

## Workspace and GitHub

- Active repository: `C:\Tools\Dev\Monai-RTC`; `C:\Tools\Dev\monai-service` contains archival research.
- New signaling/media-start changes are isolated in `C:\Tools\Dev\Monai-RTC-lan-wire`, branch `codex/lan-wire-repair`, based on `02c41cce7dbebd4f0ac5c98a90c8936b9b48ac6c`. They have not been integrated into main or published.
- GitHub main still points to that commit as checked on 2026-10-07. Issues #1-#7 are CLOSED remotely. Those states do not establish their live acceptance criteria.
- Preserve the primary checkout's existing inline-answer fix, console changes and other dirty files. The inline-answer source/test changes have also been applied to the isolated branch.

## Verified on the target camera

- Tuya 3.5 commands 3/4/5 negotiate a session; command 10 returns device state.
- Command 32 now receives a real SDP answer, host/server-reflexive candidates and an explicit empty candidate completion marker.
- The camera contacts the route-local STUN responder and establishes a direct ICE UDP pair between host `192.168.1.243` and camera `192.168.1.209`.
- Required corrections: bare command-32 JSON inside GCM; 32-hex-character SDP AES key; BUNDLE group matching media mid; support for answer transport `tuya`; empty end-of-candidates; bridge as controlled ICE peer. Two controlling peers produced role-conflict errors.
- The user-provided account UID, P2P skill, moto ID and local key were sufficient for signaling with the default local STUN token. No extra archived tcp_token/log/sub-device value was needed for this result.

## Implemented and locally checked

- Conversation-0 AUTH, version and three media-start commands, AES-CBC encryption and HMAC-SHA1 framing. The media password is derived from this camera's rtc.config.password and local key, following a related-camera primary implementation.
- Authenticated cumulative/selective ACK tracking, bounded startup retries, inbound control PUSH ACKs, and re-ACK of already delivered duplicates.
- Context cancellation closes idle ICE readers; the runner joins receiver/sender teardown before clearing the media key.
- CLI reads the camera media password from `MONAI_CAMERA_PASSWORD` or an environment variable named by `--camera-password-env`. It rejects missing configuration before opening sockets.
- Synthetic startup/media tests pass, including a real Pion ICE pair. Focused lanmedia and lanstream suites passed three consecutive runs after the teardown correction. The independent review accepted the correction and found no further concrete regression in that path.
- Final local checks after the combined source changes: `go test ./... -count=1 -timeout 60s`, `go vet ./...`, Windows executable build, CLI help and `git diff --check` passed. Live camera tests were not repeated without the missing media credential. The race detector was not run because the available Windows toolchain lacks a configured C compiler.
- Previous synthetic MediaMTX RTP/RTSP tests established transport wiring only. Previous local service/console checks do not establish live camera or Windows service acceptance.

## Remaining acceptance and blocker

- No authenticated Monai media, decoded H.264 or camera RTSP playback has been observed. The port-8554 server has not established the camera stream.
- The exact target camera's `rtc.config.password` is unavailable in the inspected archive/captures. Related-device heap/SDP data must not be used as target credentials.
- ADB is connected to the user's phone, but the phone is locked. The user has been asked to unlock it and open Monai live view, or have Antigravity identify an existing local target configuration record. Do not bypass the lock screen or guess a password.
- The password is a camera/P2P configuration value, not the user's account login password. Keep it and all keys/tokens out of Git, chat, command arguments and logs.
- Startup AUTH and media framing come from related Tuya evidence and still need Monai validation. KCP ACK receipt alone does not establish authentication acceptance.
- Audio codec mapping, continuous playback, latency, physical PTZ acceptance, recovery timing and installed service/reboot behavior remain unverified.

## Next Actions

1. Obtain the exact target rtc.config.password through the unlocked paired app or Antigravity's local record, without echoing it.
2. Coordinate camera probe ownership with Antigravity, then run a bounded bridge attempt using the new implementation.
3. Require authenticated media counters, valid H.264 decode and RTSP readback before claiming a stream. Investigate actual framing evidence if reception differs from the reference implementation.
4. Integrate the isolated changes while preserving primary edits, rerun primary verification, then finish the remaining live issue acceptance criteria.

## Last Updated

2026-10-07
