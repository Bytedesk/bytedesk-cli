---
name: bytedesk-kbase
description: "Read Bytedesk knowledge bases and FAQ entries: list knowledge bases, get one, list FAQs (optionally scoped to a knowledge base) and get one FAQ. Use for questions about knowledge bases, FAQs or help-centre content. Writes listed below are available where stated."
metadata:
  requires:
    bins: ["bytedesk"]
  cliHelp: "bytedesk kbase --help"
---

# bytedesk-kbase

**CRITICAL: read [bytedesk-shared](../bytedesk-shared/SKILL.md) first.** Output envelope, exit codes and the `--yes` gate are defined there and are not repeated here.

## Core concepts

- A **knowledge base** (`kbase`) holds **FAQ entries** (`faq`). Both are organization-scoped: list endpoints are `/query/org`.
- `faq list --kb <kbase-uid>` restricts FAQs to one knowledge base.
- The semantic search endpoint (`/ai/kbase/testSearch`) is an admin debug tool with an unverified contract; it is intentionally not a command here.

## Writes

- `kbase create --data @kb.json` — the full object, verbatim (the server
  validates required fields).
- `kbase update --uid X --set name=New --set published=false` — reads,
  merges, writes the whole object (see shared skill "Updates read-merge-write").
- `kbase delete --uid X` — `destructive / high / user_required` → exit 10
  without `--yes`.

| The user says | Run |
| --- | --- |
| 新建一个知识库 | `bytedesk kbase create --data @kb.json` |
| 改名字 / 取消发布 | `bytedesk kbase update --uid X --set name=New` |
| 删除这个知识库 | `bytedesk kbase delete --uid X` (exit 10 → confirm → `--yes`) |

## Intent table

| The user says | Run |
| --- | --- |
| 有哪些知识库 | `bytedesk kbase list` |
| 看这个知识库的详情 | `bytedesk kbase get --uid X` |
| 知识库 X 里有哪些 FAQ | `bytedesk faq list --kb X` |
| 看这条 FAQ | `bytedesk faq get --uid Y` |

## Standard operating procedure

`kbase list` → take the `uid` → `faq list --kb <uid>` → `faq get` for the entry.

## Rules

- Read commands and reversible settings never require `--yes`. Destructive and high-risk writes exit 10: show `error.action` to the user, get consent, re-run with `--yes`. Do not improvise other writes with `bytedesk api`.
- Branch on `ok == true`. Exit 3 → run `auth status`; exit 6 → the server/target was refused by policy.
- Use `--format table` for humans, default JSON for yourself. `--page-all` only when the whole list is needed.
