package actionsetup

import (
	"strings"
	"testing"
)

// Which tree is which, when the workflow is installed somewhere else.
//
// This was inverted, and the inversion was invisible from the bench's own
// repository — where building "the bench" in the checkout happens to be right.
// Installed into openCenter-cli-testDzoan, the repository it is actually
// configured for, it could never have worked: there is no bench in that
// repository to build, and --cli-repo pointed at a fixed ref of a third one, so
// every run would have tested a pinned commit rather than the change under
// review.

func TestInstalledElsewhereItFetchesTheBenchAndTestsTheCheckout(t *testing.T) {
	rendered := string(Workflow(Options{Kind: KindE2E}))

	// The bench is not in the target repository, so it has to be fetched.
	if !strings.Contains(rendered, "repository: "+DefaultBenchRepo) {
		t.Error("the workflow does not check out the test bench, so there is no " +
			"lifecycle binary to run")
	}
	if !strings.Contains(rendered, "path: .bench") {
		t.Error("the bench is not checked out to .bench")
	}
	if !strings.Contains(rendered, "working-directory: .bench") {
		t.Error("the build does not run in the bench checkout, so it would try to " +
			"build the repository under test as though it were the bench")
	}
	if !strings.Contains(rendered, "./.bench/bin/opencenter-e2e") {
		t.Error("the workflow does not call the binary where the bench was built")
	}

	// And the thing under test is the commit that triggered the run.
	if !strings.Contains(rendered, `--cli-repo "$GITHUB_WORKSPACE"`) {
		t.Error("--cli-repo does not point at this checkout, so CI would test some " +
			"other commit than the one that triggered it")
	}
	if strings.Contains(rendered, "path: .cli-source") {
		t.Error("a CLI source was checked out even though none was named, which " +
			"pins CI to a fixed ref")
	}
}

// Naming a CLI repository is the exception, and it must say what it costs: the
// run stops testing the commit that triggered it.
func TestANamedCLIRepositoryIsUsedInstead(t *testing.T) {
	rendered := string(Workflow(Options{Kind: KindE2E,
		E2E: E2EOptions{CLIRepo: "opencenter-cloud/openCenter-cli"}}))

	if !strings.Contains(rendered, "repository: opencenter-cloud/openCenter-cli") {
		t.Error("the named CLI repository is not checked out")
	}
	if !strings.Contains(rendered, `--cli-repo "$GITHUB_WORKSPACE/.cli-source"`) {
		t.Error("--cli-repo does not point at the named checkout")
	}
}

// In the bench's own repository there is no second copy to fetch.
func TestInPlaceUsesTheCheckoutItAlreadyHas(t *testing.T) {
	rendered := string(Workflow(Options{Kind: KindE2E, E2E: E2EOptions{InPlace: true}}))

	if strings.Contains(rendered, "path: .bench") {
		t.Error("the bench is checked out into its own repository, which is a " +
			"second copy of what is already there")
	}
	if !strings.Contains(rendered, "./bin/opencenter-e2e") {
		t.Error("in place, the binary is not where the build puts it")
	}
	if strings.Contains(rendered, "working-directory: .bench") {
		t.Error("the build runs in a directory that was never checked out")
	}
}

// Whatever the shape, the run must never lose the channel that makes local and
// CI results comparable.
func TestEveryInvocationDeclaresTheChannel(t *testing.T) {
	for _, options := range []E2EOptions{
		{},
		{InPlace: true},
		{CLIRepo: "opencenter-cloud/openCenter-cli"},
		{Nightly: "kind", RealEnvironment: "e2e-real-provider"},
	} {
		rendered := string(Workflow(Options{Kind: KindE2E, E2E: options}))
		// From `jobs:` onward. The header comment shows the command too, and
		// counting that made this fail on the comment rather than on the jobs.
		_, jobs, found := strings.Cut(rendered, "\njobs:\n")
		if !found {
			t.Fatal("the workflow declares no jobs")
		}
		runs := strings.Count(jobs, "e2e run \\")
		channels := strings.Count(jobs, "--execution-channel github-actions")
		if runs == 0 {
			t.Error("no job runs the lifecycle at all")
		}
		if runs != channels {
			t.Errorf("%d run invocation(s) but %d declare the channel", runs, channels)
		}
	}
}
