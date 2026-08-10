# Where is the openCenter CLI?
#
# Every script here answered that with the same absolute path into one person's
# home directory. It worked for that person and for nobody else — and it failed
# late and confusingly, because a missing binary at a hardcoded path reads as
# "the CLI is broken" rather than "this script was never meant to run on your
# machine".
#
# Source this instead:
#
#     . "$(dirname "$0")/lib/opencli-paths.sh"
#     BIN="$(resolve_opencli_bin "${1:-}")"
#     CLI="$(resolve_opencli_repo "${1:-}")"
#
# The search order is the same in both, and in scripts/lib/opencli_paths.py, so
# a checkout that works for one works for all of them.

# resolve_opencli_bin prints the path to the opencenter binary, or explains what
# it looked for and returns non-zero.
resolve_opencli_bin() {
  candidate="${1:-}"
  bench_root="$(cd "$(dirname "${BASH_SOURCE[0]:-$0}")/../.." && pwd)"

  for path in \
    "${candidate}" \
    "${OPENCLI_BIN:-}" \
    "${bench_root}/bin/opencenter" \
    "${bench_root}/target/openCenter-cli/bin/opencenter" \
    "${bench_root}/.opencenter-cli/bin/opencenter" \
    "${bench_root}/../openCenter-cli/bin/opencenter" \
    "${bench_root}/../opencli-benchmark/openCenter-cli/bin/opencenter"
  do
    [ -n "${path}" ] || continue
    if [ -x "${path}" ]; then
      # Normalised, because several candidates are written relative to the
      # bench root and a path with /../ in the middle is the one people paste
      # into a bug report.
      printf '%s/%s\n' \
        "$(cd "$(dirname "${path}")" && pwd -P)" "$(basename "${path}")"
      return 0
    fi
  done

  # Anything on PATH, last: an installed CLI is a legitimate answer, but a
  # checkout beside the bench is the one somebody testing a change means.
  if command -v opencenter >/dev/null 2>&1; then
    command -v opencenter
    return 0
  fi

  cat >&2 <<EOF
No openCenter binary found.

Looked for, in order:
  the first argument to this script
  \$OPENCLI_BIN
  ${bench_root}/bin/opencenter
  ${bench_root}/target/openCenter-cli/bin/opencenter
  ${bench_root}/.opencenter-cli/bin/opencenter
  ${bench_root}/../openCenter-cli/bin/opencenter
  opencenter on \$PATH

Set OPENCLI_BIN, or pass the path as the first argument.
EOF
  return 1
}

# resolve_opencli_repo prints the CLI checkout, for the scripts that build it
# rather than run it.
resolve_opencli_repo() {
  candidate="${1:-}"
  bench_root="$(cd "$(dirname "${BASH_SOURCE[0]:-$0}")/../.." && pwd)"

  for path in \
    "${candidate}" \
    "${OPENCENTER_CLI:-}" \
    "${bench_root}/target/openCenter-cli" \
    "${bench_root}/.opencenter-cli" \
    "${bench_root}/../openCenter-cli" \
    "${bench_root}/../opencli-benchmark/openCenter-cli"
  do
    [ -n "${path}" ] || continue
    if [ -f "${path}/go.mod" ]; then
      (cd "${path}" && pwd)
      return 0
    fi
  done

  cat >&2 <<EOF
No openCenter CLI checkout found.

Looked for a directory with a go.mod in it, in order:
  the first argument to this script
  \$OPENCENTER_CLI
  ${bench_root}/target/openCenter-cli
  ${bench_root}/.opencenter-cli
  ${bench_root}/../openCenter-cli

Set OPENCENTER_CLI, or pass the path as the first argument.
EOF
  return 1
}
