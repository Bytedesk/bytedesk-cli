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
GoReleaser for each tagged release. The script verifies the SHA-256 checksum
from the release's `checksums.txt` and refuses to install if it does not
match. Every archive also carries `LICENSE` and `NOTICE` (see License).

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

Commands that delete, close/act on tickets, mark everything replied, change
organization, or call a non-GET endpoint through `bytedesk api` are
`user_required`. Without `--yes` they exit `10`:

```json
{ "ok": false, "error": { "type": "confirmation", "subtype": "confirmation_required", "risk": "high", "action": "org leave abc123", "message": "...", "hint": "..." } }
```

Agents: show `action` and `risk` to the user, get explicit consent, then re-run
the **same** command with `--yes`. Never add `--yes` on your own.

Writes that need a discovery read before they can name their action (e.g.
`ticket close`, and every `update` that merges) still perform that **read**
during `--dry-run` so the preview is accurate; the preview reports
`offline:false` and `discoveryRequests:1` to disclose it. The write itself is
never sent in dry-run.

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
| `thread list [--org]` / `get` / `topics` / `topic` · `star` / `mute` / `top` / `hide` | Conversations (reversible settings need no `--yes`) |
| `message list --thread\|--topic` / `get` / `unread` | Messages (no send) |
| `ticket list [--org\|--workbench]` / `get` / `stats` / `actions` / `history` / `comment list` · `action --action <key>` · `close` | Tickets (`action`/`close` exit 10 until `--yes`) |
| `kbase list` / `get` · `create --data` · `update --set k=v` · `delete` | Knowledge bases (delete exits 10) |
| `faq list [--kb]` / `get` · `create` · `update` · `delete` | FAQs |
| `robot list` / `get` · `create` / `update` / `delete` · `prompt` / `model` / `kb` | AI robots |
| `visitor list` / `get` · `update --note` · `tags` · `agent status list` · `queue list/get/stats/queuing` · `unreplied --replied-all` · `workgroup list` | Service operations (`unreplied` exits 10) |
| `api <METHOD> <path>` | Raw REST call, pinned to the profile server |
| `schema [command]` | Introspect declared commands, flags and safety |
| `skill install/list` | Install the embedded Agent Skills |
| `completion bash\|zsh\|fish\|powershell` | Shell completion |

### Global flags

`--format json|pretty|table|ndjson|csv` · `--jq <expr>` · `--profile <name>` ·
`--dry-run` · `--page-all` · `--page-limit N` · `--page-delay ms` ·
`--allow-insecure-loopback` · `--yes` · `--timeout <sec>` (default 60)

Global flags go **before** the domain command: `bytedesk --format table schema`.

`--jq` emits the projected value itself — `bytedesk thread list --jq '.[0].uid'`
prints a bare uid you can pipe. Commands whose endpoint needs the current user
or organization (`ticket stats`, `ticket actions`, `queue stats`, writes
without `--to`) resolve it from `/user/profile` once per process; dry-run
discloses that read as `discoveryRequests`.

**Deletes are soft deletes** on the server: the object leaves lists but
`query/uid` still resolves it. The CLI prints a one-line note on stderr after a
delete so this is not mistaken for a failed delete.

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
gate, the host rules and the paging semantics; one skill per domain
(`bytedesk-thread`, `-message`, `-ticket`, `-kbase`, `-robot`, `-visitor`,
`-agent`, `-queue`, `-org`) each says `CRITICAL: read bytedesk-shared first`
and ends with an intent table and an SOP.

## Environment variables

| Variable | Purpose |
| --- | --- |
| `BYTEDESK_CLI_CONFIG_DIR` | Override the config directory (tests, CI) |
| `BYTEDESK_ACCESS_TOKEN` | Explicit token source for CI / headless use |
| `BYTEDESK_SERVER` | Server URL when no profile is configured |
| `BYTEDESK_SKILLS_HOME` | Overrides `~` for `skill install` target directories |

## Development

```bash
make build           # build ./bytedesk
make test            # go test -race ./...
make lint            # golangci-lint
make quality-gate    # fmt + vet + test
```

Requires Go (see `go.mod`). Read [AGENTS.md](./AGENTS.md) before adding a
command — it explains the SafetySpec, the gate, the output rules and the
`cmdutil.ReadSpec` helper every read command is built on.

## Status

**P0 (foundation), P1 (read-only domains) and P2 (verified writes) are
implemented.** 52 commands are declared in the schema. Writes follow the
declared SafetySpec: reversible settings (`thread star/mute/top/hide`) need
no confirmation; creates and merged updates are medium-risk; deletes,
`ticket action/close` and `queue unreplied` are `user_required` and exit 10
until `--yes`. Updates on kbase/faq/robot **read the object, merge your
`--set` pairs, then write the whole object**, because the backend's update is
replace-style and would otherwise reset untouched fields to DTO defaults.
`ticket close` never invents an action key: it asks the server which close
action applies and shows it in the gate message.

Not in the first release by design: `message send` (internal passthrough
endpoint), `ticket update` (replace-style full-object write with a wide
field set), `agent status set` (status enum not verified server-side), PAT
login, SSE streaming.

## License

AGPL-3.0 — see [LICENSE](./LICENSE). Release archives include a [NOTICE](./NOTICE)
pointing to the Corresponding Source (this repository, at the release tag)
and listing the third-party components (all Apache-2.0 / MIT / BSD).
