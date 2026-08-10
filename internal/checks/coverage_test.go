package checks

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// Does every command the CLI offers get run by something?
//
// scripts/command-gap.sh answered this, and answered it well, but it needed a
// binary at a path on one person's machine and nothing ever ran it. So the
// number it produced was true on the day somebody typed it and unknown
// afterwards — which, for the one measurement that says whether this bench does
// what it claims, is the same as not having it.
//
// The catalogue side comes from config/commands.json, which CI regenerates from
// the freshly built binary before the run. The coverage side is read out of this
// package's own source, so a command stops counting as covered the moment the
// check invoking it is deleted.
//
// A command with no invocation is a failure, not a warning. knownUncovered below
// is the debt that existed when this test was written; it is an explicit list
// precisely so that it can only shrink, and so a NEW command can never join it
// silently.

// knownUncovered is the coverage debt this test was born with.
//
// Every entry is a command config/commands.json reports and no check invokes.
// Removing one is always safe; adding one requires saying why in review, which
// is the whole point of it being a list rather than a threshold.
var knownUncovered = map[string]string{}

type catalogueCommand struct {
	ID      string `json:"id"`
	IsGroup bool   `json:"is_group"`
	Needs   []string
}

type catalogue struct {
	Total        int `json:"total_commands"`
	Environments []struct {
		ID       string             `json:"id"`
		Commands []catalogueCommand `json:"commands"`
	} `json:"environments"`
}

func packageDir(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot locate this test file")
	}
	return filepath.Dir(file)
}

// loadCatalogue reads the command list CI regenerates from the binary.
func loadCatalogue(t *testing.T) catalogue {
	t.Helper()
	path := filepath.Join(packageDir(t), "..", "..", "config", "commands.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Skipf("no command catalogue at %s: %v", path, err)
	}
	var loaded catalogue
	if err := json.Unmarshal(raw, &loaded); err != nil {
		t.Fatalf("config/commands.json does not parse: %v", err)
	}
	return loaded
}

// commandIDs is every distinct command in the catalogue, across environments.
func (c catalogue) commandIDs() []string {
	seen := map[string]bool{}
	var out []string
	for _, environment := range c.Environments {
		for _, command := range environment.Commands {
			id := strings.TrimSpace(command.ID)
			if id == "" || seen[id] {
				continue
			}
			seen[id] = true
			out = append(out, id)
		}
	}
	sort.Strings(out)
	return out
}

// invokedCommands reads every argument sequence this package passes to the
// binary, out of the source rather than by running anything.
//
// Both shapes the package uses are covered by one rule — take the leading run
// of string literals from any expression list:
//
//	{Args: []string{"cluster", "backup", "list"}, ...}   a coverage invocation
//	t.Run("cluster", "init", reference)                  a behaviour check
//
// The trailing non-literal arguments (a fixture reference, a generated name)
// stop the run, which is exactly right: they are never part of the command
// path.
func invokedCommands(t *testing.T, known map[string]bool) map[string]bool {
	t.Helper()
	dir := packageDir(t)

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read %s: %v", dir, err)
	}

	invoked := map[string]bool{}
	fset := token.NewFileSet()
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".go") {
			continue
		}
		// The test files themselves do not test the CLI, and counting their
		// fixtures as coverage would let a deleted check look covered.
		if strings.HasSuffix(entry.Name(), "_test.go") {
			continue
		}
		file, err := parser.ParseFile(fset, filepath.Join(dir, entry.Name()), nil, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", entry.Name(), err)
		}
		ast.Inspect(file, func(node ast.Node) bool {
			switch typed := node.(type) {
			case *ast.CallExpr:
				recordCommand(leadingStrings(typed.Args), known, invoked)
			case *ast.CompositeLit:
				recordCommand(leadingStrings(typed.Elts), known, invoked)
			}
			return true
		})
	}
	return invoked
}

// leadingStrings takes the maximal leading run of string literals.
func leadingStrings(expressions []ast.Expr) []string {
	var out []string
	for _, expression := range expressions {
		literal, ok := expression.(*ast.BasicLit)
		if !ok || literal.Kind != token.STRING {
			break
		}
		value, err := strconv.Unquote(literal.Value)
		if err != nil {
			break
		}
		out = append(out, value)
	}
	return out
}

// recordCommand marks every catalogue command that is a prefix of this
// argument sequence.
//
// Prefixes rather than only the longest match, because running
// `cluster backup list` exercises the `cluster backup` group's routing too, and
// a group whose only appearance is as somebody else's prefix is genuinely
// reached. A leading "--flag" is not a command and stops the walk.
func recordCommand(args []string, known map[string]bool, invoked map[string]bool) {
	for length := 1; length <= len(args); length++ {
		if strings.HasPrefix(args[length-1], "-") {
			return
		}
		candidate := strings.Join(args[:length], " ")
		if known[candidate] {
			invoked[candidate] = true
		}
	}
}

// The regression guard. A command the binary offers and nothing invokes is a
// command this bench does not test, however many checks exist.
func TestEveryCatalogueCommandIsInvoked(t *testing.T) {
	loaded := loadCatalogue(t)
	ids := loaded.commandIDs()
	if len(ids) == 0 {
		t.Fatal("config/commands.json lists no commands at all")
	}

	known := make(map[string]bool, len(ids))
	for _, id := range ids {
		known[id] = true
	}
	invoked := invokedCommands(t, known)

	var uncovered, staleAllowance []string
	for _, id := range ids {
		if invoked[id] {
			if _, allowed := knownUncovered[id]; allowed {
				staleAllowance = append(staleAllowance, id)
			}
			continue
		}
		if _, allowed := knownUncovered[id]; allowed {
			continue
		}
		uncovered = append(uncovered, id)
	}

	if len(uncovered) > 0 {
		t.Errorf("%d of %d commands are never invoked by any check:\n  opencenter %s\n\n"+
			"A command nobody runs is a command nobody tests. Add an invocation in "+
			"coverage.go, or — if it genuinely cannot be exercised here — add it to "+
			"knownUncovered with the reason.",
			len(uncovered), len(ids), strings.Join(uncovered, "\n  opencenter "))
	}

	// An allowance for a command that is now covered is debt that was paid and
	// not written off. Left in place it hides the next regression on that
	// command, so it fails too.
	if len(staleAllowance) > 0 {
		t.Errorf("%d entries in knownUncovered are now covered and should be deleted:\n  %s",
			len(staleAllowance), strings.Join(staleAllowance, "\n  "))
	}
}

// The catalogue's own count has to match what it lists, or every figure derived
// from it — including the one CI prints — is describing a different file.
func TestCatalogueTotalMatchesItsContents(t *testing.T) {
	loaded := loadCatalogue(t)
	if loaded.Total == 0 {
		t.Skip("this catalogue records no total")
	}
	if got := len(loaded.commandIDs()); got != loaded.Total {
		t.Errorf("config/commands.json says total_commands is %d but lists %d distinct commands",
			loaded.Total, got)
	}
}
