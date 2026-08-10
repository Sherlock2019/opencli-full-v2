package e2e

import (
	"context"
	"fmt"
	"strings"

	"github.com/opencenter-cloud/opencli-testbench/internal/platform"
)

// The lifecycle's side of the platform suite.
//
// Phases 13, 14 and 15 used to hold the assertions themselves. They now hold
// only what is genuinely theirs — the resource registry, the CLI-derived
// service list, and the phase vocabulary — and hand the rest to
// internal/platform, which `platform-e2e` also calls.
//
// One implementation, two callers. A second copy of these assertions would
// disagree with the first exactly when a cluster was broken in an interesting
// way, and nobody would find out until they compared two reports by hand.

// platformRunner adapts Exec to platform.Runner.
type platformRunner struct{ ex *Exec }

func (p platformRunner) Run(ctx context.Context, argv ...string) platform.Command {
	out := p.ex.Command(ctx, p.ex.Run.Root, argv...)
	return platform.Command{
		Argv: out.Argv, ExitCode: out.ExitCode,
		Stdout: out.Stdout, Stderr: out.Stderr, Millis: out.Millis,
	}
}

func (p platformRunner) Write(relative string, content []byte) error {
	return p.ex.Write(relative, content)
}

func (p platformRunner) Logf(format string, args ...any) { p.ex.Log(format, args...) }

// outcomeFrom turns the suite's checks into a phase outcome.
//
// The precedence is the engine's, not a new one: a failure anywhere fails the
// phase, a blocked check with nothing proven is blocked rather than passed, and
// "every check skipped" is skipped rather than a green tick for work nobody did.
func outcomeFrom(ex *Exec, phase ID, checks []platform.Check, passMessage string) Outcome {
	var findings []Finding
	var passed, failed, warned, blocked, skipped int

	for _, check := range checks {
		switch check.State {
		case platform.StatePass:
			passed++
			continue
		case platform.StateWarn:
			warned++
		case platform.StateBlock:
			blocked++
		case platform.StateSkip:
			skipped++
			continue
		case platform.StateFail:
			failed++
		}
		if check.State == platform.StateFail {
			findings = append(findings, findingFrom(ex, phase, check))
		}
	}

	switch {
	case failed > 0:
		return Fail(fmt.Sprintf("%d of %d checks failed", failed, len(checks)), findings...)
	case passed == 0 && blocked > 0:
		return Block(blockReason(checks))
	case passed == 0 && skipped > 0:
		return Skip("nothing here applies to this cluster")
	case warned > 0 || blocked > 0:
		return Warn(fmt.Sprintf("%d passed, %d warned, %d could not be asked",
			passed, warned, blocked))
	case passed == 0:
		return Skip("no checks ran")
	}
	return Pass(passMessage)
}

func blockReason(checks []platform.Check) string {
	for _, check := range checks {
		if check.State == platform.StateBlock && check.Cause != "" {
			return check.Cause
		}
	}
	return "the checks could not be asked"
}

// findingFrom maps a check onto the report's failure row.
//
// Category is the judgement the suite deliberately does not make: it knows what
// broke, not whose fault it is, and the release gate needs the second. The
// mapping is by layer, which is the honest default — a Kubernetes-layer failure
// on a cluster this bench just built is the product's problem until something
// says otherwise.
func findingFrom(ex *Exec, phase ID, check platform.Check) Finding {
	category := CategoryProductDefect
	if check.Layer == "" {
		category = CategoryBenchDefect
	}
	return Finding{
		Phase: phase, Command: check.Command, Environment: ex.Profile.Name,
		Expected: check.Expected, Actual: check.Actual, Cause: check.Cause,
		Category: category, Layer: check.Layer,
		Remediation: check.Remediation, Evidence: check.Evidence,
	}
}

// platformOptions carries what the lifecycle knows and the suite does not.
func platformOptions(ex *Exec, services []string) platform.Options {
	return platform.Options{
		Environment: ex.Profile.Name,
		Services:    services,
		Namespace:   "e2e-smoke",
	}
}

// describeLayers renders the layered board as text, for the console and for the
// run log. The same numbers the JSON report carries, so a screenshot and a
// script cannot disagree.
func (r *Run) describeLayers() string {
	out := &strings.Builder{}
	for _, row := range r.Layers() {
		if row.Verdict == VerdictNotRun {
			fmt.Fprintf(out, "  %-12s %-13s —\n", row.Layer, row.Verdict)
			continue
		}
		fmt.Fprintf(out, "  %-12s %-13s %d passed, %d failed, %d warned, %d blocked\n",
			row.Layer, row.Verdict, row.Passed, row.Failed, row.Warned, row.Blocked)
	}
	return out.String()
}
