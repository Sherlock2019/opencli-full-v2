package actionsetup

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// The workflow must call a binary that the build actually produces.
//
// It did not. The committed workflow was copied from a prototype where the
// command was called opencenter-test-bench; folding it in here renamed the
// command to opencenter-e2e and nobody updated the file. Every "Run the
// lifecycle" step in CI then invoked a path that did not exist, and the
// evidence upload failed after it because the run never got far enough to
// create a directory. Five CI runs, four of them across a matrix, all failing
// on a name.
//
// Nothing caught it because nothing compared the two. This does.

var binaryCall = regexp.MustCompile(`\./(?:\.bench/)?bin/([a-z0-9-]+)`)

// buildsIn reads the binary names `mise run build` produces.
func buildsIn(t *testing.T, root string) map[string]bool {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(root, ".mise.toml"))
	if err != nil {
		t.Skipf("no .mise.toml at %s: %v", root, err)
	}
	built := map[string]bool{}
	for _, line := range strings.Split(string(raw), "\n") {
		_, after, found := strings.Cut(line, "go build -o ")
		if !found {
			continue
		}
		path := strings.Fields(after)[0]
		built[strings.TrimPrefix(path, "bin/")] = true
	}
	if len(built) == 0 {
		t.Fatal(".mise.toml builds nothing, so no workflow can call anything")
	}
	return built
}

func repoRoot(t *testing.T) string {
	t.Helper()
	// internal/actionsetup -> ../..
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	return root
}

// The workflow this package renders, which is what Install commits into
// somebody else's repository.
func TestTheRenderedWorkflowCallsABinaryThatIsBuilt(t *testing.T) {
	root := repoRoot(t)
	built := buildsIn(t, root)

	rendered := string(Workflow(Options{Kind: KindE2E, E2E: E2EOptions{
		Nightly: "kind", RealEnvironment: "e2e-real-provider",
	}}))

	seen := map[string]bool{}
	for _, match := range binaryCall.FindAllStringSubmatch(rendered, -1) {
		seen[match[1]] = true
	}
	if len(seen) == 0 {
		t.Fatal("the rendered workflow calls no binary at all")
	}
	for name := range seen {
		if !built[name] {
			t.Errorf("the rendered workflow calls ./bin/%s, which `mise run build` "+
				"does not produce (it builds: %s)", name, names(built))
		}
	}
}

// And the copy committed in this repository, which is what CI actually runs.
// The renderer being right did not stop the committed file being wrong.
func TestTheCommittedWorkflowCallsABinaryThatIsBuilt(t *testing.T) {
	root := repoRoot(t)
	built := buildsIn(t, root)

	path := filepath.Join(root, ".github", "workflows", "opencenter-e2e.yml")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Skipf("no committed workflow: %v", err)
	}

	seen := map[string]bool{}
	for _, match := range binaryCall.FindAllStringSubmatch(string(raw), -1) {
		seen[match[1]] = true
	}
	if len(seen) == 0 {
		t.Fatal("the committed workflow calls no binary at all")
	}
	for name := range seen {
		if !built[name] {
			t.Errorf(".github/workflows/opencenter-e2e.yml calls ./bin/%s, which "+
				"`mise run build` does not produce (it builds: %s)", name, names(built))
		}
	}
}

// A workflow that never runs tests nothing. It declared workflow_dispatch,
// pull_request and schedule and no push, so four pushes produced four runs of
// the other workflow and none of this one.
func TestTheWorkflowRunsOnEveryCommit(t *testing.T) {
	rendered := string(Workflow(Options{Kind: KindE2E}))
	if !strings.Contains(rendered, "\n  push:\n") {
		t.Error("the workflow has no push trigger, so it tests nothing until " +
			"somebody opens a pull request")
	}
	// And the job has to accept a push, or the trigger starts a workflow that
	// skips every job in it.
	if !strings.Contains(rendered, "github.event_name == 'push'") {
		t.Error("no job accepts a push, so the push trigger would run nothing")
	}
}

func names(set map[string]bool) string {
	var out []string
	for name := range set {
		out = append(out, name)
	}
	return strings.Join(out, ", ")
}
