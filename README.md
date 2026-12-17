# bytedesk-cli

Command line interface for the [bytedesk](https://github.com/Bytedesk/bytedesk)
customer service platform — designed first for **AI agents**, second for humans.

- Single static binary (Go + Cobra), no runtime dependencies
- JSON in, JSON out: `{ok, data, meta}` on stdout, typed errors on stderr
- Every command declares a **SafetySpec**; high-risk operations exit `10`
  until you confirm with `--yes`
- Secrets never touch argv or disk: OS keychain, or explicit stdin/env
- `bytedesk schema` introspects every command without a network call
- Embedded **Agent Skills** installable with one command

[简体中文](./README.zh.md)

## Install

### From source

```bash
git clone https://github.com/Bytedesk/bytedesk-cli
cd bytedesk-cli
make build            # -> ./bytedesk
sudo mv bytedesk /usr/local/bin/
```

### Install script (release builds)

```bash
curl -fsSL https://raw.githubusercontent.com/Bytedesk/bytedesk-cli/main/scripts/install.sh | sh
```

Pre-built binaries for Linux / macOS / Windows (amd64, arm64) are produced by
GoReleaser for each tagged release.

## Quick start

```bash
# 1. Log in by importing an access token (copy it from a browser session).
#    The token is read from stdin and stored in the OS keychain.
echo "$TOKEN" | bytedesk auth login --server https://your-bytedesk.example --access-token-stdin

# 2. Check status (offline by default; --check verifies against the server).
bytedesk auth status --check

# 3. List and switch organizations.
bytedesk org list
bytedesk org switch --org <uid> --yes      # user_required → exits 10 without --yes

# 4. Call any REST endpoint directly.
bytedesk api GET /api/v1/thread/query --params '{"pageNumber":0,"pageSize":10}'

# 5. Install the Agent Skills for your agent.
bytedesk skill install --agent claude
```

Password login (`--username <u> --password-stdin`) exists but only works when
the server has captcha disabled. Token import is the reliable path.

## Output contract

**Success** (stdout, exit 0):

```json
{ "ok": true, "data": { "uid": "..." }, "meta": { "count": 1 } }
```

**Failure** (stderr, non-zero):

```json
{ "ok": false, "error": { "type": "authorization", "subtype": "permission_denied", "code": 403, "message": "...", "hint": "run `bytedesk auth status` to check login", "param": "uid" } }
```

Branch on `ok == true`. The success envelope deliberately has **no `code`**
field, so a consumer can never mistake a backend `code:200` for an error.
`error.type` and `error.subtype` are stable; `error.message` is not.

### Exit codes

| Code | Meaning |
| --- | --- |
| 0 | success |
| 1 | backend / API error |
| 2 | invalid argument |
| 3 | not logged in, forbidden, or not configured |
| 4 | network |
| 5 | internal |
| 6 | security policy (insecure URL, off-server target, blocked redirect) |
| **10** | **confirmation required** — not an error; see below |

### The confirmation gate

Commands that delete, close, change organization, or call a non-GET endpoint
through `bytedesk api` are `user_required`. Without `--yes` they exit `10`:

```json
{ "ok": false, "error": { "type": "confirmation", "subtype": "confirmation_required", "risk": "high", "action": "org leave abc123", "message": "...", "hint": "..." } }
```

Agents: show `action` and `risk` to the user, get explicit consent, then re-run
the **same** command with `--yes`. Never add `--yes` on your own.

See [errs/ERROR_CONTRACT.md](./errs/ERROR_CONTRACT.md) for the full taxonomy.

## Commands

| Command | What |
| --- | --- |
| `auth login` | Import a token or log in with a password (stdin only) |
| `auth status [--check]` | Local login state; `--check` verifies server-side |
| `auth logout` | Revoke server-side, then clear the keychain |
| `profile add/use/list/remove` | Server × account profiles (non-sensitive) |
| `config init/set/get/list` | Local settings; secrets are never stored here |
| `org list` / `org switch` / `org leave` | Organizations |
| `api <METHOD> <path>` | Raw REST call, pinned to the profile server |
| `schema [command]` | Introspect declared commands, flags and safety |
| `skill install/list` | Install the embedded Agent Skills |
| `completion bash\|zsh\|fish\|powershell` | Shell completion |

### Global flags

`--format json|pretty|table|ndjson|csv` · `--jq <expr>` · `--profile <name>` ·
`--dry-run` · `--page-all` · `--page-limit N` · `--page-delay ms` ·
`--allow-insecure-loopback` · `--yes`

Global flags go **before** the domain command: `bytedesk --format table schema`.

## Security model

- **Secrets**: `--access-token-stdin` / `--password-stdin` read from stdin
  (echo disabled on a TTY) or `$BYTEDESK_ACCESS_TOKEN`. Stored in the OS
  keychain. Never written to `config.json`, never logged, never printed.
- **Host pinning**: the Bearer token is only ever sent to the active profile's
  server. `api` rejects absolute and `//host` URLs; cross-host redirects are
  refused before a second request is made. `https://` is mandatory except for
  loopback with `--allow-insecure-loopback`.
- **No blind retries**: only GET/HEAD retry on transient failure; POST/PUT/
  PATCH/DELETE never do.
- **The gate is UX, not authorization**: some backend endpoints have no active
  `@PreAuthorize`. Confirming in the CLI does not make an operation permitted
  server-side.

## Agent Skills

```bash
bytedesk skill list                 # embedded skills
bytedesk skill install              # every agent dir that already exists
bytedesk skill install --agent claude
```

Skills land in `~/.claude/skills`, `~/.codex/skills`, `~/.cursor/skills` or
`~/.agents/skills`. `bytedesk-shared` carries the output contract, the exit-10
gate and the host rules; every domain skill says `CRITICAL: read bytedesk-shared first`.

## Environment variables

| Variable | Purpose |
| --- | --- |
| `BYTEDESK_CLI_CONFIG_DIR` | Override the config directory (tests, CI) |
| `BYTEDESK_ACCESS_TOKEN` | Explicit token source for CI / headless use |
| `BYTEDESK_SERVER` | Server URL when no profile is configured |

## Development

```bash
make build           # build ./bytedesk
make test            # go test -race ./...
make lint            # golangci-lint
make quality-gate    # fmt + vet + test
```

Requires Go (see `go.mod`). Read [AGENTS.md](./AGENTS.md) before adding a
command — it explains the SafetySpec, the gate and the output rules.

## Status

**P0 (foundation)** is implemented: auth, profiles, config, org, raw API,
schema, skills, completion, the output/error contract and the security guard
rails. Domain commands for thread / message / ticket / kbase / visitor /
agent / queue / robot follow the plan and are added incrementally; until then
`bytedesk api` covers any endpoint.

Not in the first release by design: `message send` (backend endpoint is an
internal passthrough), PAT login, SSE streaming.

## License

AGPL-3.0 — see [LICENSE](./LICENSE).
