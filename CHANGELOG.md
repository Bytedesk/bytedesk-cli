# Changelog

All notable changes to this project are documented here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the project
adheres to [Semantic Versioning](https://semver.org/).

## [Unreleased]

### Added — P0 foundation

- Cobra command tree with `--format json|pretty|table|ndjson|csv`, `--jq`,
  `--profile`, `--dry-run`, `--page-all/--page-limit/--page-delay`,
  `--allow-insecure-loopback`, `--yes`.
- Typed error contract (`errs/`): closed Category set, declared Subtypes,
  exit codes derived from Category, `confirmation` gate exiting **10**.
- Output envelope `{ok,data,meta}` on stdout; `{ok:false,error:{...}}` on
  stderr; success never carries a `code`. Untyped errors are wrapped so a
  bare string never reaches the wire.
- `auth login --access-token-stdin` (validated via `/auth/v1/login/accessToken`)
  and `--username/--password-stdin` (echo disabled on a TTY). Secrets are
  stored in the OS keychain; no `--password`/`--token` flags exist.
- `auth status [--check]`, `auth logout [--local]` (server revocation failure
  is reported as `serverRevoked:false`, never as success).
- `profile add/use/list/remove`, `config init/set/get/list` (non-sensitive only).
- `org list`, `org switch --org` (echoes the server-reported
  `currentOrganization`), `org leave --org`.
- `api <METHOD> <path> [--params JSON] [--data JSON|@file]`: relative paths
  pinned to the profile server; non-GET is gated behind `--yes`.
- `schema [command]`: offline projection of every declared command's flags,
  SafetySpec and endpoint.
- `skill install [--agent]` / `skill list`: embedded `bytedesk-shared` skill.
- Shell completion for bash, zsh, fish, powershell.
- HTTP client guard rails: https-only (loopback opt-in), userinfo rejected,
  cross-host redirects blocked before re-issue, non-idempotent requests never
  retried, backend `JsonResult` translated by status first.
- GitHub Actions CI (build/vet/race tests on Linux, macOS, Windows;
  golangci-lint; skills & schema contract checks), GoReleaser config, Makefile.

### Security

- Deterministic table/CSV column ordering (sorted) so output is stable.
- `--jq` collects every generator result; a single result stays a scalar.
