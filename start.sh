#!/usr/bin/env bash
#
# Start the openCenter CLI test bench console.
#
#   ./start.sh                 build and open the console
#   ./start.sh --port 8080     listen somewhere else
#   ./start.sh --no-open       do not open a browser
#   ./start.sh --allow-mutate  let the Kind and FLEX environments create things
#
# Everything else — running one environment from the terminal, checking
# prerequisites — is under `bin/bench --help`.
set -euo pipefail

cd "$(dirname "$0")"

PORT=7676
OPEN=1
while [[ $# -gt 0 ]]; do
  case "$1" in
    --port)         PORT="${2:?--port needs a number}"; shift 2 ;;
    --no-open)      OPEN=0; shift ;;
    --allow-mutate) export OPENCLI_ALLOW_MUTATE=1; shift ;;
    -h|--help)      sed -n '3,12p' "$0" | sed 's/^# \{0,1\}//'; exit 0 ;;
    *) echo "unknown option $1 (try --help)" >&2; exit 1 ;;
  esac
done

# Find a Go new enough to build this. mise is preferred because it pins the
# version the bench was developed against, but any recent toolchain works.
if ! command -v go >/dev/null 2>&1; then
  for candidate in "$HOME/.local/share/mise/installs/go"/*/bin; do
    [[ -x "$candidate/go" ]] && export PATH="$candidate:$PATH" && break
  done
fi
if ! command -v go >/dev/null 2>&1; then
  cat >&2 <<'MESSAGE'
No Go toolchain found. The bench is a Go program.

  curl https://mise.run | sh
  export PATH="$HOME/.local/bin:$PATH"
  mise install go

or install Go 1.24 or newer from your distribution.
MESSAGE
  exit 1
fi

# The binary under test. Point at your own build with OPENCLI_BIN; otherwise
# the bench looks in ./bin, then beside this checkout, then on PATH.
if [[ -n "${OPENCLI_BIN:-}" && ! -x "${OPENCLI_BIN}" ]]; then
  echo "OPENCLI_BIN is set to ${OPENCLI_BIN}, which is not executable." >&2
  exit 1
fi

mkdir -p bin
go build -o bin/bench ./cmd/bench

ARGS=(--addr "127.0.0.1:$PORT")
[[ $OPEN -eq 0 ]] && ARGS+=(--no-open)

exec ./bin/bench ui "${ARGS[@]}"
