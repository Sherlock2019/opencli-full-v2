package actionsetup

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// A path into somebody's home directory, in a script anybody is invited to run.
//
// Ten scripts defaulted to the same absolute path inside one person's home. On
// that machine they worked; everywhere else they failed at the point of first
// use, reporting a missing binary — which reads as "the CLI is broken" rather
// than "this script was never going to run here". One of them
// (verify-cli-fixes.sh) skipped a whole section in silence instead, so the
// check it performs had effectively never run anywhere else.
//
// scripts/lib/opencli-paths.sh and scripts/lib/opencli_paths.py search for the
// binary and the checkout, and say what they looked for when they find neither.
var homePath = regexp.MustCompile(`(?:/home/[a-z0-9_-]+|/Users/[A-Za-z0-9_-]+)/`)

func TestNoScriptHardcodesAHomeDirectory(t *testing.T) {
	root := repoRoot(t)
	dir := filepath.Join(root, "scripts")

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Skipf("no scripts directory: %v", err)
	}

	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if !strings.HasSuffix(name, ".sh") && !strings.HasSuffix(name, ".py") &&
			!strings.HasSuffix(name, ".js") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}

		for number, line := range strings.Split(string(raw), "\n") {
			trimmed := strings.TrimSpace(line)
			// $HOME is portable and correct; a spelled-out home directory is
			// the thing that only works for one person.
			if strings.Contains(trimmed, "$HOME") || strings.Contains(trimmed, "${HOME}") {
				continue
			}
			if match := homePath.FindString(trimmed); match != "" {
				t.Errorf("scripts/%s:%d hardcodes %s — use scripts/lib/opencli-paths.sh "+
					"(or opencli_paths.py) so it works in any checkout:\n    %s",
					name, number+1, match, trimmed)
			}
		}
	}
}

// The resolvers themselves have to exist, since every script now depends on
// them and a missing one fails at the first line rather than the last.
func TestThePathResolversExist(t *testing.T) {
	root := repoRoot(t)
	for _, relative := range []string{
		filepath.Join("scripts", "lib", "opencli-paths.sh"),
		filepath.Join("scripts", "lib", "opencli_paths.py"),
	} {
		if _, err := os.Stat(filepath.Join(root, relative)); err != nil {
			t.Errorf("%s is missing, but scripts source it: %v", relative, err)
		}
	}
}
