package workflow

import (
	"fmt"
	"os"
	"sort"
	"strings"
)

// EnvModeVar is where CI and the console put the requested environment.
//
// It travels in the environment rather than on a command line because
// `run full` had no flag for it, and flag parsing is strict — one undefined
// flag costs the whole run. That reasoning was sound; what was missing is a
// reader. The variable was set by .github/workflows/, by action.yml and by the
// console, and nothing between here and openPrimaryLab ever looked at it, so
// the primary lab was "sim" whatever anyone chose.
//
// A knob that reports back a value it did not act on is worse than no knob, so
// this is now read, mapped and validated in one place.
const EnvModeVar = "OPENCLI_ENV_MODE"

// DefaultEnvironment is what a run uses when nothing asks for anything else:
// the simulator, which costs nothing and touches nothing outside the sandbox.
const DefaultEnvironment = "sim"

// environmentAliases maps the words the outside world uses onto the four
// environment ids in config/environments.yaml.
//
// Two vocabularies exist and neither is going away. The dispatch form and the
// console offer emulated/kind/real, which is what a person picking one wants to
// read; environments.yaml calls them local/sim/flex/kind, which is what the
// runner needs. Translating in one function means a third spelling arriving
// later is one line here rather than a silent fallback somewhere.
var environmentAliases = map[string]string{
	"":          DefaultEnvironment,
	"emulated":  "sim",
	"emulation": "sim",
	"simulated": "sim",
	"sim":       "sim",
	"local":     "local",
	"kind":      "kind",
	"real":      "flex",
	"flex":      "flex",
	"openstack": "flex",
}

// ResolveEnvironment turns a requested mode into an environment id.
//
// An unrecognised mode is an error rather than a fallback to the simulator. A
// fallback is how the old behaviour hid: the run carried on, reported itself as
// a pass, and had answered every question against a far end nobody asked for.
func ResolveEnvironment(mode string) (string, error) {
	key := strings.ToLower(strings.TrimSpace(mode))
	if id, ok := environmentAliases[key]; ok {
		return id, nil
	}
	accepted := make([]string, 0, len(environmentAliases))
	for alias := range environmentAliases {
		if alias != "" {
			accepted = append(accepted, alias)
		}
	}
	sort.Strings(accepted)
	return "", fmt.Errorf("unknown environment %q; accepted: %s",
		mode, strings.Join(accepted, ", "))
}

// EnvironmentFromEnv resolves what the surrounding process asked for, so a
// caller that passed no flag still honours OPENCLI_ENV_MODE.
func EnvironmentFromEnv() (string, error) {
	return ResolveEnvironment(os.Getenv(EnvModeVar))
}
