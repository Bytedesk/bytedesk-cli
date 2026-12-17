---
name: bytedesk-org
description: "Bytedesk organizations: list the organizations available to the current user, switch the active organization, or leave one. Use whenever the user mentions organizations/teams/tenants or needs commands to run against a different organization."
metadata:
  requires:
    bins: ["bytedesk"]
  cliHelp: "bytedesk org --help"
---

# bytedesk-org

**CRITICAL: read [bytedesk-shared](../bytedesk-shared/SKILL.md) first.** Output envelope, exit codes and the `--yes` gate are defined there and are not repeated here.

## Core concepts

- Switching organization changes the **user's** current organization on the server; it does not change the token. The output echoes `currentOrganization` as the server reports it.
- `org switch` is `write / medium / user_required`; `org leave` is `destructive / high / user_required`. Both exit 10 without `--yes`.
- Dry-run never resolves the organization (it would be a network call); it reports `organizationVerified:false`.

## Intent table

| The user says | Run |
| --- | --- |
| 我有哪些组织 | `bytedesk org list` |
| 切到组织 X | `bytedesk org switch --org X  (exit 10 → confirm → --yes)` |
| 退出组织 X | `bytedesk org leave --org X  (exit 10 → confirm → --yes)` |

## Standard operating procedure

`org list` → present the options → on explicit consent, re-run with `--yes`. After switching, trust the echoed `currentOrganization`.

## Rules

- Read commands never require `--yes`. Writes in this domain are not available in this release; do not improvise them with `bytedesk api`.
- Branch on `ok == true`. Exit 3 → run `auth status`; exit 6 → the server/target was refused by policy.
- Use `--format table` for humans, default JSON for yourself. `--page-all` only when the whole list is needed.
