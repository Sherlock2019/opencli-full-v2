package workflow

import (
	"strings"
	"testing"

	"github.com/opencenter-cloud/opencli-testbench/internal/spec"
)

func TestResolveEnvironmentMapsBothVocabularies(t *testing.T) {
	cases := map[string]string{
		"":          "sim",
		"emulated":  "sim",
		"EMULATED":  "sim",
		"  kind  ":  "kind",
		"real":      "flex",
		"flex":      "flex",
		"local":     "local",
		"openstack": "flex",
	}
	for input, want := range cases {
		got, err := ResolveEnvironment(input)
		if err != nil {
			t.Errorf("ResolveEnvironment(%q): unexpected error %v", input, err)
			continue
		}
		if got != want {
			t.Errorf("ResolveEnvironment(%q) = %q, want %q", input, got, want)
		}
	}
}

// An unknown mode must be an error, never a quiet fall back to the simulator.
// The fallback is what let OPENCLI_ENV_MODE be ignored for as long as it was:
// every run looked like a deliberate simulator run.
func TestResolveEnvironmentRefusesUnknown(t *testing.T) {
	if _, err := ResolveEnvironment("production"); err == nil {
		t.Fatal("ResolveEnvironment accepted \"production\"; an unknown mode must be refused")
	} else if !strings.Contains(err.Error(), "emulated") {
		t.Errorf("the error should list what is accepted, got: %v", err)
	}
}

// Every id ResolveEnvironment can return has to exist in environments.yaml, or
// the run fails at NewLab with "unknown environment" after the workspace is
// already built.
func TestResolvedEnvironmentsAllExist(t *testing.T) {
	loaded := loadSpecForTest(t)
	for alias := range environmentAliases {
		id, err := ResolveEnvironment(alias)
		if err != nil {
			t.Fatalf("alias %q does not resolve: %v", alias, err)
		}
		if _, ok := loaded.Environment(id); !ok {
			t.Errorf("alias %q resolves to %q, which config/environments.yaml does not define", alias, id)
		}
	}
}

// EnvModeVar is read here and set by .github/workflows/, action.yml and the
// console. This is the assertion that it is read at all.
func TestEnvironmentFromEnvIsHonoured(t *testing.T) {
	t.Setenv(EnvModeVar, "real")
	got, err := EnvironmentFromEnv()
	if err != nil {
		t.Fatalf("EnvironmentFromEnv: %v", err)
	}
	if got != "flex" {
		t.Fatalf("EnvironmentFromEnv() = %q, want %q — %s is being ignored again", got, "flex", EnvModeVar)
	}

	t.Setenv(EnvModeVar, "")
	if got, err = EnvironmentFromEnv(); err != nil || got != DefaultEnvironment {
		t.Fatalf("an unset %s should mean %q, got %q (%v)", EnvModeVar, DefaultEnvironment, got, err)
	}
}

// New() must default the environment, because an empty string reaches
// spec.Environment() and fails the run with a message about a missing id
// rather than about a missing default.
func TestNewDefaultsEnvironment(t *testing.T) {
	engine := New(loadSpecForTest(t), &Plan{}, Options{Root: repoRoot(t)}, nil)
	if engine.options.Environment != DefaultEnvironment {
		t.Fatalf("New() left the environment as %q, want %q",
			engine.options.Environment, DefaultEnvironment)
	}
}

// loadSpecForTest is the spec half of loadPlan, for the tests that need the
// environment definitions but not the module plan.
func loadSpecForTest(t *testing.T) *spec.Spec {
	t.Helper()
	loaded, err := spec.Load(repoRoot(t))
	if err != nil {
		t.Fatalf("loading config: %v", err)
	}
	return loaded
}
