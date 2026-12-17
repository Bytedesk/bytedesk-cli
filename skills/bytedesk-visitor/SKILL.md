---
name: bytedesk-visitor
description: "Read Bytedesk visitors: list visitors of the organization and get one by internal uid or by organization+visitor uid. Use for questions about visitors/customers. Writes listed below are available where stated."
metadata:
  requires:
    bins: ["bytedesk"]
  cliHelp: "bytedesk visitor --help"
---

# bytedesk-visitor

**CRITICAL: read [bytedesk-shared](../bytedesk-shared/SKILL.md) first.** Output envelope, exit codes and the `--yes` gate are defined there and are not repeated here.

## Core concepts

- A **visitor** has an internal `uid` and a per-organization `visitorUid`. `visitor get` accepts `--uid` or the pair `--org <orgUid> --visitor <visitorUid>`.
- The server's `/visitor/query/uid` has no active authority check; the CLI gate is the only confirmation layer there.

## Writes

`visitor update --uid X --note "…"` and `visitor tags --uid X --tags a,b,c`
are separate commands because the server has separate endpoints; `tags`
**replaces the whole list** (read the visitor first if you only mean to add
one). Both are `medium / not_required`.

| The user says | Run |
| --- | --- |
| 给这个访客加备注 | `bytedesk visitor update --uid X --note "VIP"` |
| 把标签改成 vip,eu | `bytedesk visitor tags --uid X --tags vip,eu` |

## Intent table

| The user says | Run |
| --- | --- |
| 有哪些访客 | `bytedesk visitor list` |
| 看这个访客 | `bytedesk visitor get --uid X` |
| 找组织 O 里的访客 V | `bytedesk visitor get --org O --visitor V` |

## Standard operating procedure

`visitor list` (filter by `--nickname`) → `visitor get`.

## Rules

- Read commands and reversible settings never require `--yes`. Destructive and high-risk writes exit 10: show `error.action` to the user, get consent, re-run with `--yes`. Do not improvise other writes with `bytedesk api`.
- Branch on `ok == true`. Exit 3 → run `auth status`; exit 6 → the server/target was refused by policy.
- Use `--format table` for humans, default JSON for yourself. `--page-all` only when the whole list is needed.
