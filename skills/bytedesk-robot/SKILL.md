---
name: bytedesk-robot
description: "Read Bytedesk AI robots: list robots and get one by uid. Use for questions about AI bots/agents configured in the organization. Writes listed below are available where stated."
metadata:
  requires:
    bins: ["bytedesk"]
  cliHelp: "bytedesk robot --help"
---

# bytedesk-robot

**CRITICAL: read [bytedesk-shared](../bytedesk-shared/SKILL.md) first.** Output envelope, exit codes and the `--yes` gate are defined there and are not repeated here.

## Core concepts

- A **robot** is an AI agent configuration (model, prompt, knowledge bases). Robots are organization-scoped.
- Robot **testing** is not available: creating an LLM thread is not a conversation test, and the SSE endpoint is the agent console's stream, not a chat API.

## Writes

- `robot create --data @robot.json`; `robot update --uid X --set k=v` (merge
  semantics, see shared skill); `robot delete --uid X` (destructive → exit 10).
- Single-field setters, no `--yes` needed: `robot prompt --uid X --text "…"`
  (use `@file` for long prompts), `robot model --uid X --model <id>`,
  `robot kb --uid X --kb <kbase-uid>`.

| The user says | Run |
| --- | --- |
| 改机器人提示词 | `bytedesk robot prompt --uid X --text @prompt.txt` |
| 换模型 | `bytedesk robot model --uid X --model gpt-4o` |
| 挂上知识库 | `bytedesk robot kb --uid X --kb <uid>` |
| 删除机器人 | `bytedesk robot delete --uid X` (exit 10 → `--yes`) |

## Intent table

| The user says | Run |
| --- | --- |
| 有哪些机器人 | `bytedesk robot list` |
| 看这个机器人的配置 | `bytedesk robot get --uid X` |
| 跟机器人聊两句试试 | `—not available in this release` |

## Standard operating procedure

`robot list` → `robot get --uid` for the configuration.

## Rules

- Read commands and reversible settings never require `--yes`. Destructive and high-risk writes exit 10: show `error.action` to the user, get consent, re-run with `--yes`. Do not improvise other writes with `bytedesk api`.
- Branch on `ok == true`. Exit 3 → run `auth status`; exit 6 → the server/target was refused by policy.
- Use `--format table` for humans, default JSON for yourself. `--page-all` only when the whole list is needed.
