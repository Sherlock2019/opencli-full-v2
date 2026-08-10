// Package verdict is the one vocabulary for "how did it go".
//
// It was previously spelled out inside internal/e2e. That was fine while the
// lifecycle was the only thing with an opinion; it stopped being fine the
// moment the platform suite, the layered board and the release gate each needed
// to say PASS or FAIL. Three private copies of five constants is three chances
// to disagree about what INCONCLUSIVE means, and the disagreement surfaces as a
// release board whose rows contradict the runs they summarise.
package verdict

// Verdict is a gate outcome.
type Verdict string

const (
	Pass    Verdict = "PASS"
	Warning Verdict = "WARNING"
	Fail    Verdict = "FAIL"

	// Inconclusive is a real outcome and not a synonym for failure. A run that
	// could not reach the provider has not tested the product; reporting that
	// as a pass ships an untested build, and reporting it as a failure blocks a
	// good one on somebody else's outage.
	Inconclusive Verdict = "INCONCLUSIVE"

	// Simulated is its own outcome, never a PASS with a footnote. A footnote is
	// what a dashboard truncates, a script ignores and a screenshot crops out.
	Simulated Verdict = "SIMULATED"

	// NotRun is a thing nobody asked. Its own value, never an empty cell and
	// never a pass: a board showing Provider blank beside Kubernetes PASS reads
	// as "the provider was fine", when what happened is that nothing tried.
	//
	// This is the same rule Simulated already follows, applied to absence
	// instead of pretence.
	NotRun Verdict = "NOT RUN"
)

// Blocking reports whether this verdict should stop a release.
//
// Inconclusive does not block on its own — it means "we did not find out", and
// the gate decides separately whether an untested layer is acceptable for the
// release in hand. Simulated does block, because a simulated run is evidence
// about the bench rather than about the product.
func (v Verdict) Blocking() bool {
	return v == Fail || v == Simulated
}

// Rank orders verdicts worst-first, so the worst of a set can be taken without
// each caller writing its own precedence — which is how two boards start
// disagreeing about whether WARNING beats INCONCLUSIVE.
func (v Verdict) Rank() int {
	switch v {
	case Fail:
		return 5
	case Simulated:
		return 4
	case Inconclusive:
		return 3
	case Warning:
		return 2
	case NotRun:
		return 1
	}
	return 0
}

// Worst returns the most serious verdict given, or NotRun when given none.
func Worst(verdicts ...Verdict) Verdict {
	worst := NotRun
	for _, candidate := range verdicts {
		if candidate.Rank() > worst.Rank() {
			worst = candidate
		}
	}
	return worst
}

// Icon is the marker the boards use. Text, not colour: a summary is read in a
// terminal, in an email digest and by somebody who cannot distinguish red from
// green, and all three deserve the same information.
func (v Verdict) Icon() string {
	switch v {
	case Pass:
		return "✅"
	case Warning:
		return "⚠️"
	case Fail:
		return "❌"
	case Inconclusive:
		return "❔"
	case Simulated:
		return "🎭"
	case NotRun:
		return "⚪"
	}
	return "•"
}
