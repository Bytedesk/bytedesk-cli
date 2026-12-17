# org

## org list

**WHEN**: you need an organization uid before an org-scoped command.
**AVOID**: as a substitute for `auth status --check` when you only need the
current organization — the profile response already carries it.

```bash
bytedesk org list
bytedesk --format table org list
```

## org switch --org <uid>

**WHEN**: the next commands must run against a different organization.
**AVOID**: when unsure which uid — run `org list` first. Never switch as a
"just in case"; it changes the user's server-side current organization for
every other client too.

`user_required` (medium risk). Without `--yes` exits 10. With `--yes`, the
output echoes `currentOrganization` **as the server reports it** — trust that
field, not a local cache.

```bash
bytedesk --dry-run --yes org switch --org org-42   # preview, no request
bytedesk org switch --org org-42                   # exit 10
bytedesk --yes org switch --org org-42             # executes
```

## org leave --org <uid>

**WHEN**: the user explicitly wants to leave an organization.
**AVOID**: as a way to "switch away" — use `org switch`.

`destructive`, `high` risk, `user_required`. Removes membership.

```bash
bytedesk org leave --org org-42                   # exit 10
bytedesk --yes org leave --org org-42             # executes
```
