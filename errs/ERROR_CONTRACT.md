# Error Contract

`errs/` defines the typed error taxonomy for bytedesk-cli. Three audiences
depend on it: **agents and shell scripts** parsing the JSON envelope on
stderr; **the Agent Skills** that must react to specific exit codes; and
**command code** producing errors. This file is the single source of truth.

## Invariants

1. Every error belongs to exactly one **Category**. The set is closed
   (`errs/category.go`).
2. Every typed error has a **Subtype** declared in `errs/subtypes.go`.
   `errs.New` panics on an undeclared subtype so a typo fails at construction,
   never on the wire.
3. **`Category` + `Subtype`** are wire-stable. Renaming either is a breaking
   change.
4. `Code` is the upstream numeric code when known. It never carries
   CLI-internal meaning.
5. Every failure — including untyped `error` values from third-party code —
   is rendered as a typed envelope. A bare string never reaches stderr.
6. Exit codes derive from Category only.

## Exit codes

| Category | Exit | Trigger |
| --- | --- | --- |
| `api` | 1 | backend business error, non-2xx HTTP, unknown code |
| `validation` | 2 | missing/invalid flag or argument |
| `authentication` | 3 | no token, HTTP 401 |
| `authorization` | 3 | HTTP 403 |
| `config` | 3 | no server/profile configured |
| `network` | 4 | DNS, refused, timeout, TLS |
| `internal` | 5 | decode failure, untyped error |
| `policy` | 6 | insecure transport, host not allowed, redirect blocked |
| `confirmation` | **10** | user_required command run without `--yes` |

## Wire format

Typed errors render to **stderr** as one JSON object:

```json
{
  "ok": false,
  "error": {
    "type": "authorization",
    "subtype": "permission_denied",
    "code": 403,
    "message": "...",
    "hint": "run `bytedesk auth status` to check login",
    "param": "uid"
  }
}
```

| Field | Stability | Notes |
| --- | --- | --- |
| `ok` | stable | always `false` for errors |
| `error.type` | **stable** | one Category |
| `error.subtype` | **stable** | declared Subtype |
| `error.code` | stable | upstream code; omitted when 0 |
| `error.message` | informational | never branch on it |
| `error.hint` | informational | recovery guidance |
| `error.param` | per-Subtype | offending parameter |

### Confirmation gate

A `confirmation` error additionally carries `risk` and `action`:

```json
{ "ok": false, "error": { "type": "confirmation", "subtype": "confirmation_required",
  "risk": "high", "action": "org leave abc123", "message": "...", "hint": "..." } }
```

Exit code 10 is **not a failure**. The caller must show `action` and `risk` to
the user, obtain explicit consent, and re-run the identical command with
`--yes`. Never add `--yes` silently.

## Backend mapping

bytedesk wraps responses in `JsonResult{message, code, data}`. Translation
rules (`internal/errclass`):

1. **HTTP status is checked first.** 401 → `authentication/token_rejected`,
   403 → `authorization/permission_denied`, 429 → `api/rate_limited`,
   other non-2xx → `api/http_error` (5xx) or `api/business_error` (4xx with a
   backend code).
2. **A 2xx response whose `code` is not 200 is an error** and maps to
   `api/unknown_code`. The message text is never inspected to guess an auth
   or authorization category; only a verified mapping may do that.
3. Transport errors → `network/*`.

## Adding an error

1. Declare the Subtype in `errs/subtypes.go` (and in `declared`).
2. Construct it with `errs.New(cat, sub, msg)` or a `New<Category>` helper.
3. Attach `WithCode`, `WithHint`, `WithParam` as appropriate.
4. Do not wrap typed errors with `fmt.Errorf("%w")` in a way that hides them;
   `errs.As` walks the chain, but keep the typed error at the top level.
