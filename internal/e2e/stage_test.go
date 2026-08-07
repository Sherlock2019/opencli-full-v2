package e2e

import (
	"math"
	"strconv"
	"strings"
	"testing"
)

// The rail is generated from Stages, so a phase missing from it is a phase that
// silently disappears from the console. This is the only place that can catch
// it, because nothing else reads both lists.
func TestEveryPhaseHasExactlyOneStage(t *testing.T) {
	if err := CheckStages(); err != nil {
		t.Fatal(err)
	}
}

func TestStagesAreNumberedInOrder(t *testing.T) {
	for index, stage := range Stages {
		if stage.Number != index+1 {
			t.Errorf("stage %s is numbered %d but sits at position %d",
				stage.ID, stage.Number, index+1)
		}
	}
}

// A stage whose phases run out of lifecycle order would draw a rail that says
// the work happens in an order it does not.
func TestStagesFollowLifecycleOrder(t *testing.T) {
	position := map[ID]int{}
	for index, phase := range Order {
		position[phase.ID] = index
	}
	previous := -1
	for _, stage := range Stages {
		for _, member := range stage.Phases {
			at := position[member]
			if at <= previous {
				t.Errorf("%s comes after %s in the rail but before it in the lifecycle",
					member, Order[previous].ID)
			}
			previous = at
		}
	}
}

// Orange means "the lifecycle added this". A stage that already exists in the
// console's rail must not be repainted — that would say the lifecycle replaced
// it, when the lifecycle joined it — and a new one must be orange, or the
// single rail gives the reader no way to tell what changed.
func TestOnlyTheNewStagesAreColoured(t *testing.T) {
	for _, stage := range Stages {
		if !stage.New {
			if stage.Fill != "" || stage.OnFill != "" {
				t.Errorf("%s already exists in the rail but carries a colour (%s on %s)",
					stage.ID, stage.OnFill, stage.Fill)
			}
			continue
		}
		if stage.Fill == "" {
			t.Errorf("%s is new and has no colour, so nothing marks it out", stage.ID)
			continue
		}
		r, g, b := parseHex(t, stage.Fill)
		if !(r > g && g > b) {
			t.Errorf("%s is %s, which is not an orange (want red > green > blue)",
				stage.ID, stage.Fill)
		}
	}
}

// Dark ink, not light: #FFF4E6 on these mid oranges measures 2.79:1, well under
// the floor. This is the check that stops somebody "tidying" the two onto one
// value.
func TestTheNewStagesMeetTheContrastFloor(t *testing.T) {
	const floor = 4.5
	for _, stage := range NewStages() {
		got := contrastRatio(t, stage.Fill, stage.OnFill)
		if got < floor {
			t.Errorf("%s: %s on %s is %.2f:1, under the %.1f:1 floor",
				stage.ID, stage.OnFill, stage.Fill, got, floor)
		}
	}
}

// Exactly the two stages the command table has no answer for at all, and each
// has to say where it goes or the page cannot place it in the one rail.
func TestOnlyBuildAndHealthAreMarkedNew(t *testing.T) {
	want := map[string]bool{"build": true, "health": true}
	for _, stage := range Stages {
		if stage.New != want[stage.ID] {
			t.Errorf("%s has New=%v, want %v", stage.ID, stage.New, want[stage.ID])
		}
		if stage.New && stage.After == "" {
			t.Errorf("%s is new but does not say which stage it follows", stage.ID)
		}
		if !stage.New && stage.After != "" {
			t.Errorf("%s already has a place in the rail; After is meaningless", stage.ID)
		}
	}
	if len(NewStages()) != 2 {
		t.Fatalf("NewStages returned %d stages, want 2", len(NewStages()))
	}
}

// A new stage must follow one that exists, or the page has nowhere to put it.
func TestEachNewStageFollowsARealOne(t *testing.T) {
	known := map[string]bool{}
	for _, stage := range Stages {
		known[stage.ID] = true
	}
	for _, stage := range NewStages() {
		if !known[stage.After] {
			t.Errorf("%s says it follows %q, which is not a stage", stage.ID, stage.After)
		}
	}
}

// One rail means no duplicated names. This is the check that would have caught
// the two-rail version.
func TestNoStageNameAppearsTwice(t *testing.T) {
	seen := map[string]bool{}
	for _, stage := range Stages {
		if seen[stage.ID] {
			t.Errorf("%s appears twice, so the rail would show it twice", stage.ID)
		}
		seen[stage.ID] = true
	}
}

func parseHex(t *testing.T, value string) (float64, float64, float64) {
	t.Helper()
	value = strings.TrimPrefix(value, "#")
	if len(value) != 6 {
		t.Fatalf("%q is not a six-digit hex colour", value)
	}
	channel := func(at int) float64 {
		number, err := strconv.ParseUint(value[at:at+2], 16, 8)
		if err != nil {
			t.Fatalf("%q is not a hex colour: %v", value, err)
		}
		return float64(number)
	}
	return channel(0), channel(2), channel(4)
}

// luminance is WCAG relative luminance.
func luminance(t *testing.T, colour string) float64 {
	t.Helper()
	r, g, b := parseHex(t, colour)
	linear := func(channel float64) float64 {
		channel /= 255
		if channel <= 0.04045 {
			return channel / 12.92
		}
		return math.Pow((channel+0.055)/1.055, 2.4)
	}
	return 0.2126*linear(r) + 0.7152*linear(g) + 0.0722*linear(b)
}

func contrastRatio(t *testing.T, one, other string) float64 {
	t.Helper()
	first, second := luminance(t, one), luminance(t, other)
	if second > first {
		first, second = second, first
	}
	return (first + 0.05) / (second + 0.05)
}

func TestStageOfFindsAKnownPhase(t *testing.T) {
	stage, ok := StageOf(PhaseDeploy)
	if !ok || stage.ID != "deploy" {
		t.Fatalf("deploy is in stage %q (found: %v), want deploy", stage.ID, ok)
	}
	if _, ok := StageOf(ID("no-such-phase")); ok {
		t.Fatal("an unknown phase was placed in a stage")
	}
}
