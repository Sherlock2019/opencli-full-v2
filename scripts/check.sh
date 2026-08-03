#!/usr/bin/env bash
# Build and test everything in this repository.
set -uo pipefail
cd "$(dirname "$0")/.."

for candidate in "$HOME/.local/share/mise/installs/go"/*/bin; do
  [[ -x "$candidate/go" ]] && export PATH="$candidate:$PATH" && break
done

status=0
echo "== executable bits =="
# Editing over the Windows share resets scripts to 644, and the symptom is
# "./start.sh: Permission denied" rather than anything to do with the change.
bash scripts/fix-exec-bits.sh --check || status=1

echo
echo "== gofmt =="
out="$(gofmt -l cmd internal 2>&1)"
if [[ -n "$out" ]]; then gofmt -w cmd internal; echo "formatted: $out"; else echo "clean"; fi

echo
echo "== go vet =="
go vet ./... 2>&1 && echo clean || status=1

echo
echo "== go build =="
go build ./... 2>&1 && echo clean || status=1

echo
echo "== go test =="
go test ./internal/... ./cmd/... 2>&1 | grep -Ev 'no test files' || status=1

exit "$status"
