package e2e

import (
	"testing"

	"github.com/opencenter-cloud/opencli-testbench/internal/layer"
	"github.com/opencenter-cloud/opencli-testbench/internal/verdict"
)

// Every phase has a layer, asserted rather than assumed.
//
// The same shape as stage_test.go's rule that every phase has exactly one rail
// stage, and for the same reason: a phase added later with no layer would fall
// through to Test Bench, and a product failure filed against the harness is a
// failure nobody acts on.
func TestEveryPhaseHasADeliberateLayer(t *testing.T) {
	for _, phase := range Order {
		assigned, ok := phaseLayers[phase.ID]
		if !ok {
			t.Errorf("phase %q has no layer. Add it to phaseLayers — left out, its "+
				"findings are filed against the Test Bench and nobody acts on them",
				phase.ID)
			continue
		}
		if !assigned.Valid() {
			t.Errorf("phase %q is mapped to %q, which is not a layer", phase.ID, assigned)
		}
	}
}

func TestLayerOfDefaultsToBenchForUnknownPhases(t *testing.T) {
	if got := LayerOf(ID("no-such-phase")); got != layer.Bench {
		t.Errorf("LayerOf(unknown) = %s, want %s — an unmapped phase is our omission, "+
			"and defaulting it to a layer that blames openCenter turns that omission "+
			"into somebody else's bug report", got, layer.Bench)
	}
}

// The deploy/health split is the point of the whole exercise, so it gets its own
// assertion: these two must never share a layer.
func TestDeployAndHealthAreScoredSeparately(t *testing.T) {
	if LayerOf(PhaseDeploy) == LayerOf(PhaseKubernetes) {
		t.Fatal("deploy and kubernetes-health share a layer, so a provider that built " +
			"the machines cannot be distinguished from a cluster that came up broken " +
			"— which is the entire reason layers exist")
	}
	if LayerOf(PhaseDeploy) != layer.Provider {
		t.Errorf("deploy = %s, want Provider", LayerOf(PhaseDeploy))
	}
	if LayerOf(PhaseKubernetes) != layer.Kubernetes {
		t.Errorf("kubernetes-health = %s, want Kubernetes", LayerOf(PhaseKubernetes))
	}
}

func runWith(states map[ID]State) *Run {
	run := &Run{}
	for _, phase := range Order {
		state, ok := states[phase.ID]
		if !ok {
			state = StateNotStarted
		}
		run.Phases = append(run.Phases, PhaseResult{
			ID: phase.ID, Number: phase.Number, Title: phase.Title, State: state,
		})
	}
	return run
}

func layerRow(t *testing.T, run *Run, want layer.Layer) LayerResult {
	t.Helper()
	for _, row := range run.Layers() {
		if row.Layer == want {
			return row
		}
	}
	t.Fatalf("no row for layer %s", want)
	return LayerResult{}
}

// The headline case: the provider did its job and the cluster did not.
func TestProviderPassesWhileKubernetesFails(t *testing.T) {
	run := runWith(map[ID]State{
		PhaseDeploy:         StatePassed,
		PhaseInfrastructure: StatePassed,
		PhaseKubernetes:     StateFailed,
	})

	if got := layerRow(t, run, layer.Provider).Verdict; got != verdict.Pass {
		t.Errorf("Provider = %s, want PASS", got)
	}
	if got := layerRow(t, run, layer.Kubernetes).Verdict; got != verdict.Fail {
		t.Errorf("Kubernetes = %s, want FAIL", got)
	}
}

// A layer nothing touched is NOT RUN. Never PASS, never blank.
func TestUnexercisedLayersAreNotRun(t *testing.T) {
	run := runWith(map[ID]State{PhaseBuild: StatePassed})

	if got := layerRow(t, run, layer.Provider).Verdict; got != verdict.NotRun {
		t.Errorf("Provider = %s, want NOT RUN. A blank row beside a green one reads "+
			"as 'that part was fine', which is how a release ships untested", got)
	}
	if got := layerRow(t, run, layer.CLI).Verdict; got != verdict.Pass {
		t.Errorf("CLI = %s, want PASS", got)
	}
}

// Blocked is not passed. Nothing was proven either way.
func TestBlockedLayerIsInconclusiveNotPass(t *testing.T) {
	run := runWith(map[ID]State{PhaseKubernetes: StateBlocked})
	if got := layerRow(t, run, layer.Kubernetes).Verdict; got != verdict.Inconclusive {
		t.Errorf("a blocked layer reported %s, want INCONCLUSIVE", got)
	}
}

func TestSimulatedRunCannotShowAPassingLayer(t *testing.T) {
	run := runWith(map[ID]State{
		PhaseDeploy:     StatePassed,
		PhaseKubernetes: StatePassed,
	})
	run.Simulated = true

	for _, row := range run.Layers() {
		if row.Verdict == verdict.Pass {
			t.Errorf("layer %s reported PASS on a simulated run; a simulated result "+
				"must never be readable as a real one", row.Layer)
		}
	}
}

func TestEveryLayerAppearsExactlyOnce(t *testing.T) {
	rows := runWith(nil).Layers()
	if len(rows) != len(layer.Order) {
		t.Fatalf("got %d rows for %d layers", len(rows), len(layer.Order))
	}
	seen := map[layer.Layer]int{}
	for _, row := range rows {
		seen[row.Layer]++
	}
	for _, l := range layer.Order {
		if seen[l] != 1 {
			t.Errorf("layer %s appears %d times, want once", l, seen[l])
		}
	}
}

// A finding that arrives without a layer gets one from its phase. The engine
// fills this in, so the property worth asserting is that the map it consults
// answers for the phases that actually produce findings.
func TestFindingsLayerFollowsThePhase(t *testing.T) {
	for _, id := range []ID{PhaseDeploy, PhaseKubernetes, PhasePlatform, PhaseSmoke} {
		if got := LayerOf(id); !got.Valid() || got == layer.Bench {
			t.Errorf("phase %q maps to %q; a phase that produces product findings "+
				"must not be filed against the Test Bench", id, got)
		}
	}
}
