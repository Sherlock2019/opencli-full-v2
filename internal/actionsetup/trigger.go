package actionsetup

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/opencenter-cloud/opencli-testbench/internal/gitopsupdate"
)

// Making a repository's pipeline run, on purpose.
//
// The end-to-end check nothing else performs: push a commit to the configured
// repository and let GitHub run the bench against it. Installing the workflow
// proves the file is there; this proves the file works.
//
// An empty commit. The point is to trigger the pipeline, not to change
// anybody's code — a commit that adds a marker file leaves litter somebody has
// to clean up later, and `git commit --allow-empty` is the honest way to say
// "run CI against this tree".

// TriggerBranch is where the commit lands.
//
// A branch of its own, not the default branch. The installed workflow has no
// `branches:` filter on push, so a branch triggers it exactly as main would —
// and pushing a commit to somebody's main to see whether CI works is a cost
// their history carries forever for a question answered in two minutes.
const TriggerBranch = "automation/test-bench-trigger"

// TriggerResult is what happened.
type TriggerResult struct {
	Status     Status `json:"status"`
	Repository string `json:"repository"`
	Branch     string `json:"branch"`
	Commit     string `json:"commit,omitempty"`
	ActionsURL string `json:"actionsUrl,omitempty"`
	Message    string `json:"message"`
	Steps      []Step `json:"steps,omitempty"`
}

// TriggerSteps are the phases, in order.
var TriggerSteps = []string{
	StepPreflight, StepCheckout, StepBranch, StepCommit, StepPush, StepVerify,
}

func (r *TriggerResult) set(id string, status StepStatus, detail string) {
	for index := range r.Steps {
		if r.Steps[index].ID == id {
			r.Steps[index].Status = status
			r.Steps[index].Detail = detail
			return
		}
	}
}

func (r *TriggerResult) skipRest(detail string) {
	for index := range r.Steps {
		if r.Steps[index].Status == StepPending {
			r.Steps[index].Status = StepSkipped
			r.Steps[index].Detail = detail
		}
	}
}

func (r *TriggerResult) fail(id, reason string) *TriggerResult {
	r.set(id, StepFailed, reason)
	r.skipRest("an earlier step failed")
	r.Status = StatusFailed
	r.Message = reason
	return r
}

// Headline is the one line a console prints above the steps.
func (r *TriggerResult) Headline() string {
	switch r.Status {
	case StatusPushed, StatusPRCreated:
		return "PIPELINE TRIGGERED"
	case StatusBlocked:
		return "TRIGGER — BLOCKED"
	case StatusFailed:
		return "TRIGGER — FAILED"
	}
	return "TRIGGER"
}

// ExitCode maps the result onto a process exit status.
func (r *TriggerResult) ExitCode() int {
	switch r.Status {
	case StatusPushed, StatusPRCreated:
		return ExitOK
	case StatusBlocked:
		return ExitApprovalMissing
	}
	return ExitGitFailed
}

// Trigger pushes an empty commit so the repository's pipeline runs.
func Trigger(ctx context.Context, request Request) *TriggerResult {
	result := &TriggerResult{Status: StatusFailed, Message: "not started"}
	for _, id := range TriggerSteps {
		result.Steps = append(result.Steps, Step{ID: id, Status: StepPending})
	}

	config := request.Config
	if request.Redactor == nil {
		request.Redactor = noRedactor{}
	}
	result.Repository = gitopsupdate.StripCredentials(config.Repository)
	result.Branch = TriggerBranch

	// ---- preflight ----------------------------------------------------------
	if !config.Configured() {
		return result.fail(StepPreflight,
			"no repository to trigger — give the owner/name of the repository whose "+
				"pipeline should run")
	}
	// Both gates, as for any other remote write. A commit is a commit even when
	// it is empty: it lands in somebody's history and starts a job that costs
	// them minutes of CI time.
	if permitted, why := request.Approval.Permits(); !permitted {
		result.set(StepPreflight, StepOK, "")
		result.skipRest("not approved")
		result.Status = StatusBlocked
		result.Message = why
		return result
	}
	result.set(StepPreflight, StepOK,
		fmt.Sprintf("%s → %s", result.Repository, TriggerBranch))

	// ---- checkout -----------------------------------------------------------
	checkout := filepath.Join(request.SandboxRoot, "trigger")
	repo, err := gitopsupdate.Open(ctx, config, request.SandboxRoot, checkout, request.Redactor)
	if err != nil {
		return result.fail(StepCheckout, err.Error())
	}
	result.set(StepCheckout, StepOK, "cloned "+config.BaseBranch)

	// ---- branch -------------------------------------------------------------
	//
	// Reused if it already exists. A trigger branch is scratch space; a new one
	// per run would leave a repository full of them.
	if err := repo.CreateBranch(ctx, TriggerBranch); err != nil {
		return result.fail(StepBranch, err.Error())
	}
	result.set(StepBranch, StepOK, TriggerBranch)

	// ---- commit -------------------------------------------------------------
	//
	// --allow-empty, and its own identity flags rather than the repository's
	// config: the sandbox has no user configured, and a machine with no global
	// git identity would otherwise fail here with a message about
	// user.email that has nothing to do with what was asked.
	stamp := time.Now().UTC().Format(time.RFC3339)
	message := "ci: trigger the openCenter Test Bench (" + stamp + ")\n\n" +
		"An empty commit. Nothing in the tree changed; this exists to make the\n" +
		"pipeline run against the current HEAD.\n"
	if out, err := repo.Git(ctx,
		"-c", "user.name=openCenter Test Bench",
		"-c", "user.email=test-bench@opencenter.local",
		"commit", "--allow-empty", "-m", message); err != nil {
		return result.fail(StepCommit, firstLine(out))
	}
	sha, err := repo.Git(ctx, "rev-parse", "HEAD")
	if err != nil {
		return result.fail(StepCommit, err.Error())
	}
	result.Commit = gitopsupdate.ShortSHA(strings.TrimSpace(sha))
	result.set(StepCommit, StepOK, result.Commit)

	// ---- push ---------------------------------------------------------------
	if err := repo.Push(ctx, TriggerBranch); err != nil {
		return result.fail(StepPush, explainPushFailure(err))
	}
	result.set(StepPush, StepOK, "pushed "+TriggerBranch)

	// ---- verify -------------------------------------------------------------
	if !repo.RemoteHasBranch(ctx, TriggerBranch) {
		return result.fail(StepVerify, "the branch is not on the remote after a successful push")
	}
	result.set(StepVerify, StepOK, "branch is on the remote")

	if slug := gitopsupdate.Slug(config.Repository); slug != "" {
		result.ActionsURL = "https://github.com/" + slug + "/actions"
	}
	result.Status = StatusPushed
	result.Message = fmt.Sprintf(
		"Pushed %s to %s on %s. GitHub should start the pipeline within a few "+
			"seconds — press \"Show run results\" to see what it found.",
		result.Commit, result.Repository, TriggerBranch)
	return result
}

func firstLine(text string) string {
	text = strings.TrimSpace(text)
	if index := strings.IndexByte(text, '\n'); index >= 0 {
		return strings.TrimSpace(text[:index])
	}
	return text
}
