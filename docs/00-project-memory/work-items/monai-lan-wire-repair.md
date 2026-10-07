---
pmm_schema: pmm.task/v1
task_id: monai-lan-wire-repair
parent_task_id: monai-rtc-issues-1-7
task_kind: work-item
execution_status: active
verification_status: pending
delivery_status: not-requested
owner: codex-monai-wire
branch: codex/lan-wire-repair
base_sha: 02c41cce7dbebd4f0ac5c98a90c8936b9b48ac6c
revision: 4
verification_head: none
verification_source_hash: none
verified_at: none
updated_at: 2026-10-07T20:29:10Z
---

# Work Item

Purpose: Branch-isolated child work item owned by one execution context.
Read when: Starting, executing, verifying, integrating, or recovering this task.
Skip when: The task is unrelated to the current execution context.

## Status

- Title: Correct LAN signaling wire format
- Runtime Profile: Sprint
- Risk Level: normal
- Loop Budget: 3
- Current Attempt: 1
- Stop Condition: required behavior is verified or a concrete blocker is recorded.

## Task

- Objective: Correct LAN signaling wire format
- Scope: bridge/tuya-ipc-terminal/pkg/tuya; bridge/tuya-ipc-terminal/pkg/lanmedia; bridge/tuya-ipc-terminal/pkg/lanstream; bridge/tuya-ipc-terminal/cmd/rtsp; source docs
- Allowed Files or Areas: bridge/tuya-ipc-terminal/pkg/tuya; bridge/tuya-ipc-terminal/pkg/lanmedia; bridge/tuya-ipc-terminal/pkg/lanstream; bridge/tuya-ipc-terminal/cmd/rtsp; source docs
- Forbidden Actions: unrelated edits, destructive operations, publication, and production writes without explicit authorization.
- Source Artifacts: project instructions, current source, and task request.

## Harness

- Agent Mode: assisted
- Owner: codex-monai-wire
- Branch: codex/lan-wire-repair
- Parent Task: monai-rtc-issues-1-7
- Tools: project-local tools and pmm lifecycle helpers.
- Environment Notes: one writer owns this task file and branch.

## Verifier

- Required Checks: Go wire-format regression tests; Go package suite and vet; coordinated live command32 answer and media checks
- Manual Acceptance: task-specific acceptance remains explicit.
- Evidence Needed: fresh command output bound to the current HEAD and source hash.

## Critic

- Pass/Fail: pending
- Missing Evidence: required checks have not completed.
- False-Pass Risk: stale or unrelated evidence must not count.
- Next Action: execute the first unverified acceptance step.

## Repair

- Last Failure: none
- Failure Class: none
- Attempted Fix: none
- Next Concrete Action: Local implementation reviewed; full Go suite, vet, Windows build, CLI help and diff checks pass. Live target Type32 answer and controlled ICE verified. Conversation-0 startup and teardown covered locally, not yet exercised with target auth. Await unlocked Monai live view or exact target rtc.config.password local record from Antigravity. Coordinate next camera probe, validate authenticated H264 and RTSP, then integrate while preserving primary dirty files. No live-stream PASS and no publication.

## Record

- Verification Evidence: pending after checkpoint
- Delivery Status: not-requested
- Delivery Evidence: pending
- Docs Updated: pending
- Remaining Risk: pending verification.
- Memory Promotion Decision: pending
- Last Updated: 2026-10-07T19:43:03Z
