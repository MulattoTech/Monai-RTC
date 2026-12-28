# Monai protocol and fleet integration reference

Purpose: Preserve the working transport, conversion rules, control mappings, and
reverse-engineering provenance so another camera adapter can reuse the bridge.
Evidence date: 2026-10-07. Camera firmware SDK6.2.13, Tuya3.5, product h3qx6b3ufcatrero.

## 1. What is verified

Independent native camera video works with the phone live view and diagnostic
Android instance closed. Clarity2/4/8 produced848x480/1920x1080/3840x2160.
The owner confirmed4K and480p browser playback on another PC, Pixel playback
over Wi-Fi, and physical PTZ stopping correctly on release. Native audio now
decodes as16kHz mono PCM; owner heard it but reported low level/hollow sound.
Listening gain and selectable Qt audio outputs address playback level; audible
quality requires another owner check. Talk and music selection are still under
implementation. APK symbol or bytecode evidence alone is not hardware acceptance.

## 2. Complete media path

```mermaid
flowchart LR
  C[Monai camera] -->|Tuya3.5 TCP6668| S[LAN command32 SDP and ICE]
  S --> I[Direct LAN ICE and STUN]
  C -->|UDP| I
  I --> H[HMAC-SHA1 verification]
  H --> K[KCP ordering and ACKs]
  K --> D[AES128 CBC and PKCS7]
  D --> M[IMM media frames]
  M --> V[HEVC PT95 ms to PT96 90kHz]
  M --> A[PCM16LE PT99 ms to L16 PT97 16kHz]
  V --> X[MediaMTX UDP10000]
  A --> X
  X -->|RTSP8554 HEVC and L16| Q[Qt6 desktop and NVR]
  X --> F[FFmpeg AMD AMF H264 and Opus]
  F --> B[Full resolution and480p MediaMTX paths]
  B -->|WHEP WebRTC9889| W[Browser and phone]
```

The KCP implementation decrypts each authenticated PUSH segment before complete
message assembly. The diagram groups these stages conceptually; do not decrypt
an entire reassembled ciphertext as one CBC message. Each segment has its own IV.

### Signaling and session keys

- Tuya3.5 uses TCP6668, session commands3/4/5, authenticated framing and a derived
  session key. Exact byte framing and derivation are in
  `pkg/tuya/lan302.go` and its independent fixtures.
- Prime the camera with DP_QUERY, then send IPC_LAN_302 command32. Corrected
  framing and SDP produce a real answer on this camera. The historical claim
  that LAN never answers was disproven; do not revive that blocker.
- Offer headers contain a unique session/trace ID, exact device/account IDs,
  `path=lan`, and target P2P skill1603. Use the route-selected local IPv4
  candidate, not an arbitrary virtual adapter. ICE is controlled on our side.
- The answer advertises `m=application ... tuya6001`, AES/KCP suite3, and the
  per-session AES key. Never substitute the LAN local key for this media key.
- MQTT302 offer/answer/candidate support remains available in `mqttCamera.go`,
  `mqtt.go` and `lanstream/mqtt.go`. It has no equivalent target-answer proof.
  The known cloud topics are `/av/moto/{motoId}/u/{deviceId}` and `/av/u/{uid}`.
  MQTT signaling does not imply cloud video relay.

### Authentication and native startup

Conversation0 carries native media commands. The104-byte AUTH PDU contains
magic0x12345678, command0, a32-byte username area (`admin`), and64-byte password
area. Its wire password is hex MD5 of `rtcPassword + "||" + localKey`.
The exact target RTC password was correlated from the official app's
CameraInfoBean and ConfigCameraBean to this device, then tested independently.

Later control PDUs use little-endian32-bit fields:

| Offset | Meaning |
| --- | --- |
|0|magic0x12345678|
|4|request identifier|
|8|request0 / response1|
|12|command, with subtype in the upper16bits when present|
|16|body length|
|20|body|

Verified startup order: AUTH; VERSION10; clarity9; microphone/start6;
subtype4/start6; audio query2. Bodies are preserved in `lanmedia/control.go`.
QueryAudioInfo2 has a four-byte channel0 body. Command9 has `{0, clarity}`.
Commands are retransmitted until authenticated KCP acknowledgements arrive.
ACK receipt alone is not proof of decoded media.

### UDP integrity, KCP and IMM

-20-byte HMAC-SHA1 tags authenticate KCP data with the media key. The target
  can place tags after individual concatenated segments. Validate every tag
  before acknowledging or changing sender state.
- KCP header24bytes uses little-endian fields; PUSH0x51, ACK0x52. Conversations:
  0control/startup,1video,2audio. Handle cumulative UNA and selective ACKs.
- Each encrypted segment starts with a16-byte IV followed by AES128-CBC data
  with validated PKCS7 padding. Authenticate first. Never publish bad-HMAC data.
- IMM wrapper is28bytes, or36 when the flags at offset16 equal8. Its final
  uint32 declares the following RTP-like frame length. The frame header is
 12bytes. RTP sequence/timestamp/SSRC use network byte order.
- Native video PT95 is HEVC on this camera. Its timestamps are milliseconds:
  live20fps deltas49/50/51. Remap to dynamicPT96 and multiply timestamps by90.
  Keep original sequence, SSRC, marker and HEVC payload. Reserved PT95 caused
  MediaMTX to identify Generic media and browsers to reject the stream.
- Preserve HEVC VPS/SPS/PPS and periodic keyframes. MediaMTX caches parameter
  sets after correct dynamic payload declaration.

### Audio format proof and conversion

Query2 returned six little-endian integers:
`[0,1,129,3,1,0]` (channel, enabled, codec, rate index, bits index, channel index).
Native codec0x81 is PCM. The SDK GetSampleRateByIndex table maps3 to16000Hz.
Live PT99 packets carry512bytes every16ms:256 signed16-bit mono samples.
The sample payload is little-endian. IMM metadata was `0200030000000100`.

The Monai adapter only enables its PT99 conversion after this exact supported
description. Swap each16-bit sample to network byte order; remap PT99 to97;
multiply millisecond timestamps by16. Advertise `L16/16000/1` in SDP. This is
not a universal interpretation of PT99 for other products.

Native RTSP verification found HEVC3840x2160 plus pcm_s16be16000Hz mono.
Three seconds yielded48000 decoded audio samples. Browser relays encode Opus;
WebRTC's Opus SDP clock is48000Hz. Audio mute/gain is a client preference.
DP160 is the camera's speaker volume; it is not microphone/listening gain.

The measured RTP-to-RTSP roundtrip preserved 4,000 consecutive PCM samples
exactly, with no sequence gaps in the bounded packet capture. The current APK
Java playback wrappers pass native PCM to AudioTrack without visible Java DSP.
Native SDK effects exist, but their receive-path configuration is unproven. These
observations narrow the investigation; they do not resolve the owner-reported
hollow/distorted audio compared with the official app.

## 3. Desktop, browser, and recovery details

- `/MonaiBabyCamera`: native HEVC and L16 for desktop/NVR.
- `/MonaiBabyCameraBrowser`: H264 at actual camera resolution, up to4K, plus Opus.
- `/MonaiBabyCamera480`: H264 scaled to480lines, plus Opus.
- AMD AMF needs regular forced IDRs and repeated headers for new viewers.
  `-g` alone did not give reliable joinable frames. Relay settings and explicit
  libx264 option are in `start_browser_relay.ps1`.
- A camera quality change restarts the encoder. Otherwise FFmpeg can retain
  its old output dimensions and upscale SD back to4K. Browser quality changes
  only select a viewer path; native camera quality changes affect all viewers.
- `web/camera.html` uses MediaMTX WHEP reader. Dimensions and LIVE come from
  decoded frames. A stalled stream triggers reconnect.
- Pixel works at `http://192.168.1.243/camera.html`. The router has no DNS record
  for the bare Windows hostname. A Windows hosts entry is not portable to phones.
- Endpoint and Pion connection share one close owner. Concurrent raw close
  paths previously caused a close-of-closed-channel panic. Tests cover shared
  closure, control cancellation and malformed/local-only HTTP requests.

## 4. Physical and app controls

| Capability | Protocol | Evidence/status |
| --- | --- | --- |
|PTZ|DP119 enum strings0up/2right/4down/6left; DP116 booleantrue stop|Owner verified movement and stopping|
|PTZ calibration|DP132 boolean true|The installed app confirms before sending it. The portal requires a fresh position with privacy off before sending one request. The acknowledgment confirms command receipt. Motor completion remains unverified. [Tuya IPC configuration](https://developer.tuya.com/en/docs/iot-device-dev/ipc_basic_solution_configuration?id=Kayhjmxb2v9li)|
|Quality|native command9, values2/4/8|Measured480p/1080p/4K|
|Listen|conv2 PT99 converted as above|Decoded; owner reports hollow/distorted quality; fidelity unresolved|
|Camera speaker volume|DP160 integer 0–100|The native app sends the slider's integer value. The portal verifies fresh readback. Physical speaker output at 0% remains unverified.|
|Music play|DP248 string containing JSON action0, type, optional albumId/audioId|Exact APK schema; catalog/hardware playback pending|
|Music pause/resume|DP248 `{"action":1}` / `{"action":0}` as string|Exact APK schema; physical acceptance pending|
|Music stop/close|DP248 `{"action":2}` as string|The portal requires fresh playing or paused status and verifies stopped status after the write. Physical acceptance pending.|
|Cry detection/soothing|DP250 JSON string; detectionOpen,humOpen,sen,comfortOpen,startTime,endTime|The app sends the times together in seconds since midnight. Scheduling is separate from music playback.|
|Sleep schedule|DP249 JSON string; open,startTime,endTime|The app uses seconds since midnight. The web editor preserves the existing on/off value and verifies both times after its write.|
|Sleep/wake detection|DP239 boolean|Enabling requires a fresh report that tracking is off. Independent of manual privacy and the DP249 schedule.|
|Face covering/missing|DP251 JSON string; integer faceCover and faceMiss flags, mode 0 After sleep and 1 All day|Target readback and installed Android app. Standalone edits preserve other fields and require readback.|
|Virtual fence sensitivity|DP236 integer 1–3|APK writes this field independently. Web read/write supported when reported by the bridge. Target change and reconnect readback pending.|
|Virtual fence region|DP237 JSON-array string of 3–8 alternating x/y normalized pairs. A save enables the fence with DP235 and includes the current DP236 sensitivity.|Web drawing and edits require tracking off. The bridge compares the current boundary, sensitivity, enablement and image rotation, then checks readback. A live write and a matching boundary event remain unverified.|
|Light|DP255 JSON appears in APK; absent from target status|Do not invent support/defaults|

PTZ motor movement is continuous until STOP. Never send direction alone, and
never terminate the control process before it sends STOP. The Qt implementation
uses press/release, stdin EOF and a1.5s cap; CLI default250ms. A fresh stop context
is used even after movement cancellation. DP status8 may precede control13 ACK.

The installed `FaceDetectionActivity` writes the DP251 flags as integers. In
some changes it also sends DP239 for sleep detection or disables human follow
through DP241 or the `hfOpen` member of DP250. The portal can make standalone
edits when the camera already reports the required state. Enabling the first
face alert requires tracking to be off, and active after-sleep alerts require
sleep detection. Changing the mode while both face alerts are off does not
require sleep detection. Coupled changes and notification parity are pending.

The bridge accepts typed settings from unsolicited status reports on the
active LAN session. Partial reports update the reported fields in the read
cache. Settings edits still require a fresh query and a camera readback.
The bridge accepts one settings transaction at a time across local, LAN and
remote gateways. An overlapping refresh or edit receives HTTP 409 before a
device query or write. Clients can refresh and submit a new edit after the
earlier transaction finishes. Cached reads and unsolicited reports can continue
during the transaction.

The Android app's camera tracking choices map to DP241 on legacy firmware:
`0` is Off, `1` is Baby only, and `2` is Everyone with baby priority. If the
camera advertises `hfV2` in DP253, the bridge uses the `hfOpen` flag and
`hfMode` selector in DP250, preserving its other members. A standalone edit
to an active mode requires fresh reports for virtual fence, sleep detection,
face covering, and face missing. If any are active, confirmation must name
the exact conflicting settings. The bridge sends one command with the mode
and the acknowledged changes. It then verifies the mode and all four
prerequisites. Turning tracking off needs only the current tracking value.
Tuya documents alert history through the IPC Message Center. The target's
Monai alert records and related media have no verified LAN response format.
[Tuya IPC message center](https://developer.tuya.com/en/docs/app-development/ipccamera?id=Ka8qhzhuq9anj)

### Music catalog and app provenance

`HDSootheDpHelper.sendListenMusicDp` wraps non-null action/type/albumId/audioId/
loop/closeTime fields into a JSON string under DP248. HDSoothePlaybackMgr
uses status 1 playing, 2 paused, and 0 stopped, and consumes title metadata.
Its `closeBarPermanently` sends action 2; pause sends action 1 and play/resume
sends action 0. Types and IDs are
server-populated; no hardcoded catalog was found.

- `HdMgr.requestListenMusic`: authenticated GET `/hd/bbm/listen/get?deviceId=...`.
- Custom care audio: GET `/hd/bbm/device/monitor/music/care/audio/list`.
- Care configuration: POST `/hd/bbm/device/config/set` with monitorConfig.musicCare.
- `CrySoothingActivity.publishComfortToDP` updates DP250 comfortOpen while
  preserving the existing JSON. `publishTimesToDP` updates startTime/endTime.

Do not confuse Tuya device ID, numeric Monai device ID, account UID and tenant
ID. Bind cloud results to the actual camera before making a command available.
Uploaded/user-selected files can eventually use the verified speaker transport;
this does not require pretending a custom file is a vendor catalog entry.

### Talk transport recovered from native SDK (not yet accepted live)

`QueryAudioInfo` uses command 2 and four zero body bytes.
`ThingCameraSimple::StartAudioTalk` sends command 8 with `{channel, 0}` and
requests an asynchronous reply. `StopAudioTalk` sends command 8 with
`{channel, 1}`. The reply header carries a request ID and separate 16-bit
command and result fields. The bridge uses these fields to verify the known
audio format reply. A live speaker start and stop, the returned format and
request ID used for uplink, and delivery of microphone audio still need
target verification.

Use the existing credential-backed LAN launch with `--once --probe-speaker`
to check speaker start and stop acknowledgments without sending audio samples.
This diagnostic takes a camera session for its short run, so use it at a time
when briefly pausing the PC's live feed is appropriate. It exits after the
stop attempt and reports a missing or rejected reply.

A running bridge with desktop controls also accepts a loopback-only
`POST /speaker-check` with `X-Monai-Control: desktop` and JSON
`{"confirmed":true}`. This sends START and STOP in the current media session,
and reports success only when both replies are acknowledged. It sends no
audio samples. If STOP cannot be confirmed, the bridge ends that media session
and reconnects to clear the uncertain state. Run it during a quiet test window
when a reconnect is acceptable.

`ThingNetProtocolManager::SendAudioData` builds this little-endian header:

|Offset|Value|
|---|---|
|0|magic0x12345678|
|4|request ID from the active speaker request|
|8|codec enum|
|12|sample-rate enum|
|16|sample-bit enum|
|20|channel enum|
|24|low32bits of current millisecond time|
|28|raw audio byte length|
|32|audio data|

The native PCM path uses chunks up to320bytes. Codec0x81 passes PCM directly;
0x85/0x86 use G711 encoding. `thing_p2p_rtc_send_data` is called with channel2
and final argument25. This is a proprietary audio PDU, not ordinary RTP output.
Do not feed an RTSP player microphone bytes and assume the camera will receive it.

### SD recording calendar

The installed camera SDK requests a month with command 3 and little-endian
words `{channel, year, month, 0}`. Its calendar callback reads a day bitmap
from byte offset 12 in the shorter reply or 76 in the extended reply. Day 1
maps to bit 1. The one-shot bridge check uses `--once --probe-recordings YYYY-MM`
with the existing paired LAN credentials. The target uses a 20-byte reply
with the shorter layout. The camera returned three recorded days for
December 2026 without starting playback.
Daily clip queries and recorded-media playback are separate operations.
Calendar requests stop retransmitting after the camera acknowledges transport
delivery. The bridge waits for the matching calendar reply before returning
dates or clip ranges. An acknowledgment alone does not verify the result.
[Tuya Memory Card Recording](https://developer.tuya.com/en/docs/app-development/ipc-key-sample-sd-playback?id=Kdmyzlv497uqo)

## 5. Fleet architecture contract

The common console should depend on camera identity, stream variants, health,
and declared capabilities. Protocol-specific operations stay in adapters:

|Layer|Responsibility|
|---|---|
|Camera registry|Stable ID, display name, vendor/model, network endpoints, credential references|
|Camera adapter|Discovery/auth, source negotiation, PTZ, talk, settings, events, vendor music|
|Media gateway|Named RTSP paths, browser-compatible derivatives, actual codec/dimensions, reconnect|
|Console|Camera selection, preview, common controls, device-specific capability panels|
|Analysis/overlay|Timestamped frame analysis and events independent of camera transport|

Monai's data points and AES/KCP code belong in the Monai adapter. Axis/Wyze
adapters should expose whatever their actual model supports, preferring standard
RTSP/ONVIF when available. Do not apply Monai DP numbers, keys, PT mappings,
cloud IDs or firmware assumptions to other cameras. Those adapters have not
been implemented or verified in this repository yet.

Use per-camera media/HTTP ports or a gateway that routes by stable camera ID.
The current launcher defaults are a single-camera deployment; adding a second
instance requires unique path names, ingest/control ports and credentials.
Capability states should distinguish supported, unavailable, cloud-required,
and unverified. Hide or explain unavailable controls rather than sending guesses.

### Dashboard and home-platform direction

The owner intends to combine cameras with Sprout Track, Baby Buddy, HomeKit,
or a similar platform. These connectors are planned, not implemented. Keep baby
activity records and platform authentication separate from camera credentials.
Expose stable camera IDs, stream variants, capabilities and timestamped events so
each connector can translate the shared contract into its actual supported API.
See [ROADMAP.md](ROADMAP.md) for workstreams and acceptance gates.

### Baby-awake overlay boundary

The requested baby-awake overlay is planned, not implemented. Feed analysis
from a low-resolution derivative; retain source timestamps/camera ID, output
state/confidence and reason, and paint in the console/browser or an optional
separate encoded overlay stream. Preserve the original RTSP feed. Measure
model accuracy and latency separately from transport health. OEM AI settings,
OEM cloud alerts and new local vision inference are distinct capabilities.

## 6. Reproduction and evidence ownership

- Source: `bridge/tuya-ipc-terminal/pkg/{tuya,lanmedia,lanstream}`.
- Independent protocol fixtures and live diagnostics are separate acceptance.
- Build with Go1.23.9; run Go tests/vet, Python tests, isolated MediaMTX smoke,
  live decode and physical control checks after relevant final changes.
- Exact target credentials/recovery are deliberately stored in the private
  `private/camera-credentials.json` at the owner's request. Do not print values.
  `restore_camera_credentials.ps1` restores current-user provisioning.
- Official APK provenance: `com.monaibaby.app`, classes3/6 and
  `libThingCameraSDK.so`, `libThingP2PSDK.so`. Native offsets are build-specific:
  QueryAudioInfo0x1c9ca4, SendAudioData0x1c9980, GetAudioParams0x1655a0,
  StartAudioTalk0x16dfdc, SendAudioTalkData0x16e4b0.
- Temporary diagnostic BlueStacks instance is Pie64_4. Its working root helper
  is `/system/xbin/bstk/su`, not bare `su` or `adb root`. Keep it out of the
  production pipeline and preserve other Android instances.

Official DP reference: [Tuya IPC configuration](https://developer.tuya.com/en/docs/iot-device-dev/ipc_basic_solution_configuration?id=Kayhjmxb2v9li).
Target readback and physical verification take priority over generic defaults.

### Reproduce the APK inspection

`research/inspect_monai_apk.py` accepts an authorized APK path and scoped class/
method or native library/symbol filters. Install `research/requirements.txt` in
an isolated research environment. The tool prints the APK hash with its result.
Current official base: package `com.monaibaby.app`, version1.0.4/code1032,
SHA256 `f6ef9dec82ae811ef9e5ef3a98167627f99b5a4481fa86ba2dc18d4497c977de`.
A scratch APK with the same version strings has a different hash; version text
alone is not sufficient provenance. Recheck recovered mappings against this base.

`private/camera-runtime-recovery.json` preserves the two exact target IPC/config
records from the authorized diagnostic app. It contains plaintext authentication
material by the owner's explicit request. Ephemeral ICE, session and AES values
are historical evidence and must be renegotiated for a new session.
