// Package platform is the Kubernetes and openCenter-platform validation suite.
//
// It used to live inside the lifecycle, as phases 13, 14 and 15. That made it
// unreachable in the two situations people most wanted it:
//
//   - A cluster is misbehaving right now. The only way to ask "are the nodes
//     Ready, is Flux reconciling, does a real application carry traffic" was to
//     start a twenty-one phase run that rebuilds the cluster from scratch —
//     destroying the very state somebody wanted to look at.
//   - A cluster built by OpenStack, VMware, bare metal and Kind should be held
//     to the same standard. Coupled to the lifecycle, the suite could only ever
//     judge a cluster the lifecycle had just built, so "the same tests against
//     any cluster" was a claim nobody could execute.
//
// So the checks take a Runner and a kubeconfig rather than a lifecycle. The
// lifecycle is now one caller of this package and `platform-e2e` is another;
// there is deliberately no second implementation, because two copies of a test
// suite disagree exactly when it matters and nobody notices until then.
package platform

import (
	"context"
	"strings"
	"time"

	"github.com/opencenter-cloud/opencli-testbench/internal/layer"
)

// State is what one check concluded.
type State string

const (
	StatePass State = "pass"
	StateFail State = "fail"
	StateWarn State = "warn"
	// StateSkip is "this does not apply here" — a service the configuration
	// never enabled. Not a failure, and not a silent pass either.
	StateSkip State = "skip"
	// StateBlock is "this could not be asked". A missing kubectl is not a
	// broken cluster, and reporting it as one sends people to debug the wrong
	// machine.
	StateBlock State = "block"
)

// Bad reports whether the state should stop a release.
func (s State) Bad() bool { return s == StateFail }

// Command is one invocation, recorded as it ran.
type Command struct {
	Argv     []string `json:"argv"`
	ExitCode int      `json:"exit_code"`
	Stdout   string   `json:"stdout,omitempty"`
	Stderr   string   `json:"stderr,omitempty"`
	Millis   int64    `json:"millis"`
}

// String renders the invocation for a human, without pretending it is shell-safe.
func (c Command) String() string { return strings.Join(c.Argv, " ") }

// OK reports a zero exit.
func (c Command) OK() bool { return c.ExitCode == 0 }

// Runner is everywhere a check needs to reach: somewhere to run a command,
// somewhere to put evidence, and somewhere to say what it is doing.
//
// Narrow on purpose. The lifecycle's Exec satisfies it with an adapter, and so
// does the standalone command, which is what stops this suite from growing a
// dependency on either.
type Runner interface {
	// Run executes argv and records it. It must never return an error: a
	// non-zero exit is data the check wants, not an exception.
	Run(ctx context.Context, argv ...string) Command
	// Write stores evidence at a path relative to the report directory. The
	// implementation is responsible for redaction.
	Write(relative string, content []byte) error
	// Logf reports progress to whoever is watching.
	Logf(format string, args ...any)
}

// Check is one question asked of the cluster, and its answer.
type Check struct {
	Name        string      `json:"name"`
	Layer       layer.Layer `json:"layer"`
	State       State       `json:"state"`
	Expected    string      `json:"expected,omitempty"`
	Actual      string      `json:"actual,omitempty"`
	Cause       string      `json:"cause,omitempty"`
	Remediation string      `json:"remediation,omitempty"`
	Evidence    string      `json:"evidence,omitempty"`
	Command     string      `json:"command,omitempty"`
	Millis      int64       `json:"millis"`
}

// Options configure a suite run.
type Options struct {
	// Environment is what built this cluster: openstack, vmware, baremetal,
	// kind. Recorded on every check so a report can say which target failed,
	// and never used to decide what to assert — the whole point is that the
	// assertions do not vary by provider.
	Environment string

	// Services the configuration enables. The lifecycle reads these from the
	// CLI's own `cluster export`, because the CLI's view of its configuration
	// is the one that matters. Standalone, they are discovered from the
	// cluster, which is less authoritative and says so.
	Services []string

	// Namespace for the smoke application. Created and removed by the suite.
	Namespace string

	// SkipSmoke leaves the cluster untouched. The rest of the suite only
	// reads; smoke deploys a real workload, and somebody pointing this at a
	// production-shaped cluster should be able to say no.
	SkipSmoke bool

	// Deadlines. Polled against, never slept through: a fixed sleep is either
	// too short for a loaded runner or wasted minutes on an idle one.
	NodeReady time.Duration
	AppReady  time.Duration
	APIReady  time.Duration
	// ProbeReady bounds the in-cluster HTTP round trip. Separate from AppReady
	// because they fail for different reasons — a pod that never becomes Ready
	// is scheduling or image pull, and a Ready pod that cannot be called is DNS
	// or service networking.
	ProbeReady time.Duration
}

func (o Options) namespace() string {
	if strings.TrimSpace(o.Namespace) != "" {
		return o.Namespace
	}
	return "e2e-smoke"
}

func (o Options) apiReady() time.Duration   { return orDefault(o.APIReady, 3*time.Minute) }
func (o Options) nodeReady() time.Duration  { return orDefault(o.NodeReady, 4*time.Minute) }
func (o Options) appReady() time.Duration   { return orDefault(o.AppReady, 4*time.Minute) }
func (o Options) probeReady() time.Duration { return orDefault(o.ProbeReady, 2*time.Minute) }
func orDefault(d, fallback time.Duration) time.Duration {
	if d <= 0 {
		return fallback
	}
	return d
}

// Report is everything the suite concluded about one cluster.
type Report struct {
	Environment string    `json:"environment"`
	Started     time.Time `json:"started"`
	Ended       time.Time `json:"ended"`
	Checks      []Check   `json:"checks"`
}

// Add appends a check and returns whether it passed, so callers can read as
//
//	if !report.Add(c) { … }
func (r *Report) Add(check Check) bool {
	r.Checks = append(r.Checks, check)
	return check.State == StatePass
}

// Failed lists the checks that failed.
func (r *Report) Failed() []Check {
	var out []Check
	for _, check := range r.Checks {
		if check.State.Bad() {
			out = append(out, check)
		}
	}
	return out
}

// ByLayer groups the checks, which is how the board renders them.
func (r *Report) ByLayer() map[layer.Layer][]Check {
	out := map[layer.Layer][]Check{}
	for _, check := range r.Checks {
		out[check.Layer] = append(out[check.Layer], check)
	}
	return out
}

// LayerState is the worst state at one layer.
//
// Worst rather than an average: a layer with nine passes and one failure is a
// failing layer, and a board that rounds that to "mostly fine" is the reason
// people stop reading boards.
func (r *Report) LayerState(l layer.Layer) (State, bool) {
	// Starts at the least significant state, not at pass. Starting at pass
	// makes "no checks at this layer" indistinguishable from "everything here
	// passed", and the second return value is then the only thing standing
	// between the board and a green tick for work nobody did.
	worst, seen := StateSkip, false
	for _, check := range r.Checks {
		if check.Layer != l {
			continue
		}
		seen = true
		if rank(check.State) > rank(worst) {
			worst = check.State
		}
	}
	return worst, seen
}

// rank orders states by how much they should worry the reader.
//
// Skip is the *lowest*, below pass, and that is the whole subtlety. Ranked
// above pass — as it was — a layer with three passing checks and one
// inapplicable one came out as "skip", which the board then rendered as
// NOT RUN. A real Kind cluster whose smoke application had just deployed,
// resolved by name and answered over HTTP was reported as a platform nobody
// had tested, because the services check had nothing to look at.
//
// A skipped check means "this does not apply here". It cannot make the checks
// beside it count for less.
func rank(s State) int {
	switch s {
	case StateFail:
		return 4
	case StateBlock:
		return 3
	case StateWarn:
		return 2
	case StatePass:
		return 1
	}
	return 0 // StateSkip
}

// Run asks everything, in the order a cluster comes up.
//
// Kubernetes first and unconditionally: a failure there makes every later
// answer meaningless, and running the platform checks anyway would fill the
// report with consequences of one cause. That is the single most common way a
// failure report becomes unreadable.
func Run(ctx context.Context, r Runner, opts Options) Report {
	report := Report{Environment: opts.Environment, Started: time.Now().UTC()}
	defer func() { report.Ended = time.Now().UTC() }()

	kubernetesHealthy := true
	for _, check := range Kubernetes(ctx, r, opts) {
		if !report.Add(check) && check.State != StateSkip && check.State != StateWarn {
			kubernetesHealthy = false
		}
	}
	if !kubernetesHealthy {
		report.Checks = append(report.Checks, Check{
			Name:  "platform services",
			Layer: layer.Platform, State: StateBlock,
			Cause: "Kubernetes is not healthy, so the platform above it was not asked",
			Remediation: "fix the Kubernetes-layer failures above, then run this again — " +
				"platform results on a broken cluster describe the cluster, not the platform",
		})
		report.Ended = time.Now().UTC()
		return report
	}

	for _, check := range Services(ctx, r, opts) {
		report.Add(check)
	}
	if opts.SkipSmoke {
		report.Add(Check{
			Name: "smoke application", Layer: layer.Platform, State: StateSkip,
			Cause: "--skip-smoke was given, so nothing was deployed",
		})
	} else {
		for _, check := range Smoke(ctx, r, opts) {
			report.Add(check)
		}
	}
	report.Ended = time.Now().UTC()
	return report
}

// waitFor polls until the check passes or the deadline runs out.
func waitFor(ctx context.Context, deadline time.Duration, check func() bool) bool {
	// The gap between polls is five seconds against a real cluster, and a
	// fraction of the deadline when the deadline is shorter than that.
	//
	// A fixed five seconds looks harmless until the deadline is shorter: the
	// loop then checks once, sleeps five seconds regardless, and returns — so a
	// caller asking for a 10ms deadline waits five seconds to be told no. That
	// is wrong on its own terms, and it made the suite's own tests take two
	// minutes.
	tick := 5 * time.Second
	if deadline < tick {
		if tick = deadline / 4; tick <= 0 {
			tick = time.Millisecond
		}
	}

	limit := time.Now().Add(deadline)
	for time.Now().Before(limit) {
		if check() {
			return true
		}
		select {
		case <-ctx.Done():
			return false
		case <-time.After(tick):
		}
	}
	return check()
}

func firstLine(text string) string {
	trimmed := strings.TrimSpace(text)
	if index := strings.IndexByte(trimmed, '\n'); index >= 0 {
		return strings.TrimSpace(trimmed[:index])
	}
	return trimmed
}
