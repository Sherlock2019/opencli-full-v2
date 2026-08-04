package experimental

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

// The prerequisites stage: everything that must exist on the machine before
// stage 1 can do anything.
//
// It is built from config/prerequisites.yaml rather than written out again
// here, and that is the whole point. That file already lists every tool with a
// read-only check and an install command, and the preflight panel already runs
// those checks. Re-typing the list into a stage definition would create a
// second copy that drifts the first time somebody adds a tool to one and not
// the other — and the failure mode is silent, because both halves still look
// complete.
//
// So: one file, two views. Add an item to prerequisites.yaml and it appears
// in the preflight panel and as a row in stage 0, with no further work.
//
// Unlike the Kafka stage this one is not experimental. It is not the bench's
// opinion about how to exercise a feature; it is the plain fact that
// `cluster init` cannot run without a binary to run it.

type prerequisiteFile struct {
	Stage  prerequisiteStage   `yaml:"stage"`
	Groups []prerequisiteGroup `yaml:"groups"`
}

// prerequisiteStage is how the stage presents itself. Kept beside the data it
// describes rather than as constants in Go, so the colour and wording are
// changed in the same place as the items.
type prerequisiteStage struct {
	ID       string `yaml:"id"`
	Name     string `yaml:"name"`
	Before   string `yaml:"before"`
	Colour   string `yaml:"colour"`
	OnColour string `yaml:"on_colour"`
	Summary  string `yaml:"summary"`
}

type prerequisiteGroup struct {
	ID    string             `yaml:"id"`
	Name  string             `yaml:"name"`
	Order int                `yaml:"order"`
	Items []prerequisiteItem `yaml:"items"`
}

type prerequisiteItem struct {
	ID        string   `yaml:"id"`
	Name      string   `yaml:"name"`
	Why       string   `yaml:"why"`
	Metaphor  string   `yaml:"metaphor"`
	NeededFor []string `yaml:"needed_for"`
	Check     string   `yaml:"check"`
	Install   string   `yaml:"install"`
	Risk      string   `yaml:"risk"`
}

// Risk levels for an install command.
const (
	RiskSafe = "safe"
	RiskHost = "host"
	RiskRoot = "root"
)

// riskOf decides what an install command would touch.
//
// Derived rather than required, so twenty-two items did not each need
// annotating by hand and a new one is classified correctly the moment it is
// added. The file can still say `risk:` explicitly and that wins.
//
// The sudo test is deliberately crude and errs towards root: mistaking a safe
// command for one needing a password shows a copy block instead of a button,
// which is a small annoyance. The other mistake offers a button that hangs
// waiting for a password nobody can type.
func riskOf(install string) string {
	if install == "" {
		return RiskSafe
	}
	for _, line := range strings.Split(install, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "#") {
			continue
		}
		if strings.Contains(trimmed, "sudo ") || strings.Contains(trimmed, "apt install") ||
			strings.Contains(trimmed, "apt-get install") || strings.Contains(trimmed, "xcode-select") {
			return RiskRoot
		}
	}
	// Everything left writes under the user's own home: mise into ~/.local, a
	// key into ~/.ssh, a profile line into ~/.bashrc. Runnable, but the button
	// says so.
	return RiskHost
}

// LoadPrerequisites builds the stage from config/prerequisites.yaml.
//
// A missing file returns (nil, nil): the console's job is the command table,
// and it still does it without stage 0. A file that exists and cannot be used
// returns an error, and the caller says so.
//
// The distinction is worth the extra return value. The first version of this
// swallowed a parse error and returned nil, and a single unquoted colon in a
// check made the whole stage disappear from the page with nothing anywhere to
// say why — the console started cleanly, reported its usual command count, and
// was simply missing sixteen rows.
func LoadPrerequisites(root string) (*Stage, error) {
	path := filepath.Join(root, "config", "prerequisites.yaml")
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, nil
	}
	var parsed prerequisiteFile
	if err := yaml.Unmarshal(raw, &parsed); err != nil {
		return nil, fmt.Errorf("config/prerequisites.yaml did not parse: %w", err)
	}
	if parsed.Stage.ID == "" {
		// Not an error: the file predates the stage block and is still
		// perfectly good input for the preflight panel.
		return nil, nil
	}
	if len(parsed.Groups) == 0 {
		return nil, fmt.Errorf("config/prerequisites.yaml declares a stage but no groups")
	}

	groups := make([]prerequisiteGroup, len(parsed.Groups))
	copy(groups, parsed.Groups)
	// Grouped in the order the file declares, so the toolchain comes before
	// the cloud credentials — which is also the order somebody setting a
	// machine up would work through them.
	sort.SliceStable(groups, func(i, j int) bool { return groups[i].Order < groups[j].Order })

	stage := &Stage{
		ID:       parsed.Stage.ID,
		Name:     parsed.Stage.Name,
		Before:   parsed.Stage.Before,
		Colour:   parsed.Stage.Colour,
		OnColour: parsed.Stage.OnColour,
		Summary:  parsed.Stage.Summary,
		// Not experimental. The seven lifecycle stages are read out of the
		// binary and this one is not, but it is not a matter of opinion
		// either: without these the binary does not run at all.
		Experimental: false,
	}

	for _, group := range groups {
		for _, item := range group.Items {
			// An item with no check is not something this page can answer,
			// and a row with a Run button that does nothing is worse than no
			// row.
			if item.Check == "" {
				continue
			}
			risk := item.Risk
			if risk == "" {
				risk = riskOf(item.Install)
			}
			stage.Commands = append(stage.Commands, Command{
				ID:    "prereq-" + item.ID,
				Task:  group.Name,
				Short: item.Name,
				// The check, verbatim. Read-only by the contract stated at the
				// top of prerequisites.yaml, which is what makes it safe to
				// put behind a Run button at all.
				Ready:    item.Check,
				Plain:    item.Why,
				Metaphor: item.Metaphor,
				Needs:    item.NeededFor,
				Mutating: false,
				Install:  item.Install,
				Risk:     risk,
				// A shell line, not opencenter arguments. `command -v kubectl`
				// is not a subcommand of anything.
				Shell: true,
			})
		}
	}
	if len(stage.Commands) == 0 {
		return nil, fmt.Errorf(
			"config/prerequisites.yaml has %d group(s) but no item with a check", len(groups))
	}
	return stage, nil
}
