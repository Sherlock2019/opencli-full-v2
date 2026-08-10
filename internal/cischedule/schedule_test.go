package cischedule

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The test that makes the nightly configurable at all.
//
// GitHub will not read a cron from a repository variable, a config file or an
// expression — `on: schedule` takes a literal and nothing else. So the whole
// design is "one place a developer edits, and something that fails the build
// when the generated copy falls behind". This is that something. Without it,
// config/ci-schedule.yaml would be a file describing what somebody once
// intended, while the workflow ran at a time nobody remembered choosing.

func repoRoot(t *testing.T) string {
	t.Helper()
	directory, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	for {
		if _, err := os.Stat(filepath.Join(directory, Path)); err == nil {
			return directory
		}
		parent := filepath.Dir(directory)
		if parent == directory {
			t.Fatalf("no %s above the test's working directory", Path)
		}
		directory = parent
	}
}

func TestWorkflowMatchesTheConfiguredSchedule(t *testing.T) {
	root := repoRoot(t)
	schedule, err := Load(root)
	if err != nil {
		t.Fatalf("loading %s: %v", Path, err)
	}

	drift, err := schedule.Drift(filepath.Join(root, WorkflowPath))
	if err != nil {
		t.Fatalf("checking for drift: %v", err)
	}
	if drift != "" {
		t.Errorf("the nightly schedule has drifted.\n  %s\n\n"+
			"  Fix it with: ./bin/bench ci schedule --apply\n"+
			"  Then commit config/ci-schedule.yaml and the workflow together.", drift)
	}
}

// The committed settings have to be ones GitHub will actually honour. A
// malformed cron is not rejected by Actions — the trigger is silently dropped,
// and a nightly that never runs looks exactly like a nightly that keeps passing.
func TestCommittedScheduleIsValid(t *testing.T) {
	schedule, err := Load(repoRoot(t))
	if err != nil {
		t.Fatalf("loading %s: %v", Path, err)
	}
	if err := schedule.Validate(); err != nil {
		t.Errorf("the committed schedule is not valid: %v", err)
	}
}

func TestValidateCron(t *testing.T) {
	good := []string{
		"0 3 * * *", "17 3 * * *", "30 2 * * 1", "0 */6 * * *",
		"0 0,12 * * *", "15 1-5 * * *", "0 3 1 1 *",
	}
	for _, expression := range good {
		if err := ValidateCron(expression); err != nil {
			t.Errorf("ValidateCron(%q) rejected a valid expression: %v", expression, err)
		}
	}

	bad := map[string]string{
		"":              "empty",
		"0 3 * *":       "four fields",
		"0 3 * * * *":   "six fields",
		"60 3 * * *":    "minute out of range",
		"0 24 * * *":    "hour out of range",
		"0 3 * * 7":     "day of week out of range",
		"* * * * *":     "every minute",
		"0 3 * * mon":   "names not accepted",
		"0 3 * * 1-9":   "range end out of bounds",
		"0 3 */0 * *":   "zero step",
		"0 3 * * 1,,2":  "empty list item",
		"nonsense here": "not cron at all",
	}
	for expression, why := range bad {
		if err := ValidateCron(expression); err == nil {
			t.Errorf("ValidateCron(%q) accepted an invalid expression (%s)", expression, why)
		}
	}
}

// Apply has to be idempotent, or every run of `bench ci schedule --apply`
// reports a change and produces a commit that changes nothing.
func TestApplyIsIdempotent(t *testing.T) {
	root := repoRoot(t)
	schedule, err := Load(root)
	if err != nil {
		t.Fatalf("loading: %v", err)
	}

	source := filepath.Join(root, WorkflowPath)
	original, err := os.ReadFile(source)
	if err != nil {
		t.Fatalf("reading the workflow: %v", err)
	}

	copied := filepath.Join(t.TempDir(), "workflow.yml")
	if err := os.WriteFile(copied, original, 0o644); err != nil {
		t.Fatalf("copying the workflow: %v", err)
	}

	changed, err := schedule.Apply(copied)
	if err != nil {
		t.Fatalf("first apply: %v", err)
	}
	if changed {
		t.Errorf("applying the committed schedule to the committed workflow changed it; " +
			"the two are out of step")
	}
	if changed, err = schedule.Apply(copied); err != nil {
		t.Fatalf("second apply: %v", err)
	}
	if changed {
		t.Errorf("Apply is not idempotent: the second run changed the file again")
	}
}

// Changing the time has to change the workflow, and only the parts it owns.
func TestApplyRewritesOnlyWhatItOwns(t *testing.T) {
	root := repoRoot(t)
	schedule, err := Load(root)
	if err != nil {
		t.Fatalf("loading: %v", err)
	}
	original, err := os.ReadFile(filepath.Join(root, WorkflowPath))
	if err != nil {
		t.Fatalf("reading: %v", err)
	}
	copied := filepath.Join(t.TempDir(), "workflow.yml")
	if err := os.WriteFile(copied, original, 0o644); err != nil {
		t.Fatalf("copying: %v", err)
	}

	moved := schedule
	moved.Cron = "45 4 * * 2"
	moved.TimeoutMinutes = schedule.TimeoutMinutes + 5
	if _, err := moved.Apply(copied); err != nil {
		t.Fatalf("apply: %v", err)
	}

	updated, err := os.ReadFile(copied)
	if err != nil {
		t.Fatalf("re-reading: %v", err)
	}
	text := string(updated)
	if !strings.Contains(text, `- cron: "45 4 * * 2"`) {
		t.Errorf("the new cron is not in the workflow")
	}
	if drift, err := moved.Drift(copied); err != nil || drift != "" {
		t.Errorf("after applying, the workflow still disagrees: %v %s", err, drift)
	}

	// The parts it does not own are untouched. The job names and the action
	// call are the whole file's reason to exist; a schedule rewrite that
	// disturbs them is a rewrite nobody will trust enough to run.
	for _, needle := range []string{
		"name: openCenter CLI Test Bench and GitOps Update",
		"uses: ./",
		"Release gate",
		"NOT RUN",
	} {
		if !strings.Contains(text, needle) {
			t.Errorf("Apply removed %q from the workflow", needle)
		}
	}
}

// Disabling has to remove the trigger, not comment it out. A commented-out cron
// and a broken one look identical at a glance.
func TestDisableRemovesTheTrigger(t *testing.T) {
	root := repoRoot(t)
	schedule, err := Load(root)
	if err != nil {
		t.Fatalf("loading: %v", err)
	}
	original, err := os.ReadFile(filepath.Join(root, WorkflowPath))
	if err != nil {
		t.Fatalf("reading: %v", err)
	}
	copied := filepath.Join(t.TempDir(), "workflow.yml")
	if err := os.WriteFile(copied, original, 0o644); err != nil {
		t.Fatalf("copying: %v", err)
	}

	off := schedule
	off.Enabled = false
	if _, err := off.Apply(copied); err != nil {
		t.Fatalf("apply: %v", err)
	}
	cron, present, err := WorkflowCron(copied)
	if err != nil {
		t.Fatalf("reading back: %v", err)
	}
	if present {
		t.Errorf("disabling left a schedule trigger behind: %q", cron)
	}
	// And turning it back on restores it, or "disable" is a one-way door.
	if _, err := schedule.Apply(copied); err != nil {
		t.Fatalf("re-enabling: %v", err)
	}
	if drift, err := schedule.Drift(copied); err != nil || drift != "" {
		t.Errorf("re-enabling did not restore the schedule: %v %s", err, drift)
	}
}
