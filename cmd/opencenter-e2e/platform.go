package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/opencenter-cloud/opencli-testbench/internal/ghsummary"
	"github.com/opencenter-cloud/opencli-testbench/internal/platform"
	"github.com/opencenter-cloud/opencli-testbench/internal/redact"
	"github.com/opencenter-cloud/opencli-testbench/internal/verdict"
)

// `platform-e2e` — the same checks, against a cluster that already exists.
//
// The lifecycle can only judge a cluster it has just built, which makes it
// useless for the two questions people ask most: "is this cluster I am looking
// at healthy" and "does a VMware-built cluster meet the same bar as a
// Kind-built one". Both need the checks separated from the thing that creates
// clusters, and that separation is internal/platform.
//
// Deliberately read-mostly. Everything but the smoke test only looks; the smoke
// test deploys one namespace and removes it, and --skip-smoke turns even that
// off for somebody pointing this at a cluster they do not own.

const platformUsage = `openCenter platform E2E — validate any Kubernetes cluster

  opencenter-e2e platform-e2e --kubeconfig ~/.kube/config --environment kind
  opencenter-e2e platform-e2e --environment vmware --skip-smoke
  opencenter-e2e platform-e2e --environment openstack --services fluxcd --services olm

The same suite the lifecycle runs as phases 13-15. It does not build a cluster,
it does not destroy one, and it does not care which provider made the one it is
given — that is the point: four providers judged by one standard are comparable,
and four provider-specific suites are not.

Flags:
  --kubeconfig     cluster to test (default: $KUBECONFIG, then ~/.kube/config)
  --environment    what built this cluster: kind, openstack, vmware, baremetal.
                   Recorded on the report; never used to decide what to assert.
  --services       an enabled platform service, repeatable. Omitted, the suite
                   discovers what it can from the cluster and says so — a weaker
                   claim, because a service that failed to install looks the
                   same as one nobody asked for.
  --namespace      smoke-test namespace (default e2e-smoke)
  --skip-smoke     do not deploy anything; read-only checks only
  --report-dir     where evidence and platform-report.json are written
                   (default ./artifacts)
  --timeout        whole-suite deadline (default 20m)

Exit codes: 0 PASS, 2 FAIL, 3 INCONCLUSIVE. The same codes the lifecycle uses,
so one CI step can treat them identically.
`

type platformOpts struct {
	kubeconfig  string
	environment string
	services    stringList
	namespace   string
	skipSmoke   bool
	reportDir   string
	timeout     time.Duration
}

func platformCommand(args []string) error {
	// Before Parse, not after. flag treats -h as a parse error and prints its
	// own bare list of flags, so a --help checked afterwards never runs and the
	// caller gets "flag: help requested" as an error — which is what happened
	// the first time this was wired up.
	for _, arg := range args {
		if arg == "-h" || arg == "--help" || arg == "help" {
			fmt.Print(platformUsage)
			return nil
		}
	}

	opts := platformOpts{}
	flags := flag.NewFlagSet("platform-e2e", flag.ContinueOnError)
	flags.StringVar(&opts.kubeconfig, "kubeconfig", "", "")
	flags.StringVar(&opts.environment, "environment", "", "")
	flags.Var(&opts.services, "services", "")
	flags.StringVar(&opts.namespace, "namespace", "e2e-smoke", "")
	flags.BoolVar(&opts.skipSmoke, "skip-smoke", false, "")
	flags.StringVar(&opts.reportDir, "report-dir", "artifacts", "")
	flags.DurationVar(&opts.timeout, "timeout", 20*time.Minute, "")
	flags.SetOutput(os.Stderr)
	// The real usage on a bad flag, not flag's list of names with empty
	// descriptions. Somebody who mistyped a flag needs the examples.
	flags.Usage = func() { fmt.Fprint(os.Stderr, platformUsage) }
	if err := flags.Parse(args); err != nil {
		return err
	}

	// A required, unguessable answer. Every check is recorded against this, and
	// a report that cannot say which target it judged is a report that cannot
	// be compared with another one — which is the entire purpose of running the
	// same suite everywhere.
	if strings.TrimSpace(opts.environment) == "" {
		return fmt.Errorf("--environment is required: name what built this cluster " +
			"(kind, openstack, vmware, baremetal). It is how two reports are told apart")
	}
	if _, err := exec.LookPath("kubectl"); err != nil {
		return fmt.Errorf("kubectl is not installed, so no cluster can be read. " +
			"mise use -g kubectl@latest")
	}

	kubeconfig, err := resolveKubeconfig(opts.kubeconfig)
	if err != nil {
		return err
	}

	root := filepath.Join(opts.reportDir,
		"platform-"+time.Now().UTC().Format("20060102-150405")+"-"+safeName(opts.environment))
	if err := os.MkdirAll(root, 0o755); err != nil {
		return err
	}

	// Redaction on the way in, before the first command runs, so nothing is
	// written unredacted even once. One redactor — the same rule as everywhere
	// else in this bench.
	redactor := redact.New()
	redactor.AddFromEnv(environmentMap())

	ctx, cancel := context.WithTimeout(context.Background(), opts.timeout)
	defer cancel()
	// Interrupt, never kill: Ctrl-C cancels the context so the smoke test's
	// deferred cleanup still removes its namespace. A suite that leaks a
	// namespace when interrupted is worse than one that takes another moment to
	// stop.
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-stop
		fmt.Fprintln(os.Stderr, "\n  interrupted — cleaning up, then stopping")
		cancel()
	}()

	fmt.Printf("\n  platform-e2e  environment=%s  kubeconfig=%s\n", opts.environment, kubeconfig)
	fmt.Printf("  evidence: %s\n", root)

	runner := &localRunner{root: root, kubeconfig: kubeconfig, redactor: redactor}
	report := platform.Run(ctx, runner, platform.Options{
		Environment: opts.environment,
		Services:    opts.services,
		Namespace:   opts.namespace,
		SkipSmoke:   opts.skipSmoke,
	})

	if err := writeReport(root, report); err != nil {
		return err
	}
	fmt.Print(report.Text())
	fmt.Printf("  evidence: %s\n\n", root)

	summary := ghsummary.Open()
	defer summary.Close()
	report.Summary(summary)

	outcome, reason := report.Verdict()
	ghsummary.Output("verdict", string(outcome))
	ghsummary.Output("reason", reason)
	ghsummary.Output("environment", opts.environment)

	switch outcome {
	case verdict.Fail:
		os.Exit(2)
	case verdict.Inconclusive, verdict.NotRun:
		os.Exit(3)
	}
	return nil
}

// resolveKubeconfig picks the cluster to test, and says which one it picked.
//
// Explicit flag, then $KUBECONFIG, then the default path — the order somebody
// would guess. It refuses rather than falling through to an empty string,
// because kubectl with no kubeconfig quietly talks to whatever in-cluster
// service account it can find, and "the tests passed" against the wrong cluster
// is the worst outcome available here.
func resolveKubeconfig(explicit string) (string, error) {
	candidates := []string{explicit, os.Getenv("KUBECONFIG")}
	if home, err := os.UserHomeDir(); err == nil {
		candidates = append(candidates, filepath.Join(home, ".kube", "config"))
	}
	for _, candidate := range candidates {
		// $KUBECONFIG may be a list. The first entry is the one kubectl writes
		// to and the one a human means.
		if index := strings.IndexByte(candidate, os.PathListSeparator); index > 0 {
			candidate = candidate[:index]
		}
		if candidate == "" {
			continue
		}
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return candidate, nil
		}
	}
	return "", fmt.Errorf("no kubeconfig found. Pass --kubeconfig, or set KUBECONFIG. " +
		"Refusing to run with none: kubectl would fall back to an in-cluster " +
		"identity and test whichever cluster that happens to be")
}

// localRunner satisfies platform.Runner outside the lifecycle.
type localRunner struct {
	root       string
	kubeconfig string
	redactor   *redact.Redactor
}

func (l *localRunner) Run(ctx context.Context, argv ...string) platform.Command {
	started := time.Now()
	record := platform.Command{Argv: argv}
	if len(argv) == 0 {
		record.ExitCode = -1
		record.Stderr = "no command given"
		return record
	}

	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	cmd.Dir = l.root
	cmd.Env = append(os.Environ(), "KUBECONFIG="+l.kubeconfig)
	stdout := &strings.Builder{}
	stderr := &strings.Builder{}
	cmd.Stdout, cmd.Stderr = stdout, stderr

	err := cmd.Run()
	record.Millis = time.Since(started).Milliseconds()
	record.Stdout = l.redactor.String(stdout.String())
	record.Stderr = l.redactor.String(stderr.String())
	record.Argv = l.redactor.Strings(argv)
	if err != nil {
		record.ExitCode = 1
		var exitError *exec.ExitError
		if ok := asExitErr(err, &exitError); ok {
			record.ExitCode = exitError.ExitCode()
		}
	}
	return record
}

func asExitErr(err error, target **exec.ExitError) bool {
	if exitError, ok := err.(*exec.ExitError); ok {
		*target = exitError
		return true
	}
	return false
}

func (l *localRunner) Write(relative string, content []byte) error {
	path := filepath.Join(l.root, relative)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(l.redactor.String(string(content))), 0o600)
}

func (l *localRunner) Logf(format string, args ...any) { fmt.Printf(format+"\n", args...) }

// writeReport puts the machine-readable answer beside the evidence.
func writeReport(root string, report platform.Report) error {
	encoded, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(root, "platform-report.json"), encoded, 0o600)
}

// safeName keeps an environment name usable as a directory.
func safeName(name string) string {
	var out strings.Builder
	for _, r := range strings.ToLower(name) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '-':
			out.WriteRune(r)
		default:
			out.WriteRune('-')
		}
	}
	return out.String()
}
