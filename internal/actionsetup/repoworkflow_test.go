package actionsetup

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// The repository's own workflow, asserted the way action.yml already was.
//
// action.yml had tests and stayed correct. .github/workflows/ had none and
// drifted: it lost --continue-on-blocking-failure, never gained the lifecycle
// mode, hardcoded a third-party CLI repository the action deliberately refuses
// to default, and carried a required gitops_preview input that nothing read.
//
// Every test here is a generalisation of one of those, so the class cannot come
// back rather than only that instance of it.

const repoWorkflow = "opencenter-test-bench.yml"

type workflowFile struct {
	On struct {
		WorkflowDispatch struct {
			Inputs map[string]struct {
				Default any    `yaml:"default"`
				Type    string `yaml:"type"`
			} `yaml:"inputs"`
		} `yaml:"workflow_dispatch"`
	} `yaml:"on"`
	Concurrency struct {
		Group            string `yaml:"group"`
		CancelInProgress string `yaml:"cancel-in-progress"`
	} `yaml:"concurrency"`
	Jobs map[string]struct {
		Steps []struct {
			Uses string         `yaml:"uses"`
			With map[string]any `yaml:"with"`
		} `yaml:"steps"`
	} `yaml:"jobs"`
}

func readRepoWorkflow(t *testing.T) (string, workflowFile) {
	t.Helper()
	path := filepath.Join(repoRoot(t), ".github", "workflows", repoWorkflow)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Skipf("no %s: %v", repoWorkflow, err)
	}
	var parsed workflowFile
	if err := yaml.Unmarshal(raw, &parsed); err != nil {
		t.Fatalf("%s does not parse: %v", repoWorkflow, err)
	}
	return string(raw), parsed
}

// actionInputs is what action.yml actually declares.
func actionInputs(t *testing.T) map[string]bool {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(repoRoot(t), "action.yml"))
	if err != nil {
		t.Skipf("no action.yml: %v", err)
	}
	var action struct {
		Inputs map[string]any `yaml:"inputs"`
	}
	if err := yaml.Unmarshal(raw, &action); err != nil {
		t.Fatalf("action.yml does not parse: %v", err)
	}
	out := make(map[string]bool, len(action.Inputs))
	for name := range action.Inputs {
		out[name] = true
	}
	return out
}

// The whole point of the rewrite: the workflow runs the artifact this
// repository publishes rather than a copy of it.
func TestTheRepoWorkflowCallsTheLocalAction(t *testing.T) {
	_, parsed := readRepoWorkflow(t)

	calls := 0
	for _, job := range parsed.Jobs {
		for _, step := range job.Steps {
			if strings.TrimSpace(step.Uses) == "./" {
				calls++
			}
		}
	}
	if calls == 0 {
		t.Fatal("no job uses the local action (`uses: ./`), so this workflow is a " +
			"second implementation of action.yml again — which is how it drifted " +
			"the first time")
	}
}

// The drift that mattered most: the workflow ran the bench itself, with
// different flags from the action.
func TestTheRepoWorkflowDoesNotReimplementTheBench(t *testing.T) {
	raw, _ := readRepoWorkflow(t)

	for _, duplicated := range []string{
		"bench run full",
		"bench gitops update",
		"bench gitops preview",
		"docker build",
		"go build -o bin/bench",
	} {
		if strings.Contains(raw, duplicated) {
			t.Errorf("%s runs %q itself; action.yml already does, and two "+
				"implementations of one pipeline is how the flags drifted apart",
				repoWorkflow, duplicated)
		}
	}
}

// Every `with:` key handed to the action has to be an input the action
// declares. GitHub silently ignores the rest, which is exactly how a setting
// can be filled in, reported in a summary, and never acted upon.
func TestEveryInputPassedToTheActionExists(t *testing.T) {
	_, parsed := readRepoWorkflow(t)
	declared := actionInputs(t)

	for jobName, job := range parsed.Jobs {
		for _, step := range job.Steps {
			if strings.TrimSpace(step.Uses) != "./" {
				continue
			}
			for key := range step.With {
				if !declared[key] {
					t.Errorf("job %q passes %q to the local action, which declares no "+
						"such input — it will be silently dropped", jobName, key)
				}
			}
		}
	}
}

// And the other direction: every dispatch input the form offers has to be
// referenced somewhere. An input nothing reads is a question asked of an
// operator whose answer is thrown away, which is what gitops_preview was.
func TestEveryDispatchInputIsUsed(t *testing.T) {
	raw, parsed := readRepoWorkflow(t)

	// The declarations themselves mention each name once; a real use is a
	// second mention, through the inputs context.
	for name := range parsed.On.WorkflowDispatch.Inputs {
		if !strings.Contains(raw, "inputs."+name) {
			t.Errorf("workflow_dispatch declares %q and nothing reads inputs.%s — "+
				"an operator can set it and it will change nothing", name, name)
		}
	}
}

// The input that was removed, asserted by name so it cannot come back without
// somebody deciding to.
func TestThereIsNoSeparatePreviewToggle(t *testing.T) {
	raw, parsed := readRepoWorkflow(t)

	if _, exists := parsed.On.WorkflowDispatch.Inputs["gitops_preview"]; exists {
		t.Error("gitops_preview is back. Preview is the absence of publish; a second " +
			"control for one decision can be set to disagree with the first, and the " +
			"form then reports something the run did not do")
	}
	// A comment explaining why it went is welcome; a live reference is not.
	if strings.Contains(raw, "inputs.gitops_preview") {
		t.Error("the workflow still reads inputs.gitops_preview")
	}
}

// A concrete default here silently tests somebody else's code and reports a
// green tick about it. action.yml states this rule; the workflow used to break
// it.
func TestTheCLIRepositoryDefaultsToThisRepository(t *testing.T) {
	_, parsed := readRepoWorkflow(t)

	input, declared := parsed.On.WorkflowDispatch.Inputs["opencenter_cli_repository"]
	if !declared {
		t.Skip("this workflow does not offer a CLI repository input")
	}
	if text, ok := input.Default.(string); !ok || strings.TrimSpace(text) != "" {
		t.Errorf("opencenter_cli_repository defaults to %q; a concrete default means a "+
			"run with no inputs tests a repository nobody named and reports a verdict "+
			"about it. Blank means the calling repository.", input.Default)
	}
}

// A manual run can push an image and open a pull request. Cancelling it part
// way through can leave the first without the second.
func TestADispatchRunIsNeverCancelled(t *testing.T) {
	_, parsed := readRepoWorkflow(t)

	group := parsed.Concurrency.Group
	cancel := parsed.Concurrency.CancelInProgress
	if group == "" && cancel == "" {
		t.Skip("this workflow declares no concurrency group")
	}

	// Either the group separates dispatch runs from everything else, or
	// cancellation is switched off for them. Both are correct; neither being
	// present is not.
	groupIsolates := strings.Contains(group, "workflow_dispatch") &&
		strings.Contains(group, "run_id")
	cancelExcludes := strings.Contains(cancel, "workflow_dispatch")

	if !groupIsolates && !cancelExcludes {
		t.Errorf("a workflow_dispatch run shares its concurrency group with pushes "+
			"(group %q, cancel-in-progress %q), so a push to the same ref can cancel a "+
			"publishing run between the image push and the pull request", group, cancel)
	}
}

// The lifecycle half of the bench had no CI in this repository at all: every
// fix in action.yml's mise / OpenTofu / flux block was only ever exercised by
// somebody else calling the action.
func TestTheLifecycleBenchRunsInThisRepository(t *testing.T) {
	_, parsed := readRepoWorkflow(t)

	for _, job := range parsed.Jobs {
		for _, step := range job.Steps {
			if strings.TrimSpace(step.Uses) != "./" {
				continue
			}
			if mode, ok := step.With["mode"].(string); ok && strings.Contains(mode, "lifecycle") {
				return
			}
		}
	}
	t.Error("no job runs the action with mode: lifecycle, so cmd/opencenter-e2e and " +
		"internal/e2e are never exercised by this repository's own CI")
}
