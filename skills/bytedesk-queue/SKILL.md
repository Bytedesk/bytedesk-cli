---
name: bytedesk-queue
description: "Read Bytedesk queues: list queues, get one, queue statistics for the current agent, and who is currently waiting. Use for questions about waiting visitors and queue load. Writes listed below are available where stated."
metadata:
  requires:
    bins: ["bytedesk"]
  cliHelp: "bytedesk queue --help"
---

# bytedesk-queue

**CRITICAL: read [bytedesk-shared](../bytedesk-shared/SKILL.md) first.** Output envelope, exit codes and the `--yes` gate are defined there and are not repeated here.

## Core concepts

- **Queues** route waiting visitors to agents. `queue queuing` lists who is waiting right now; `queue stats` is the current agent's queue statistics.
- `queue unreplied --replied-all` (mark all as replied) is a write with broad effect and is not available.

## Writes

`queue unreplied --replied-all` marks **every** unreplied thread as replied
for the agent — broad and not idempotent, so it is `high / user_required` and
requires the flag explicitly. Expect exit 10; confirm, then `--yes`.

| The user says | Run |
| --- | --- |
| 把未回复的全部标记已回复 | `bytedesk queue unreplied --replied-all` (exit 10 → confirm → `--yes`) |

## Intent table

| The user says | Run |
| --- | --- |
| 有哪些排队 | `bytedesk queue list` |
| 现在谁在排队 | `bytedesk queue queuing` |
| 我的排队统计 | `bytedesk queue stats` |
| 看这个排队 | `bytedesk queue get --uid X` |

## Standard operating procedure

`queue queuing` for live waiting; `queue stats` for the agent's numbers.

## Rules

- Read commands and reversible settings never require `--yes`. Destructive and high-risk writes exit 10: show `error.action` to the user, get consent, re-run with `--yes`. Do not improvise other writes with `bytedesk api`.
- Branch on `ok == true`. Exit 3 → run `auth status`; exit 6 → the server/target was refused by policy.
- Use `--format table` for humans, default JSON for yourself. `--page-all` only when the whole list is needed.
