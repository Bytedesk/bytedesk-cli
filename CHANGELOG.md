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

### Release readiness

- AGPL-3.0 compliance for binary distribution: every release archive now ships
  `LICENSE` and a `NOTICE` (Corresponding Source pointer + third-party
  component list); CI fails if either is dropped from `.goreleaser.yaml`.
- `scripts/install.sh` now **verifies checksums for real**: it downloads the
  separate `checksums.txt` release asset (it was never inside the archive, so
  the old check was silently skipped), supports `shasum` on macOS, and refuses
  to install an unverified binary.

### Added — P2 verified writes

- `cmdutil.WriteSpec`: one declaration per write command drives the schema, the
  gate, the dry-run preview and the request. A write without a complete
  SafetySpec is a programming error (panics at registration); `effect=read`
  and "destructive without confirmation" are rejected.
- `ticket action --uid --action <key> [--to] [--reason]` executes a
  server-discovered workflow action (`write / high / user_required / safe` —
  the server is idempotent for terminal tickets and duplicate task
  submissions). `ticket close --uid` asks `ticket actions` which `close` /
  `forceClose` applies and uses that exact key; the gate message quotes the
  discovered key and label. It refuses to invent a key when none is available.
- `thread star/mute/top/hide --uid --value` — reversible settings,
  `write / low / not_required / safe`; `star` is Integer 1/0 on the server,
  the rest Boolean.
- `kbase|faq|robot create --data <json|@file>` (verbatim object),
  `update --uid --set k=v…` (**GET → merge → POST the full object**: the
  backend's `modelMapper.map` is replace-style and would reset untouched
  fields to DTO defaults), `delete --uid` (`destructive / high /
  user_required`). Robot adds `prompt --text`, `model --model`, `kb --kb`.
- `visitor update --uid --note` and `visitor tags --uid --tags a,b` target
  different endpoints because the server's `update()` ignores tags and
  `updateTagList()` replaces the whole list. `queue unreplied --replied-all`
  is `high / user_required` and requires the flag explicitly.
- Dry-run previews for writes report `offline:true|false` and
  `discoveryRequests`, so a read-only discovery GET made to name the action is
  disclosed; the write itself is never sent in dry-run.
- Cobra usage errors (missing required flag, unknown flag/command) are now
  typed `validation` errors (exit 2) instead of `internal` (exit 5).

### Added — P1 read-only domains

- `--page-all` / `--page-limit` / `--page-delay` now actually paginate:
  consecutive `pageNumber` requests over the server's `StablePageResult`,
  records concatenated as `data`, `meta.truncated: true` when the limit caps
  the run, and a failed page is an error that names how many pages were
  collected (never a silent partial result).
- `--dry-run` reports `profile` and `organizationVerified: false` (it never
  calls the server to resolve the organization).
- Read commands (all declared `read / low / not_required / safe`):
  `thread list [--org] [--status] [--owner-uid]`, `thread get`, `thread topics`, `thread topic`;
  `message list --thread|--topic`, `message get`, `message unread`;
  `ticket list [--org|--workbench] [--status --priority --assignee --reporter --workgroup]`,
  `ticket get --uid|--thread`, `ticket stats`, `ticket actions`, `ticket history`, `ticket comment list`;
  `kbase list/get`, `faq list [--kb]`, `faq get`; `robot list/get`;
  `visitor list/get`, `agent status list`, `queue list/get/stats/queuing`, `workgroup list`.
- `cmdutil.ReadSpec`: one declaration per read command drives the catalog
  (`bytedesk schema`), the request and the envelope; `Permission` is only set
  where the backend `@PreAuthorize` is active.
- Domain Agent Skills: `bytedesk-thread/-message/-ticket/-kbase/-robot/-visitor/-agent/-queue/-org`
  with intent tables and SOPs; shared skill documents paging and dry-run.
- `schema` snapshot test so declaration changes are reviewed.

### Changed

- `profile add` / `auth login` with `--allow-insecure-loopback` now persist
  the opt-in (`config set allowInsecureLoopback false` revokes it); previously
  the very next command still refused the loopback server.
- Backend endpoint matrix corrected against the controllers: kbase / faq /
  robot / visitor / queue / workgroup list are `/query/org` (there is no bare
  `/query`); `thread list` is `/query` with `--org` → `/query/org`.

### Security

- Deterministic table/CSV column ordering (sorted) so output is stable.
- `--jq` collects every generator result; a single result stays a scalar.
