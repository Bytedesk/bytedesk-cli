---
name: bytedesk-agent
description: "Read Bytedesk agent status: list the current status of every agent in the organization. Use for "who is online / busy / away". Changing an agent's status and accepting/force-logging-out are writes and are not available yet."
metadata:
  requires:
    bins: ["bytedesk"]
  cliHelp: "bytedesk agent --help"
---

# bytedesk-agent

**CRITICAL: read [bytedesk-shared](../bytedesk-shared/SKILL.md) first.** Output envelope, exit codes and the `--yes` gate are defined there and are not repeated here.

## Core concepts

- **Agent status** is organization-scoped and read via `agent status list`. Status values are server enums; do not invent them.
- There is no sign-in/sign-out endpoint in this release; do not fake it with accept or force-logout.

## Intent table

| The user says | Run |
| --- | --- |
| 现在谁在线 | `bytedesk agent status list` |
| 把我的状态改成小休 | `—not available in this release` |

## Standard operating procedure

`agent status list` and summarise by status.

## Rules

- Read commands never require `--yes`. Writes in this domain are not available in this release; do not improvise them with `bytedesk api`.
- Branch on `ok == true`. Exit 3 → run `auth status`; exit 6 → the server/target was refused by policy.
- Use `--format table` for humans, default JSON for yourself. `--page-all` only when the whole list is needed.
