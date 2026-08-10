package platform

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/opencenter-cloud/opencli-testbench/internal/layer"
	"github.com/opencenter-cloud/opencli-testbench/internal/verdict"
)

// A scripted cluster.
//
// The suite's whole value is what it concludes from what kubectl says, so the
// thing worth testing is exactly that mapping — and it can be tested without a
// cluster, which means it is tested on every pull request rather than only when
// somebody has twenty minutes and a runner.
type fakeCluster struct {
	// responses maps a prefix of the command line to what it answers.
	responses map[string]Command
	// fallback answers anything unscripted. Zero value is a clean exit with no
	// output, which is the least interesting answer and therefore the safest
	// default for a check nobody is exercising.
	fallback Command
	// onCall, when set, answers first. It exists for the checks whose answer
	// has to change between attempts — a cluster that becomes healthy while
	// being polled cannot be described by a fixed table.
	onCall  func(line string) (Command, bool)
	calls   []string
	written map[string]string
}

// Run answers with the longest matching pattern.
//
// Longest, and not simply the first: "get nodes" and "get nodes -o jsonpath"
// both match the readiness query, and iterating a Go map returns them in a
// random order. Whichever won decided whether the nodes looked Ready, so the
// suite's tests passed or failed depending on hash seed — which is worse than a
// failing test, because it reads as a flaky product rather than a broken fake.
func (f *fakeCluster) Run(_ context.Context, argv ...string) Command {
	line := strings.Join(argv, " ")
	f.calls = append(f.calls, line)

	if f.onCall != nil {
		if response, handled := f.onCall(line); handled {
			response.Argv = argv
			return response
		}
	}

	best, bestPattern := f.fallback, ""
	for pattern, response := range f.responses {
		if !strings.Contains(line, pattern) {
			continue
		}
		// Longest wins; equal lengths are broken lexicographically so that a
		// tie is at least the same tie on every run. A fake that answers
		// differently depending on hash seed produces a test suite that fails
		// once a fortnight and gets rerun rather than read.
		if len(pattern) > len(bestPattern) ||
			(len(pattern) == len(bestPattern) && pattern < bestPattern) {
			best, bestPattern = response, pattern
		}
	}
	best.Argv = argv
	return best
}

func (f *fakeCluster) Write(relative string, content []byte) error {
	if f.written == nil {
		f.written = map[string]string{}
	}
	f.written[relative] = string(content)
	return nil
}

func (f *fakeCluster) Logf(string, ...any) {}

// healthy is a cluster where everything answers the way it should.
func healthy() *fakeCluster {
	return &fakeCluster{responses: map[string]Command{
		"cluster-info":                     {Stdout: "Kubernetes control plane is running"},
		"get nodes -o jsonpath":            {Stdout: "True True"},
		"get nodes":                        {Stdout: "node-1 Ready"},
		"--field-selector":                 {Stdout: ""},
		"get pvc -A --no-headers":          {Stdout: ""},
		"deployment coredns":               {Stdout: "2"},
		"get deployment smoke -o jsonpath": {Stdout: "1"},
		"wget":                             {Stdout: "opencenter"},
	}}
}

func quick() Options {
	// Short deadlines: a test that waits four real minutes for a poll to give
	// up is a test nobody runs.
	return Options{
		Environment: "kind",
		APIReady:    10 * time.Millisecond,
		NodeReady:   10 * time.Millisecond,
		AppReady:    10 * time.Millisecond,
		ProbeReady:  10 * time.Millisecond,
	}
}

func TestHealthyClusterPasses(t *testing.T) {
	report := Run(context.Background(), healthy(), quick())

	got, reason := report.Verdict()
	if got != verdict.Pass {
		t.Fatalf("a healthy cluster reported %s (%s)\n%s", got, reason, report.Text())
	}
	if v := report.LayerVerdict(layer.Kubernetes); v != verdict.Pass {
		t.Errorf("Kubernetes layer = %s, want PASS", v)
	}
}

// The most important behaviour in the package: when the API is unreachable, the
// platform layer must not be reported as failing too. Twelve failures that all
// mean "there is no cluster" is a report nobody reads, and it also blames the
// platform for the provider's problem.
func TestUnreachableAPIBlocksThePlatformLayerRatherThanFailingIt(t *testing.T) {
	cluster := healthy()
	cluster.responses["cluster-info"] = Command{ExitCode: 1, Stderr: "connection refused"}

	report := Run(context.Background(), cluster, quick())

	if v := report.LayerVerdict(layer.Kubernetes); v != verdict.Fail {
		t.Errorf("Kubernetes layer = %s, want FAIL", v)
	}
	if v := report.LayerVerdict(layer.Platform); v != verdict.Inconclusive {
		t.Errorf("Platform layer = %s, want INCONCLUSIVE — the platform was never asked", v)
	}
	for _, check := range report.Checks {
		if check.Layer == layer.Platform && check.State == StateFail {
			t.Errorf("platform check %q failed on a cluster with no API; "+
				"that blames the platform for the provider's problem", check.Name)
		}
	}
	// And nothing was deployed into a cluster that is not there.
	for _, call := range cluster.calls {
		if strings.Contains(call, "create deployment") {
			t.Errorf("tried to deploy the smoke application with no reachable API: %q", call)
		}
	}
}

// Provider PASS with Kubernetes FAIL is the case the whole split exists for:
// the nodes exist and the cluster on top of them is broken.
func TestNodesNotReadyFailsKubernetesOnly(t *testing.T) {
	cluster := healthy()
	cluster.responses["get nodes -o jsonpath"] = Command{Stdout: "True False"}
	cluster.responses["get nodes"] = Command{Stdout: "node-1 Ready\nnode-2 NotReady"}

	report := Run(context.Background(), cluster, quick())

	if v := report.LayerVerdict(layer.Kubernetes); v != verdict.Fail {
		t.Fatalf("Kubernetes layer = %s, want FAIL", v)
	}
	var found bool
	for _, check := range report.Failed() {
		if strings.Contains(check.Name, "nodes Ready") {
			found = true
			if check.Remediation == "" {
				t.Error("a node failure with no remediation leaves the reader nowhere to go")
			}
		}
	}
	if !found {
		t.Error("no finding named the nodes")
	}
}

func TestBackOffPodsAreReported(t *testing.T) {
	cluster := healthy()
	cluster.responses["--field-selector"] = Command{
		Stdout: "kube-system  bad-pod  0/1  CrashLoopBackOff  5  2m",
	}

	report := Run(context.Background(), cluster, quick())
	if v := report.LayerVerdict(layer.Kubernetes); v != verdict.Fail {
		t.Errorf("Kubernetes layer = %s, want FAIL", v)
	}
	var named bool
	for _, check := range report.Failed() {
		if strings.Contains(check.Name, "kube-system/bad-pod") {
			named = true
		}
	}
	if !named {
		t.Error("the failing check should name the pod; a list of twenty " +
			"identically-named checks is unreadable")
	}
}

func TestPendingClaimsAreReported(t *testing.T) {
	cluster := healthy()
	cluster.responses["get pvc -A --no-headers"] = Command{
		Stdout: "default  data-0  Pending  -  -  standard  1m",
	}
	report := Run(context.Background(), cluster, quick())
	if v := report.LayerVerdict(layer.Kubernetes); v != verdict.Fail {
		t.Errorf("Kubernetes layer = %s, want FAIL", v)
	}
}

func TestMissingDNSIsAFailureNotASilentPass(t *testing.T) {
	cluster := healthy()
	cluster.responses["deployment coredns"] = Command{Stdout: ""}
	report := Run(context.Background(), cluster, quick())
	if v := report.LayerVerdict(layer.Kubernetes); v != verdict.Fail {
		t.Errorf("Kubernetes layer = %s, want FAIL when CoreDNS has no ready replicas", v)
	}
}

// A cluster whose DNS deployment is not called coredns still has DNS. Found by
// the label every distribution agrees on rather than reported as absent.
func TestDNSFoundByLabelWhenTheDeploymentIsNamedDifferently(t *testing.T) {
	cluster := healthy()
	cluster.responses["deployment coredns"] = Command{ExitCode: 1, Stderr: "not found"}
	// Keyed on the whole selector, not just "k8s-app=kube-dns": that is exactly
	// as long as the "--field-selector" pattern the pod query also matches, and
	// a tie in longest-match is decided by map order — random.
	cluster.responses["-l k8s-app=kube-dns"] = Command{
		Stdout: "kube-dns-abc123  1/1  Running  0  3m",
	}

	report := Run(context.Background(), cluster, quick())
	if v := report.LayerVerdict(layer.Kubernetes); v != verdict.Pass {
		t.Errorf("Kubernetes layer = %s, want PASS: DNS is running under another name\n%s",
			v, report.Text())
	}
}

// DNS that is merely slow must not be reported as absent.
//
// A freshly created cluster answers "no ready replicas" for the first half
// minute while CoreDNS pulls its image. Asked once, this check failed every
// brand-new cluster it was pointed at — and a check that cries wolf on a
// healthy cluster teaches people to wave away the next real one.
func TestDNSIsPolledNotAskedOnce(t *testing.T) {
	cluster := healthy()
	attempts := 0
	cluster.responses["deployment coredns"] = Command{Stdout: ""}
	cluster.onCall = func(line string) (Command, bool) {
		if !strings.Contains(line, "deployment coredns") {
			return Command{}, false
		}
		attempts++
		if attempts < 3 {
			return Command{Stdout: ""}, true
		}
		return Command{Stdout: "2"}, true
	}

	report := Run(context.Background(), cluster, quick())
	if attempts < 2 {
		t.Errorf("the DNS check was asked %d time(s); it must poll like the nodes do",
			attempts)
	}
	if v := report.LayerVerdict(layer.Kubernetes); v != verdict.Pass {
		t.Errorf("Kubernetes layer = %s, want PASS once DNS came up\n%s", v, report.Text())
	}
}

// The smoke test proves DNS and service networking. A deployment that becomes
// Ready while the service cannot be called is precisely the failure the probe
// exists to catch, so it must not pass on readiness alone.
func TestUnreachableServiceFailsEvenWhenThePodIsReady(t *testing.T) {
	cluster := healthy()
	cluster.responses["wget"] = Command{ExitCode: 1, Stderr: "wget: bad address 'smoke'"}

	report := Run(context.Background(), cluster, quick())

	if v := report.LayerVerdict(layer.Platform); v != verdict.Fail {
		t.Fatalf("Platform layer = %s, want FAIL", v)
	}
	var found bool
	for _, check := range report.Failed() {
		if strings.Contains(check.Name, "reachable") {
			found = true
		}
	}
	if !found {
		t.Error("the reachability check should have failed")
	}
}

// The namespace goes away whatever happened. A leaked namespace is reported by
// the lifecycle as a cleanup failure against the product.
func TestSmokeAlwaysCleansUp(t *testing.T) {
	cluster := healthy()
	cluster.responses["create deployment"] = Command{ExitCode: 1, Stderr: "forbidden"}

	Run(context.Background(), cluster, quick())

	var deleted bool
	for _, call := range cluster.calls {
		if strings.Contains(call, "delete namespace e2e-smoke") {
			deleted = true
		}
	}
	if !deleted {
		t.Error("the smoke namespace was not deleted after an early failure — " +
			"which is exactly when it is most likely to be left behind")
	}
}

func TestSkipSmokeDeploysNothing(t *testing.T) {
	cluster := healthy()
	opts := quick()
	opts.SkipSmoke = true

	report := Run(context.Background(), cluster, opts)

	for _, call := range cluster.calls {
		for _, mutating := range []string{"create deployment", "create namespace", "expose"} {
			if strings.Contains(call, mutating) {
				t.Errorf("--skip-smoke still ran %q", call)
			}
		}
	}
	if got, _ := report.Verdict(); got == verdict.Fail {
		t.Errorf("skipping the smoke test should not fail the report, got %s", got)
	}
}

// Discovery is a weaker claim than the lifecycle's, and it has to say so.
func TestDiscoveredServicesAreFlaggedAsLessAuthoritative(t *testing.T) {
	cluster := healthy()
	cluster.responses["get namespace"] = Command{Stdout: "namespace/flux\nnamespace/default"}

	checks := Services(context.Background(), cluster, Options{Environment: "kind"})

	var warned bool
	for _, check := range checks {
		if check.State == StateWarn && strings.Contains(check.Cause, "never enabled") {
			warned = true
		}
	}
	if !warned {
		t.Error("a discovered service list should warn: a service that failed to " +
			"install is indistinguishable from one nobody asked for")
	}
}

// A service the configuration never turned on is not a failure.
func TestNoEnabledServicesIsSkipNotFail(t *testing.T) {
	cluster := healthy()
	checks := Services(context.Background(), cluster, Options{Environment: "kind"})
	for _, check := range checks {
		if check.State == StateFail {
			t.Errorf("check %q failed on a cluster with no services enabled", check.Name)
		}
	}
}

// A layer where some checks passed and one did not apply is a PASSING layer.
//
// Found on a real Kind cluster: the smoke application deployed, resolved by
// name and answered over HTTP, and the board still said the platform layer was
// NOT RUN — because the services check had skipped and skip outranked pass.
// Under-reporting work that was done is the same class of dishonesty as
// over-reporting work that was not.
func TestSkippedChecksDoNotHideThePassingOnesBesideThem(t *testing.T) {
	report := Report{Environment: "kind", Checks: []Check{
		{Name: "services", Layer: layer.Platform, State: StateSkip},
		{Name: "smoke deployed", Layer: layer.Platform, State: StatePass},
		{Name: "smoke reachable", Layer: layer.Platform, State: StatePass},
	}}

	if got := report.LayerVerdict(layer.Platform); got != verdict.Pass {
		t.Errorf("Platform = %s, want PASS: two checks passed and one did not apply", got)
	}
	if got, _ := report.Verdict(); got != verdict.Pass {
		t.Errorf("overall = %s, want PASS", got)
	}
}

// But a layer where *everything* skipped really is NOT RUN.
func TestAllSkippedIsNotRun(t *testing.T) {
	report := Report{Environment: "kind", Checks: []Check{
		{Name: "services", Layer: layer.Platform, State: StateSkip},
	}}
	if got := report.LayerVerdict(layer.Platform); got != verdict.NotRun {
		t.Errorf("Platform = %s, want NOT RUN when nothing applied", got)
	}
}

// An empty report is NOT RUN, never PASS. The rule the release board depends on.
func TestEmptyReportIsNotRun(t *testing.T) {
	report := Report{Environment: "kind"}
	got, _ := report.Verdict()
	if got != verdict.NotRun {
		t.Errorf("an empty report reported %s, want NOT RUN — a board that shows a "+
			"tick for work nobody did is worse than a blank one", got)
	}
	if v := report.LayerVerdict(layer.Kubernetes); v != verdict.NotRun {
		t.Errorf("an unexercised layer reported %s, want NOT RUN", v)
	}
}

func TestTextBoardNamesTheEnvironmentAndVerdict(t *testing.T) {
	report := Run(context.Background(), healthy(), quick())
	text := report.Text()
	for _, needle := range []string{"kind", "PASS", "Kubernetes"} {
		if !strings.Contains(text, needle) {
			t.Errorf("the board does not mention %q:\n%s", needle, text)
		}
	}
}
