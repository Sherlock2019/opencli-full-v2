#!/usr/bin/env bash
#
# Start the openCenter CLI test bench.
#
#   ./start.sh                  build and open the console
#   ./start.sh --port 8080      listen somewhere else
#   ./start.sh --no-open        do not open a browser
#   ./start.sh --allow-mutate   permit deploy, destroy and bootstrap
#   ./start.sh --refresh        re-read the command list from the binary first
#   ./start.sh --kind           build the Kind cluster first, so the deploy and
#                               day-two commands have something to talk to
#
# Point it at the binary to test:
#   export OPENCLI_BIN=/path/to/openCenter-cli/bin/opencenter
#
set -euo pipefail
cd "$(dirname "$0")"

PORT=7700
OPEN=1
REFRESH=0
KIND=0
while [[ $# -gt 0 ]]; do
  case "$1" in
    --port)         PORT="${2:?--port needs a number}"; shift 2 ;;
    --no-open)      OPEN=0; shift ;;
    --allow-mutate) export OPENCLI_ALLOW_MUTATE=1; shift ;;
    --refresh)      REFRESH=1; shift ;;
    --kind)         KIND=1; shift ;;
    # 3..15 is the comment block above; anything past it is code.
    -h|--help)      sed -n '3,15p' "$0" | sed 's/^# \{0,1\}//'; exit 0 ;;
    *) echo "unknown option $1 (try --help)" >&2; exit 1 ;;
  esac
done

# The Go this repository was developed against. Some distributions ship one too
# old to parse a modern go.mod, and mise is not always on PATH here.
if ! command -v go >/dev/null 2>&1 || ! go version 2>/dev/null | grep -qE 'go1\.(2[4-9]|[3-9][0-9])'; then
  for candidate in "$HOME/.local/share/mise/installs/go"/*/bin; do
    [[ -x "$candidate/go" ]] && export PATH="$candidate:$PATH" && break
  done
fi
if ! command -v go >/dev/null 2>&1; then
  echo "No Go 1.24+ found. Install Go, or: curl https://mise.run | sh && mise install go" >&2
  exit 1
fi

# The command list is generated from the binary, never kept by hand. Regenerate
# it when asked, or when it does not exist yet.
if [[ $REFRESH -eq 1 || ! -f config/commands.json ]]; then
  echo "reading the command list from the binary..."
  python3 scripts/generate-commands-json.py > config/commands.json.tmp
  mv config/commands.json.tmp config/commands.json
  python3 scripts/summarise-commands.py
  echo
fi

mkdir -p bin
go build -o bin/testlab ./cmd/testlab

# The cluster is built before the server starts rather than in the background,
# so a failure is seen here rather than discovered later by pressing Run on a
# command that had nothing to talk to. It is not fatal: everything up to
# "generate" works against files and is still worth running without a cluster.
if [[ $KIND -eq 1 ]]; then
  echo
  # Invoked through bash, not as ./script. Editing a file over the Windows
  # share strips the execute bit, and a missing +x should not be the reason
  # a cluster does not get built.
  if ! bash scripts/kind-cluster.sh up; then
    echo
    echo "The cluster could not be built. Starting anyway — the commands that" >&2
    echo "do not need one still work, and the page has a button to retry." >&2
  fi
  echo
fi

ARGS=(--addr "127.0.0.1:$PORT")
[[ $OPEN -eq 0 ]] && ARGS+=(--no-open)

exec ./bin/testlab "${ARGS[@]}"
