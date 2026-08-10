"""Where is the openCenter CLI?

The Python half of scripts/lib/opencli-paths.sh, with the same search order, so
a checkout that works for the shell scripts works for these too.

    import sys, os
    sys.path.insert(0, os.path.join(os.path.dirname(os.path.abspath(__file__)), "lib"))
    from opencli_paths import resolve_binary

    BINARY = resolve_binary(sys.argv[1] if len(sys.argv) > 1 else None)

These scripts all defaulted to the same absolute path inside one person's home
directory. On any other machine that is a missing file reported at the point of
first use, which reads as a broken CLI rather than as a script that was never
going to work there.
"""
import os
import shutil
import sys

BENCH_ROOT = os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__))))


def _candidates(explicit):
    yield explicit
    yield os.environ.get("OPENCLI_BIN")
    yield os.path.join(BENCH_ROOT, "bin", "opencenter")
    yield os.path.join(BENCH_ROOT, "target", "openCenter-cli", "bin", "opencenter")
    yield os.path.join(BENCH_ROOT, ".opencenter-cli", "bin", "opencenter")
    yield os.path.join(BENCH_ROOT, "..", "openCenter-cli", "bin", "opencenter")
    yield os.path.join(BENCH_ROOT, "..", "opencli-benchmark", "openCenter-cli", "bin", "opencenter")


def resolve_binary(explicit=None, required=True):
    """The opencenter binary, or None when required is False and there is none.

    Exits with an explanation rather than raising: every caller is a script run
    from a terminal, and a traceback about a path says less than a list of the
    places that were looked in.
    """
    for candidate in _candidates(explicit):
        if not candidate:
            continue
        path = os.path.abspath(candidate)
        if os.path.isfile(path) and os.access(path, os.X_OK):
            return path

    # An installed CLI is a legitimate answer, but a checkout beside the bench
    # is the one somebody testing a change means, so PATH comes last.
    found = shutil.which("opencenter")
    if found:
        return found

    if not required:
        return None

    sys.stderr.write(
        "No openCenter binary found.\n\n"
        "Looked for, in order:\n"
        "  the first argument to this script\n"
        "  $OPENCLI_BIN\n"
        + "".join("  %s\n" % os.path.normpath(c)
                  for c in list(_candidates(None))[2:] if c)
        + "  opencenter on $PATH\n\n"
        "Set OPENCLI_BIN, or pass the path as the first argument.\n")
    raise SystemExit(2)
