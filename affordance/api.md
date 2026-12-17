# api

## api <METHOD> <path> [--params JSON] [--data JSON|@file]

**WHEN**: no typed command exists yet for the endpoint you need.
**AVOID**: when a typed command exists — it has a verified contract and a
reviewed SafetySpec.

- `path` is **relative** and always sent to the active profile's server.
  Absolute and `//host` URLs are rejected (exit 6).
- GET/HEAD/OPTIONS are read-only. POST/PUT/PATCH/DELETE are unknown high-risk
  writes: exit 10 until `--yes`.
- `--data @file.json` reads a file **relative to cwd**; absolute and `..`
  paths are rejected. `--data -` reads the body from stdin.

```bash
bytedesk api GET /api/v1/thread/query --params '{"pageNumber":0,"pageSize":10}'
bytedesk api GET /api/v1/user/profile --jq '.currentOrganization'
bytedesk api POST /api/v1/ticket/create --data @ticket.json --yes
cat body.json | bytedesk api POST /api/v1/x --data - --yes
bytedesk --dry-run api POST /api/v1/x --data '{"a":1}' --yes   # preview only
```
