---
pmm_schema: pmm.task/v1
task_id: monai-web-parity
parent_task_id: monai-rtc-issues-1-7
task_kind: work-item
execution_status: active
verification_status: pending
delivery_status: not-requested
owner: codex-monai-web
branch: codex/mobile-camera-portal
base_sha: ff87ed3945308e6bdafd8b7bb053c4ad2216e199
revision: 2
verification_head: none
verification_source_hash: none
verified_at: none
updated_at: 2026-12-27T06:44:04Z
---

# Work Item

Purpose: Branch-isolated child work item owned by one execution context.
Read when: Starting, executing, verifying, integrating, or recovering this task.
Skip when: The task is unrelated to the current execution context.

## Status

- Title: Monai browser parity
- Runtime Profile: Sprint
- Risk Level: normal
- Loop Budget: 3
- Current Attempt: 1
- Stop Condition: required behavior is verified or a concrete blocker is recorded.

## Task

- Objective: Monai browser parity
- Scope: web, scripts, tests, browser documentation
- Allowed Files or Areas: web, scripts, tests, browser documentation
- Forbidden Actions: unrelated edits, destructive operations, publication, and production writes without explicit authorization.
- Source Artifacts: project instructions, current source, and task request.

## Harness

- Agent Mode: solo
- Owner: codex-monai-web
- Branch: codex/mobile-camera-portal
- Parent Task: monai-rtc-issues-1-7
- Tools: project-local tools and pmm lifecycle helpers.
- Environment Notes: one writer owns this task file and branch.

## Verifier

- Required Checks: Physical phone and desktop playback, real native SEI correlation, conditional controls and stale state checks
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
- Next Concrete Action: Partial. Green SEI matched Android. WebRTC and HTTP video tested locally. Need positive blue class and off test, Access configuration and device feature readbacks.

## Record

- Verification Evidence: pending after checkpoint
- Delivery Status: not-requested
- Delivery Evidence: pending
- Docs Updated: pending
- Remaining Risk: pending verification.
- Memory Promotion Decision: pending
- Last Updated: 2026-12-27T06:26:27Z
