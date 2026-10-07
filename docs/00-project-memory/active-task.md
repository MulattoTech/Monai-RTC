---
pmm_schema: pmm.task/v1
task_id: monai-rtc-issues-1-7
parent_task_id: none
task_kind: primary
execution_status: active
verification_status: pending
delivery_status: not-requested
owner: codex-monai-stream
branch: main
base_sha: b163c66cc4d79c631e04d994f495926ca94e3c92
revision: 25
verification_head: none
verification_source_hash: none
verified_at: none
updated_at: 2026-10-07T21:59:45Z
---

# Active Task

Purpose: Single primary task contract, verifier, retry state, and integration checkpoint.
Read when: Starting, executing, verifying, integrating, or recovering this task.
Skip when: The task is unrelated to the current execution context.

## Status

- Title: Implement and verify the open Monai-RTC GitHub tasks
- Runtime Profile: Sprint
- Risk Level: normal
- Loop Budget: 3
- Current Attempt: 1
- Stop Condition: required behavior is verified or a concrete blocker is recorded.

## Task

- Objective: Implement and verify the open Monai-RTC GitHub tasks
- Scope: bridge/tuya-ipc-terminal; mediamtx.yml; docs/ARCHITECTURE_AND_TASK_SPEC.md; README.md; src/monai_console.py; project task state
- Allowed Files or Areas: bridge/tuya-ipc-terminal; mediamtx.yml; docs/ARCHITECTURE_AND_TASK_SPEC.md; README.md; src/monai_console.py; project task state
- Forbidden Actions: unrelated edits, destructive operations, publication, and production writes without explicit authorization.
- Source Artifacts: project instructions, current source, and task request.

## Harness

- Agent Mode: solo
- Owner: codex-monai-rtc
- Branch: main
- Parent Task: none
- Tools: project-local tools and pmm lifecycle helpers.
- Environment Notes: one writer owns this task file and branch.

## Verifier

- Required Checks: Go unit and vet suite; MediaMTX ingest and RTSP readback; live camera 3/4/5 and command-32, ICE, media and playback checks; Windows service lifecycle checks; verify every open GitHub issue acceptance criterion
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
- Next Concrete Action: Native independent HEVC video proven; publish verified foundation and owner-authorized private recovery now. Assisted read-only browser and media audits; sole writer codex-monai-stream. Then implement H264 browser relay, camera clarity 2/4/8 with measured dimensions, PTZ, full capability-driven Qt6 controls/AI/settings. User explicitly authorizes main push and credential backup.

## Record

- Verification Evidence: pending after checkpoint
- Delivery Status: not-requested
- Delivery Evidence: pending
- Docs Updated: pending
- Remaining Risk: pending verification.
- Memory Promotion Decision: pending
- Last Updated: 2026-10-07T03:41:38Z
