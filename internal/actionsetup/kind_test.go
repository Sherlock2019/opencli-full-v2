package actionsetup

import (
	"strings"
	"testing"

	"github.com/opencenter-cloud/opencli-testbench/internal/e2e"
	"gopkg.in/yaml.v3"
)

// The two kinds must stay two known files. The whole safety argument for "let
// the bench configure my repository" is that the blast radius is one named path
// out of a closed set — not an arbitrary write under .github/workflows.
func TestEachKindHasItsOwnConstantPath(t *testing.T) {
	if KindTestBench.Path() != ".github/workflows/test-bench.yml" {
		t.Fatalf("the command bench path moved to %q; the guard must move with it",
			KindTestBench.Path())
	}
	if KindE2E.Path() != ".github/workflows/opencenter-e2e.yml" {
		t.Fatalf("the lifecycle path moved to %q; the guard must move with it",
			KindE2E.Path())
	}
	if KindTestBench.Path() == KindE2E.Path() {
		t.Fatal("both kinds write the same file, so installing one would destroy the other")
	}
	if KindTestBench.Branch() == KindE2E.Branch() {
		t.Fatal("both kinds use one branch, so installing both would put two unrelated " +
			"files on it")
	}
}

// An empty kind is every caller written before there were two, and all of them
// meant the command bench.
func TestAnEmptyKindIsTheCommandBench(t *testing.T) {
	var unset Kind
	if unset.Path() != KindTestBench.Path() {
		t.Fatalf("an unset kind resolves to %q", unset.Path())
	}
	if !unset.Valid() {
		t.Fatal("an unset kind is refused, which breaks every existing caller")
	}
	if Kind("something-else").Valid() {
		t.Fatal("an unknown kind is accepted; a typo would install the other workflow")
	}
}

func TestTheRenderedLifecycleWorkflowIsValidYAML(t *testing.T) {
	rendered := Workflow(Options{Kind: KindE2E, E2E: E2EOptions{
		CLIRepo: "opencenter-cloud/openCenter-cli", Nightly: "kind",
		RealEnvironment: "e2e-real-provider", TimeoutMinutes: 45,
	}})
	var parsed map[string]any
	if err := yaml.Unmarshal(rendered, &parsed); err != nil {
		t.Fatalf("the workflow is not valid YAML: %v\n\n%s", err, rendered)
	}
	if _, ok := parsed["jobs"]; !ok {
		t.Fatal("the workflow declares no jobs")
	}
}

// The one that matters most. A pull request — which a fork can open — must
// never be able to run a profile that creates infrastructure or spends money.
func TestAPullRequestOnlyRunsProfilesThatCreateNothing(t *testing.T) {
	rendered := string(Workflow(Options{Kind: KindE2E, E2E: E2EOptions{Nightly: "kind"}}))

	// Only the safe job's own matrix. The workflow_dispatch input lists every
	// profile by design — a person choosing one deliberately is the whole point
	// of dispatch — so cutting from the top would test the wrong block and pass
	// for the wrong reason.
	start := strings.Index(rendered, "\n  safe:\n")
	if start < 0 {
		t.Fatal("cannot find the pull-request job")
	}
	safe, _, found := strings.Cut(rendered[start:], "  # The full lifecycle")
	if !found {
		t.Fatal("cannot find where the pull-request job ends")
	}
	for _, profile := range e2e.Profiles {
		if !profile.Deploys && !profile.LiveApproval {
			continue
		}
		if strings.Contains(safe, "- "+profile.Name+"\n") {
			t.Errorf("%s creates infrastructure and is on the pull-request matrix",
				profile.Name)
		}
	}
	// And the safe ones are all actually there, or CI silently tests less than
	// it claims to.
	for _, name := range safeProfiles() {
		if !strings.Contains(safe, "- "+name+"\n") {
			t.Errorf("%s creates nothing but is missing from the pull-request matrix", name)
		}
	}
}

// Without an environment there is no human in the way, so the job is left out
// entirely rather than written and hoped over.
func TestRealProviderJobsNeedAnEnvironment(t *testing.T) {
	without := string(Workflow(Options{Kind: KindE2E}))
	if strings.Contains(without, "real-provider:") {
		t.Fatal("a real-provider job was written with no GitHub Environment behind it")
	}
	if strings.Contains(without, "--approve-live") {
		t.Fatal("--approve-live appears in a workflow with no approval gate")
	}

	with := string(Workflow(Options{Kind: KindE2E,
		E2E: E2EOptions{RealEnvironment: "e2e-real-provider"}}))
	if !strings.Contains(with, "environment: e2e-real-provider") {
		t.Fatal("the environment was not written into the real-provider job")
	}
	if !strings.Contains(with, "--approve-live") {
		t.Fatal("the real-provider job does not pass --approve-live")
	}
	if !strings.Contains(with, "workflow_dispatch'") {
		t.Fatal("the real-provider job is reachable other than by workflow_dispatch")
	}
}

// A run that died mid-deploy is the one that left a cluster behind, so cleanup
// and evidence must not be conditional on success.
func TestCleanupAndEvidenceAlwaysRun(t *testing.T) {
	rendered := string(Workflow(Options{Kind: KindE2E, E2E: E2EOptions{Nightly: "kind"}}))
	cleanup := strings.Index(rendered, "Clean up whatever is left")
	if cleanup < 0 {
		t.Fatal("the nightly job has no cleanup step")
	}
	if !strings.Contains(rendered[cleanup:cleanup+200], "if: always()") {
		t.Error("cleanup is conditional, so a failed run can leave a cluster running")
	}
	if strings.Count(rendered, "if: always()") < 3 {
		t.Error("evidence upload is conditional somewhere; a failed run's evidence is " +
			"the evidence that matters")
	}
}

// No schedule unless one was chosen. A cron that runs a default nobody picked
// is a nightly bill nobody agreed to.
func TestNoNightlyMeansNoCron(t *testing.T) {
	if strings.Contains(string(Workflow(Options{Kind: KindE2E})), "cron:") {
		t.Fatal("a schedule was written with no nightly profile chosen")
	}
	if !strings.Contains(string(Workflow(Options{Kind: KindE2E,
		E2E: E2EOptions{Nightly: "kind"}})), "cron:") {
		t.Fatal("a nightly profile was chosen and no schedule was written")
	}
}

// Secrets go in env:, never argv. An argument is visible in the process table
// and echoed by the step itself.
func TestSecretsNeverReachACommandLine(t *testing.T) {
	rendered := string(Workflow(Options{Kind: KindE2E,
		E2E: E2EOptions{RealEnvironment: "e2e-real-provider"}}))
	for _, line := range strings.Split(rendered, "\n") {
		trimmed := strings.TrimSpace(line)
		if !strings.Contains(trimmed, "secrets.") {
			continue
		}
		if strings.HasPrefix(trimmed, "-") || strings.Contains(trimmed, "--") {
			t.Errorf("a secret appears on a command line: %s", trimmed)
		}
	}
}

// Found on a real run, not by reasoning: `cluster init` writes a working SSH
// private key and an age private key into the cluster's secrets tree, which
// lives under the run directory. Uploading that directory whole publishes both
// as a downloadable artifact, on every commit, to anybody who can read the
// repository.
func TestPrivateKeysAreNeverUploaded(t *testing.T) {
	rendered := string(Workflow(Options{Kind: KindE2E, E2E: E2EOptions{
		Nightly: "kind", RealEnvironment: "e2e-real-provider",
	}}))

	uploads := strings.Count(rendered, "actions/upload-artifact@v4")
	if uploads == 0 {
		t.Fatal("nothing is uploaded, so there is no evidence at all")
	}

	// Every evidence upload — not the JUnit ones, which are a narrow path —
	// must carry the exclusions.
	evidence := strings.Count(rendered, "- name: Upload evidence")
	for _, pattern := range secretPaths {
		if got := strings.Count(rendered, pattern); got < evidence {
			t.Errorf("%q appears %d time(s) but there are %d evidence uploads",
				pattern, got, evidence)
		}
	}

	// And the JUnit upload must stay narrow rather than widening to the run
	// directory, which would reintroduce the same problem by another door.
	if strings.Contains(rendered, "name: "+"e2e-kind-junit-${{ github.run_id }}\n          path: artifacts/\n") {
		t.Error("the JUnit upload takes the whole run directory")
	}
}

// The two workflows must not be confusable by the run listing, or a dashboard
// reports one's green run as the other's.
func TestEachKindListsItsOwnRuns(t *testing.T) {
	if KindTestBench.File() == KindE2E.File() {
		t.Fatal("both kinds list runs of the same workflow file")
	}
}
