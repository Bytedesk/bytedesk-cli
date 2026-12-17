---
name: bytedesk-ticket
description: "Read Bytedesk tickets: list (user / organization / workbench views), filter by status, priority, assignee, reporter or workgroup, get by uid or by its thread, status counts, available workflow actions, activity history and comments. Use for anything about tickets/work orders. Writes listed below are available where stated."
metadata:
  requires:
    bins: ["bytedesk"]
  cliHelp: "bytedesk ticket --help"
---

# bytedesk-ticket

**CRITICAL: read [bytedesk-shared](../bytedesk-shared/SKILL.md) first.** Output envelope, exit codes and the `--yes` gate are defined there and are not repeated here.

## Core concepts

- A **ticket** has a `uid` and may be linked to a **thread**; `ticket get` accepts either `--uid` or `--thread`.
- `ticket list` has three views: current user (default), `--org` (whole organization), `--workbench` (the agent workbench view). They hit different endpoints and can return different sets.
- Filters map to server fields: `--assignee`→assigneeUid, `--reporter`→reporterUid, `--workgroup`→workgroupUid.
- `ticket actions --uid` returns the **server-computed** valid action keys for the ticket's current workflow state. Never hard-code or guess action keys.
- All ticket read endpoints require the `TICKET_READ` authority server-side; a 403 means the user lacks it.

## Writes (user_required → exit 10 without `--yes`)

- `ticket action --uid X --action <key> [--to <uid>] [--reason r]` executes one
  server-discovered workflow action. **Never invent a key**: run
  `ticket actions --uid X` first and use a `key` from its `actions[]`.
  `--to` is the target uid for assign/transfer.
- `ticket close --uid X [--reason r]` discovers the applicable `close` /
  `forceClose` action itself; the gate message quotes the key and label the
  server returned. If no close action exists it refuses (exit 2).

Both are `idempotency: safe` — the server returns the current ticket for
terminal tickets and duplicate submissions — but confirmation is still
required because the effect is real.

| The user says | Run |
| --- | --- |
| 把工单分配给张三 | `bytedesk ticket actions --uid X` → `bytedesk ticket action --uid X --action assign --to <张三 uid>` (exit 10 → confirm → `--yes`) |
| 关掉这张工单 | `bytedesk ticket close --uid X` (exit 10 → show action → `--yes`) |
| 改工单标题 | —not available; `ticket update` is a full-object replace, deliberately not exposed |

## Intent table

| The user says | Run |
| --- | --- |
| 有哪些工单 | `bytedesk --format table ticket list` |
| 看组织的工单 | `bytedesk ticket list --org` |
| 看我的工作台 | `bytedesk ticket list --workbench` |
| 高优先级未处理工单 | `bytedesk ticket list --status OPEN --priority HIGH` |
| 某某的工单 | `bytedesk ticket list --assignee <uid>` |
| 这张工单现在能做什么操作 | `bytedesk ticket actions --uid X` |
| 工单状态统计 | `bytedesk ticket stats` |
| 工单的处理历史 | `bytedesk ticket history --uid X` |
| 工单的评论 | `bytedesk ticket comment list --uid X` |

## Standard operating procedure

Overview first: `ticket list` (or `--org`/`--workbench`) → `ticket get --uid` for detail → `ticket actions --uid` to see what could be done → tell the user the available actions; executing them is not available in this release.

## Rules

- Read commands and reversible settings never require `--yes`. Destructive and high-risk writes exit 10: show `error.action` to the user, get consent, re-run with `--yes`. Do not improvise other writes with `bytedesk api`.
- Branch on `ok == true`. Exit 3 → run `auth status`; exit 6 → the server/target was refused by policy.
- Use `--format table` for humans, default JSON for yourself. `--page-all` only when the whole list is needed.
