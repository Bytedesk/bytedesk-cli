#!/bin/sh
# Run before tagging a release: everything CI checks, locally.
set -eu
test -z "$(gofmt -l .)" || { echo "gofmt:"; gofmt -l .; exit 1; }
go vet ./...
go test -race ./...
go build ./...
for d in skills/*/; do
  f="$d/SKILL.md"
  test -f "$f" || { echo "missing $f"; exit 1; }
  head -1 "$f" | grep -q '^---$' || { echo "$f: missing frontmatter"; exit 1; }
done
goreleaser check
echo "release preflight OK"
