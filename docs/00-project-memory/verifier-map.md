# Verifier Map

Purpose: Project-specific map from task types to required checks and evidence.
Read when: Defining or reviewing the verifier for an active task.
Skip when: The active task already has a complete verifier.

## Default Checks

- Code: Run `go test ./... -count=1`, `go vet ./...`, `gofmt -l` on touched Go files, and `git diff --check`.
- Frontend: Open MonaiConsole with the live RTSP stream and verify controls remain responsive.
- Backend/API: Test Tuya 3.5 session negotiation, direct command 32 ACK/answer, ICE connectivity, media packet authentication, and MediaMTX RTSP readback against the physical camera.
- Docs/skills: Check command examples against the CLI and avoid storing credentials in new project memory.
- Recovery: Cancel the active context and confirm sockets, publishers, and service children stop; simulate network loss and restoration.
- Release: Confirm all GitHub issue acceptance criteria with current-head evidence; do not treat synthetic traffic as live acceptance.
- Security/high risk: Keep the local key out of argv/logs and avoid changing credentials or account state.

## Required Evidence

- Command output summary: Record exact checks and separate local, live-camera, and service evidence.
- Manual inspection: Verify MediaMTX path readiness and camera playback/control behavior.
- Screenshot or artifact: Keep screenshots or captures only when they contain no credentials or private camera data.
- Remaining risk: Explicitly record any protocol assumptions not verified against Monai hardware.

## False-Pass Guards

- Do not report skipped checks as passed.
- Do not delete or weaken failing checks without recording why.
- Do not treat mocks as real integration evidence.
- Do not mark high-risk tasks done without confirmation and rollback notes.
