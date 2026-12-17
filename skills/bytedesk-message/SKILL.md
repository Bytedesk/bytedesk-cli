---
name: bytedesk-message
description: "Read Bytedesk messages: list a thread's or topic's messages, get one by uid, and the unread count. Use when the user wants the content of a conversation or how many unread messages there are. Does NOT send messages — sending is deliberately unavailable in this release."
metadata:
  requires:
    bins: ["bytedesk"]
  cliHelp: "bytedesk message --help"
---

# bytedesk-message

**CRITICAL: read [bytedesk-shared](../bytedesk-shared/SKILL.md) first.** Output envelope, exit codes and the `--yes` gate are defined there and are not repeated here.

## Core concepts

- Messages belong to a **thread** (`--thread <uid>`) or a **topic** (`--topic <uid>`); `message list` requires exactly one of them.
- `message unread` returns the total unread count for the current user.
- `message send` **does not exist**. The only backend send endpoint is an internal passthrough; never improvise one with `bytedesk api`.
- Marking messages/threads as read is served by endpoints that return 410 Gone (moved to enterprise); do not try.

## Intent table

| The user says | Run |
| --- | --- |
| 看这个会话里聊了什么 | `bytedesk message list --thread <uid>` |
| 看专题会话的消息 | `bytedesk message list --topic <uid> --page-all` |
| 看 uid 为 X 的消息 | `bytedesk message get --uid X` |
| 我有多少未读 | `bytedesk message unread` |
| 帮我把这条消息发出去 | `—not available; explain that sending is not supported in this release` |

## Standard operating procedure

Get the thread uid first (bytedesk-thread), then `message list --thread <uid>`. Use `--page-all` only for long histories; the newest page is usually page 0.

## Rules

- Read commands never require `--yes`. Writes in this domain are not available in this release; do not improvise them with `bytedesk api`.
- Branch on `ok == true`. Exit 3 → run `auth status`; exit 6 → the server/target was refused by policy.
- Use `--format table` for humans, default JSON for yourself. `--page-all` only when the whole list is needed.
