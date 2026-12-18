# Live integration tests (`-tags=live`)

Real-backend tests for bytedesk-cli. They are **excluded from `go test ./...`
and from CI** by the `live` build tag and only run on a developer machine
against a local bytedesk backend.

The plan and the safety reasoning live in the main repository:
`docs/plans/2026-12-17-bytedesk-cli-test-plan.md`.

## Requirements

- A bytedesk backend on **`http://127.0.0.1:9003`** (the server is fixed; the
  suite never talks to anything else and disables proxies for loopback).
- A valid access token in **`BYTEDESK_ACCESS_TOKEN`**. The token never enters
  argv and is never printed; a test that sees it in any output fails.
- Default password login is **not** exercised: wrong passwords can lock the
  admin account. Password login is covered by fake-server unit tests only.

## Run

```bash
# Default: read-only against the real backend + negative/safety cases.
# No write request is ever sent.
BYTEDESK_ACCESS_TOKEN=... go test -tags=live ./cmd -run '^TestLive' -v

# Opt-in write layers (L2/L3): create, update and soft-delete objects that
# the same run created. Nothing else is touched.
BYTEDESK_ACCESS_TOKEN=... BYTEDESK_TEST_WRITE=1 \
  BYTEDESK_TEST_LAYERS=L2,L3 go test -tags=live ./cmd -run '^TestLive' -v
```

| Env | Meaning |
| --- | --- |
| `BYTEDESK_ACCESS_TOKEN` | required; the only credential source |
| `BYTEDESK_TEST_WRITE=1` | unlocks L2/L3 (still needs their layer selected) |
| `BYTEDESK_TEST_LAYERS` | comma list; default `L1,L5` |

## Layers

| Layer | What it does | Side effects |
| --- | --- | --- |
| L1 | every read command against the real backend; asserts response shape and the query params the server actually requires | none (GET only) |
| L2 | update commands on objects created in the same run; proves read-merge-write keeps untouched fields | soft-deleted afterwards |
| L3 | create/get/delete lifecycle per object kind | soft-deleted afterwards |
| L4 | high-risk commands (`org leave/switch`, `queue unreplied`, `ticket action/close`) **only on their confirmation-gate path** | none; `--yes` is never passed |
| L5 | negative/safety cases against fake servers or must-fail requests | none |

Objects created by L2/L3 are registered by UID and deleted LIFO in
`t.Cleanup`. There is **no name-prefix sweep**: a failed cleanup prints the
residual UID and fails the test instead of touching anything else. Deletes
are soft deletes on the server, so rows remain in the database.

## Known environment limits

- The local dev backend can stall for tens of seconds (debugger breakpoints,
  slow health checks). Each test does a bounded warm-up retry; a persistent
  stall shows up as `network/timeout`.
- FAQ delete synchronises the Elasticsearch index first. With ES down the
  server answers 500 before deleting; the FAQ lifecycle test then skips that
  step and reports the residual UID.

## Coverage manifest

`liveCoverage` in `cmd/live_integration_test.go` maps every `schema` path to
one of `live-read`, `live-test-object`, `gate-only` or `fake-only`.
`TestLiveL1Schema` fails when the manifest and `bytedesk schema` disagree.
