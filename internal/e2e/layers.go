package e2e

import (
	"github.com/opencenter-cloud/opencli-testbench/internal/layer"
	"github.com/opencenter-cloud/opencli-testbench/internal/verdict"
)

// Which layer each phase reports on.
//
// Derived from the phase rather than written on each finding, for the same
// reason Reproduce is filled in by the engine: twenty-one phase bodies each
// remembering to set a field is twenty-one chances to forget, and the one that
// forgets is the one somebody needed. A phase body may still override it — a
// deploy that fails because the CLI produced an invalid manifest is a CLI
// failure discovered at the provider layer — but it never has to.
var phaseLayers = map[ID]layer.Layer{
	// The harness getting ready. None of this is a verdict on the product.
	PhasePlan:          layer.Bench,
	PhaseWorkspace:     layer.Bench,
	PhasePrerequisites: layer.Bench,
	PhaseDiagnostics:   layer.Bench,
	PhaseReport:        layer.Bench,

	// The binary as a program: does it build, does it know its own version,
	// does it parse and generate. Nothing has been deployed yet, so nothing
	// here can be blamed on infrastructure.
	PhaseBuild:             layer.CLI,
	PhaseVerifyBinary:      layer.CLI,
	PhaseConfigure:         layer.CLI,
	PhaseValidateConfig:    layer.CLI,
	PhaseRenderPreview:     layer.CLI,
	PhaseGenerate:          layer.CLI,
	PhaseValidateArtifacts: layer.CLI,

	// Infrastructure. Doctor is here rather than under CLI because it is the
	// first phase that actually talks to the provider: a doctor failure is
	// almost always credentials, quota or reachability, and filing those as CLI
	// defects is how a provider outage gets raised as a product bug.
	PhaseDoctor:         layer.Provider,
	PhaseDeploy:         layer.Provider,
	PhaseInfrastructure: layer.Provider,
	// Destroy and its proof are the provider layer too. "The CLI could not
	// remove what it built" is a statement about infrastructure, and it is the
	// failure that costs money.
	PhaseDestroy:       layer.Provider,
	PhaseVerifyCleanup: layer.Provider,

	// The cluster, and then what openCenter puts on it.
	PhaseKubernetes:   layer.Kubernetes,
	PhasePlatform:     layer.Platform,
	PhaseSmoke:        layer.Platform,
	PhaseFailureTests: layer.Platform,
}

// LayerOf reports which layer a phase belongs to.
//
// Unknown phases are the harness's problem, not the product's: an unmapped
// phase is a bench defect, and defaulting it to anything that blames openCenter
// would turn our own omission into somebody else's bug report.
func LayerOf(id ID) layer.Layer {
	if known, ok := phaseLayers[id]; ok {
		return known
	}
	return layer.Bench
}

// LayerResult is one row of the layered board.
type LayerResult struct {
	Layer layer.Layer `json:"layer"`
	// Verdict is the layer's own outcome, decided only by the phases that
	// belong to it.
	Verdict Verdict `json:"verdict"`
	// Ran is false when no phase at this layer executed. That is not a pass:
	// see VerdictNotRun.
	Ran      bool `json:"ran"`
	Passed   int  `json:"passed"`
	Failed   int  `json:"failed"`
	Warned   int  `json:"warned"`
	Blocked  int  `json:"blocked"`
	Skipped  int  `json:"skipped"`
	Findings int  `json:"findings"`
}

// VerdictNotRun is a layer nothing exercised.
//
// Its own value, never an empty cell and never a pass. A board that shows
// Provider blank next to Kubernetes PASS reads as "the provider was fine"; what
// actually happened is that nobody asked. This is the same rule the run-level
// gate already applies to SIMULATED, for the same reason.
const VerdictNotRun = verdict.NotRun

// Layers scores each layer separately.
//
// This is the change the whole split exists for. "The VMware run failed" is not
// an answer anybody can act on; "VMware built the machines and the cluster on
// top of them never came up" sends one person to one place.
func (r *Run) Layers() []LayerResult {
	index := map[layer.Layer]*LayerResult{}
	for _, l := range layer.Order {
		index[l] = &LayerResult{Layer: l, Verdict: VerdictNotRun}
	}

	for _, phase := range r.Phases {
		row := index[LayerOf(phase.ID)]
		row.Findings += len(phase.Findings)
		switch phase.State {
		case StatePassed:
			row.Ran, row.Passed = true, row.Passed+1
		case StateFailed:
			row.Ran, row.Failed = true, row.Failed+1
		case StateWarning:
			row.Ran, row.Warned = true, row.Warned+1
		case StateBlocked:
			row.Blocked++
		case StateSkipped:
			row.Skipped++
		}
	}

	out := make([]LayerResult, 0, len(layer.Order))
	for _, l := range layer.Order {
		row := index[l]
		row.Verdict = layerVerdict(*row, r.Simulated)
		out = append(out, *row)
	}
	return out
}

// layerVerdict applies the same precedence the run-level gate uses, so a layer
// and the run cannot disagree about what a failure means.
func layerVerdict(row LayerResult, simulated bool) Verdict {
	switch {
	case !row.Ran && row.Blocked == 0 && row.Skipped == 0:
		return VerdictNotRun
	case simulated:
		return VerdictSimulated
	case row.Failed > 0:
		return VerdictFail
	case !row.Ran:
		// Only blocked or skipped phases. Nothing was proven either way, and
		// calling that a pass ships an untested layer.
		return VerdictInconclusive
	case row.Blocked > 0:
		return VerdictInconclusive
	case row.Warned > 0:
		return VerdictWarning
	}
	return VerdictPass
}
