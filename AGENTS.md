# AGENTS.md

Guidance for AI coding agents and contributors working in this repository.

## What this is

`bytedesk-cli` is the command line interface for the
[bytedesk](https://github.com/Bytedesk/bytedesk) customer service platform.
It is a single Go binary built with Cobra. Its **primary audience is AI
agents**; human ergonomics are a close second.

## Non-negotiable rules

These are security and contract invariants. Do not change them without an
explicit decision from the repository owner.

1. **Secrets never enter argv.** No `--password <value>`, no `--token <value>`.
   Secrets are read from stdin (echo disabled on a TTY) or `$BYTEDESK_ACCESS_TOKEN`.
2. **Secrets never enter the config file.** Tokens live in the OS keychain
   (`internal/credential`). There is no plaintext-file fallback.
3. **Never print a token.** `auth status` reports presence only. Dry-run
   previews show a masked form (`abcd…7890`).
4. **The Bearer token only ever goes to the profile's server.** Raw API paths
   are relative; absolute and `//host` URLs are rejected; redirects to another
   scheme/host are blocked before re-issuing. `https://` is required unless
   the host is loopback and the user passed `--allow-insecure-loopback`.
5. **Never retry a non-idempotent request.** Only GET/HEAD may retry on
   transient failure.
6. **The confirmation gate is not an error.** A `user_required` command
   without `--yes` exits **10** with `risk` and `action`. Agents must obtain
   explicit consent and re-run with `--yes`; never add it silently.
7. **Success envelope has no `code`.** `{ok:true,data,meta}` only. Branch on
   `ok`, never on `code==0` or `code==200`.
8. **Backend business codes are not guessed.** HTTP status first; any non-200
   business code is `api/unknown_code`. Never classify from message text.
9. **CLI confirmation is not authorization.** Some backend endpoints lack an
   active `@PreAuthorize`. The gate is a UX guard, not a security boundary.

## Command metadata is code

Every command with an endpoint registers a `catalog.Spec` (`internal/catalog`)
with a complete **SafetySpec**: `Effect` × `Risk` × `Confirmation` ×
`Idempotency`. The four axes are independent — none is derived from another.
The spec drives `--help`, `bytedesk schema`, runtime validation and the gate.
`Register` panics on an incomplete spec so mistakes fail in tests, not on the
wire. Undeclared writes default to `{write, high, user_required, unknown}`.

## Adding a command

1. Declare the `catalog.Spec` in the command package's `init`.
2. Implement the `cobra.Command`; write output via `cmdutil.Success(cmd.OutOrStdout(), ...)`
   — never `os.Stdout`, so tests can capture it.
3. Call `risk.Gate(spec, action, cmdutil.G.Yes)` **before** touching the
   network for any `user_required` command.
4. Honour `cmdutil.G.DryRun`: render `f.DryRun(...)` and return without a request.
5. Map backend errors through the client; never `fmt.Errorf` a backend failure.
6. Add a test in the package using `runCLI`/`runCLIWith` (see `cmd/helpers_test.go`)
   covering: no-network-when-gated, `--yes` proceeds, dry-run masks the token.
7. If the command is useful to agents, document it in the matching
   `skills/bytedesk-<domain>/SKILL.md`.

## Output

- Success → stdout, exit 0, `{ok:true,...}`.
- Failure → stderr, non-zero, `{ok:false,error:{type,subtype,...}}`.
- `--format json|pretty|table|ndjson|csv`; `--jq` runs gojq and collects every
  generator result (one result stays a scalar).

## Development

```bash
make build          # -> ./bytedesk
make test           # go test -race ./...
make lint           # golangci-lint run
make quality-gate   # fmt + vet + test
```

`gofmt -l .` must print nothing. CI runs on Linux, macOS and Windows.

## Skills

`skills/bytedesk-shared/SKILL.md` is read first by every agent; it carries the
contract above in prose. Domain skills reference it with `CRITICAL: read
bytedesk-shared first`. Install with `bytedesk skill install`.

## Out of scope (first release)

- `message send` — the backend endpoint is an internal protobuf-JSON passthrough.
  Wait for a structured API.
- PAT login — needs backend support.
- SSE / streaming — not needed until a verified use case exists.
