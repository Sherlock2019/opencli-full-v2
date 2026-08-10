package platform

import (
	"fmt"
	"strings"

	"github.com/opencenter-cloud/opencli-testbench/internal/ghsummary"
	"github.com/opencenter-cloud/opencli-testbench/internal/layer"
	"github.com/opencenter-cloud/opencli-testbench/internal/verdict"
)

// What the reader sees.
//
// Three renderings of one report, and none of them is allowed to know something
// the others do not: the terminal board, the GitHub job summary, and the
// annotations that land on the pull request. A summary that disagrees with the
// log is worse than no summary, because people believe the shorter one.

// Verdict is the report's outcome, and the reason for it.
func (r *Report) Verdict() (verdict.Verdict, string) {
	var failed, blocked, warned, passed int
	for _, check := range r.Checks {
		switch check.State {
		case StateFail:
			failed++
		case StateBlock:
			blocked++
		case StateWarn:
			warned++
		case StatePass:
			passed++
		}
	}
	switch {
	case failed > 0:
		return verdict.Fail, fmt.Sprintf("%d check(s) failed", failed)
	case passed == 0 && blocked > 0:
		return verdict.Inconclusive,
			fmt.Sprintf("nothing could be checked: %d blocked", blocked)
	case passed == 0:
		return verdict.NotRun, "no check ran"
	case blocked > 0:
		return verdict.Inconclusive,
			fmt.Sprintf("%d passed, but %d could not be asked", passed, blocked)
	case warned > 0:
		return verdict.Warning, fmt.Sprintf("%d passed, %d warned", passed, warned)
	}
	return verdict.Pass, fmt.Sprintf("all %d checks passed", passed)
}

// LayerVerdict scores one layer on its own. This is the number the whole split
// exists to produce: Provider PASS beside Kubernetes FAIL is an answer; one
// blended FAIL is a question.
func (r *Report) LayerVerdict(l layer.Layer) verdict.Verdict {
	state, seen := r.LayerState(l)
	if !seen {
		return verdict.NotRun
	}
	switch state {
	case StateFail:
		return verdict.Fail
	case StateBlock:
		return verdict.Inconclusive
	case StateWarn:
		return verdict.Warning
	case StateSkip:
		return verdict.NotRun
	}
	return verdict.Pass
}

// Text is the terminal board.
func (r *Report) Text() string {
	out := &strings.Builder{}
	overall, reason := r.Verdict()

	fmt.Fprintf(out, "\n  Platform E2E — %s\n", r.Environment)
	fmt.Fprintf(out, "  %s\n\n", strings.Repeat("─", 56))
	for _, l := range []layer.Layer{layer.Kubernetes, layer.Platform} {
		if _, seen := r.LayerState(l); !seen {
			continue
		}
		fmt.Fprintf(out, "  %-12s %s %s\n", l, r.LayerVerdict(l).Icon(), r.LayerVerdict(l))
	}
	fmt.Fprintf(out, "\n")

	for _, check := range r.Checks {
		marker := map[State]string{
			StatePass: "pass", StateFail: "FAIL", StateWarn: "warn",
			StateSkip: "skip", StateBlock: "block",
		}[check.State]
		fmt.Fprintf(out, "  %-5s %-11s %s\n", marker, check.Layer, check.Name)
		if check.State == StateFail {
			fmt.Fprintf(out, "        expected: %s\n", check.Expected)
			fmt.Fprintf(out, "        actual:   %s\n", check.Actual)
			if check.Remediation != "" {
				fmt.Fprintf(out, "        try:      %s\n", check.Remediation)
			}
		}
	}
	fmt.Fprintf(out, "\n  %s %s — %s\n\n", overall.Icon(), overall, reason)
	return out.String()
}

// Summary writes the board to the GitHub job summary and raises an annotation
// per failure.
//
// The layer table first and the failures second, because the first question is
// "which part broke" and the second is "what exactly". A reader who only sees
// the top of the page still learns the thing that decides who picks this up.
func (r *Report) Summary(w *ghsummary.Writer) {
	overall, reason := r.Verdict()

	w.Printf("## %s Platform E2E — %s", overall.Icon(), r.Environment)
	w.Printf("")
	w.Printf("**%s** — %s", overall, reason)
	w.Printf("")

	var rows [][]string
	for _, l := range layer.Order {
		if _, seen := r.LayerState(l); !seen {
			continue
		}
		v := r.LayerVerdict(l)
		rows = append(rows, []string{string(l), v.Icon() + " " + string(v), countOf(r, l)})
	}
	w.Table([]string{"Layer", "Verdict", "Checks"}, rows)

	failures := r.Failed()
	if len(failures) == 0 {
		return
	}
	w.Printf("### Failures")
	w.Printf("")
	var failRows [][]string
	for _, check := range failures {
		failRows = append(failRows, []string{
			string(check.Layer), check.Name, check.Expected, check.Actual, check.Remediation,
		})
	}
	w.Table([]string{"Layer", "Check", "Expected", "Actual", "Try"}, failRows)

	// Annotations last, so the summary is already written if the process is
	// killed between the two. Evidence beats decoration.
	for _, check := range failures {
		ghsummary.Annotate(ghsummary.Annotation{
			Level: ghsummary.LevelError,
			Title: string(check.Layer) + ": " + check.Name,
			Message: fmt.Sprintf("expected %s, got %s. %s",
				check.Expected, check.Actual, check.Remediation),
		})
	}
}

func countOf(r *Report, l layer.Layer) string {
	var passed, total int
	for _, check := range r.Checks {
		if check.Layer != l {
			continue
		}
		total++
		if check.State == StatePass {
			passed++
		}
	}
	return fmt.Sprintf("%d/%d passed", passed, total)
}
