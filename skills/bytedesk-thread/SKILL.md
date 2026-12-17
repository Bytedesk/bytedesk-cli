---
name: bytedesk-thread
description: "Read Bytedesk conversations (threads): list the current user's or the whole organization's threads, filter by status/owner, get one by uid, and list topic threads. Use when the user asks about conversations, sessions, or a customer's thread history; not for messages inside a thread (bytedesk-message) and not for closing/updating a thread (write, not available yet)."
metadata:
  requires:
    bins: ["bytedesk"]
  cliHelp: "bytedesk thread --help"
---

# bytedesk-thread

**CRITICAL: read [bytedesk-shared](../bytedesk-shared/SKILL.md) first.** Output envelope, exit codes and the `--yes` gate are defined there and are not repeated here.

## Core concepts

- A **thread** is one conversation between a visitor and an agent/robot/workgroup. Every thread has a `uid`.
- `thread list` returns the **current user's** threads (`/thread/query`). Add `--org` for the organization-wide view (`/thread/query/org`).
- Topic threads (group / multi-party) are listed by `thread topics`; `thread topic` lists only the ones the current agent owns.
- Status values are server enums (e.g. `STARTED`, `CLOSED`); pass them through, do not invent them.

## Writes

`thread star|mute|top|hide --uid X --value true|false|1|0` are reversible
settings (`write / low / not_required / safe`): no `--yes` needed, the server
sets the value (it does not toggle). `star` takes `1|0`.

| The user says | Run |
| --- | --- |
| 把这个会话置顶 | `bytedesk thread top --uid X --value true` |
| 取消静音 | `bytedesk thread mute --uid X --value false` |
| 关闭这个会话 | —not available in this release (closing is a workflow action) |

## Intent table

| The user says | Run |
| --- | --- |
| 列出我今天的会话 | `bytedesk --format table thread list` |
| 看整个组织的会话 | `bytedesk thread list --org --page-all` |
| 找状态是 STARTED 的会话 | `bytedesk thread list --status STARTED` |
| 看某个坐席负责的会话 | `bytedesk thread list --owner-uid <agent-uid>` |
| 看 uid 为 X 的会话详情 | `bytedesk thread get --uid X` |
| 有哪些群组/专题会话 | `bytedesk thread topics` |

## Standard operating procedure

To answer "what happened with customer X": `thread list --status STARTED` (or `--org`) → take the `uid` → `thread get --uid` → then switch to **bytedesk-message** to read the messages.

## Rules

- Read commands and reversible settings never require `--yes`. Destructive and high-risk writes exit 10: show `error.action` to the user, get consent, re-run with `--yes`. Do not improvise other writes with `bytedesk api`.
- Branch on `ok == true`. Exit 3 → run `auth status`; exit 6 → the server/target was refused by policy.
- Use `--format table` for humans, default JSON for yourself. `--page-all` only when the whole list is needed.
