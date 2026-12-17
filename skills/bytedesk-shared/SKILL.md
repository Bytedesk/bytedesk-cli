---
name: bytedesk-shared
description: "Shared rules for the bytedesk CLI (微语): login and identity, multi-organization semantics, the JSON output envelope, the exit-code-10 confirmation gate, and Raw API host restrictions. MUST be read before any bytedesk-<domain> skill. Use whenever a task involves running `bytedesk` commands; not a domain skill itself."
metadata:
  requires:
    bins: ["bytedesk"]
  cliHelp: "bytedesk --help"
---

# bytedesk-shared

**CRITICAL: read this before any other `bytedesk-*` skill.** Every domain skill
assumes the rules below.

## Core concepts

- Binary: `bytedesk`. Domain commands are `bytedesk <domain> <action>`; the
  machine output is JSON on stdout, errors are JSON on stderr.
- A **profile** is one server × one account. The active profile supplies the
  server URL and the access token. Switch with `bytedesk profile use <name>`.
- A **uid** is the platform-wide identifier for every resource (thread,
  message, ticket, ...). Commands take `--uid`, not names.

## Login and identity

- Preferred login is importing an existing access token:
  `bytedesk auth login --server https://host --access-token-stdin < token`.
  Never put a token or password in argv; it lands in shell history.
- Password login (`--username <u> --password-stdin`) only works when the
  server has captcha disabled. If it fails, fall back to token import.
- `bytedesk auth status` is local and offline; `--check` verifies against the
  server. Neither ever prints the token.
- `bytedesk auth logout` revokes server-side **and** clears the keychain; a
  failed revocation is reported as `serverRevoked:false`, never as success.

## Multi-organization semantics

- Switching organization (`bytedesk org switch --org <uid>`) changes the
  **user's** current organization on the server. It does not change the token.
- The result echoes `currentOrganization` as the server reports it. Trust the
  server response, not a local cache, when deciding which organization the next
  command targets.
- Dry-run output for org-changing commands shows the target organization.

## Output envelope (wire contract)

Success on stdout, exit code 0:

```json
{ "ok": true, "data": { "...": "..." }, "meta": { "count": 1 } }
```

Failure on stderr, non-zero exit code:

```json
{ "ok": false, "error": { "type": "authorization", "subtype": "permission_denied", "code": 403, "message": "...", "hint": "...", "param": "uid" } }
```

- **Branch on `ok == true`, never on a `code` field.** The success envelope
  has no `code`; the backend's `code=200` is stripped during translation.
- `error.type` and `error.subtype` are stable. `error.message` is not.
- Exit codes: `2` validation, `3` auth/config, `4` network, `5` internal,
  `6` policy, `1` api, **`10` confirmation gate** (not an error).

## Exit code 10: the confirmation gate

Commands whose spec is `confirmation=user_required` (deletes, closes, org
changes, every non-GET `bytedesk api` call) exit with code 10 and print:

```json
{ "ok": false, "error": { "type": "confirmation", "subtype": "confirmation_required", "risk": "high", "action": "org leave abc123", "message": "...", "hint": "..." } }
```

When you see code 10:

1. Show the user `error.action` and `error.risk`.
2. Get **explicit** consent.
3. Re-run the **same** command with `--yes` appended.

Never add `--yes` on your own, never pre-add it "just in case", and never
retry a non-idempotent command after a failure without the user.

## Raw API host rules

- `bytedesk api <METHOD> <path>` only accepts a **relative** path; it is always
  sent to the active profile's server. Absolute and `//host` URLs are rejected.
- Server URLs must be `https://`. `http://` is allowed only for loopback with
  `--allow-insecure-loopback`. Redirects to another host are blocked so the
  Bearer token never leaves the configured server.
- `--dry-run` prints server, masked token, method, path, params and body and
  sends nothing.

## Paging

Requests use `pageNumber` (0-based) and `pageSize`. Page responses follow the
server's stable page shape: `content`, `number`, `size`, `totalElements`,
`totalPages`. Use `--page-all` to collect every page; `meta.truncated` is set
when `--page-limit` stopped early.

## Updates read-merge-write

For kbase / faq / robot, `update --uid X --set key=value` is **not** a PATCH.
The backend replaces the whole entity from the request, so the CLI first GETs
the current object, overlays your `--set` pairs, and POSTs the full result.
That is why update needs one read even in dry-run. Only top-level keys can be
set; for nested structures use `bytedesk api` with a full body. Values are
JSON-typed: `--set published=false` sends `false`, `--set name=Foo` sends a
string.

## Rules summary

- Never print, log or echo a token. Use `auth status` to check login.
- Never pass secrets in argv.
- Never bypass the code-10 gate without the user's explicit consent. Show
  `error.action` verbatim — for `ticket close` it names the exact server
  action and its label.
- Prefer a typed command over `bytedesk api`.
- Unknown exit code or error shape → stop and report, do not guess.
- Do not invent workflow action keys; they come from `ticket actions`.
