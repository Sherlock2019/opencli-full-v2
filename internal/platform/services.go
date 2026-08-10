package platform

import (
	"context"
	"slices"
	"strings"

	"github.com/opencenter-cloud/opencli-testbench/internal/layer"
)

// Known is every platform service the suite understands how to look for.
//
// One list, read by both the lifecycle (which matches it against the CLI's own
// effective configuration) and by discovery (which matches it against what is
// actually running). Two lists would drift, and the drift would look like a
// service that stopped being checked rather than a list that fell behind.
var Known = []string{
	"fluxcd", "flux", "olm", "strimzi", "kafka", "kube-prometheus-stack",
	"prometheus", "grafana", "loki", "tempo", "keycloak", "vault", "harbor",
	"kyverno", "cert-manager", "calico", "headlamp", "postgres-operator",
	"gateway", "gateway-api", "etcd-backup", "external-snapshotter",
}

// Services asks whether what openCenter installed above Kubernetes is healthy.
//
// Only the services that are enabled. A disabled service marked failed is a
// false alarm, and false alarms are how a phase teaches people to ignore it.
func Services(ctx context.Context, r Runner, opts Options) []Check {
	enabled := opts.Services
	discovered := false
	if len(enabled) == 0 {
		enabled = Discover(ctx, r)
		discovered = true
	}
	if len(enabled) == 0 {
		return []Check{{
			Name: "platform services", Layer: layer.Platform, State: StateSkip,
			Cause: "no platform services are enabled on this cluster",
		}}
	}
	r.Logf("    services: %s", strings.Join(enabled, ", "))

	var checks []Check
	if discovered {
		// Said out loud, because it is a weaker claim than the lifecycle makes.
		// The lifecycle reads the CLI's effective configuration and therefore
		// knows what *should* be here; discovery only sees what is, so a
		// service that failed to install entirely looks the same as one that
		// was never asked for.
		checks = append(checks, Check{
			Name: "service list", Layer: layer.Platform, State: StateWarn,
			Expected: "the configuration's enabled services",
			Actual:   "discovered from the cluster: " + strings.Join(enabled, ", "),
			Cause: "no service list was supplied, so a service that failed to install " +
				"at all is indistinguishable from one that was never enabled",
			Remediation: "pass --services, or run this from the lifecycle, which reads " +
				"the list from `cluster export`",
		})
	}

	if slices.Contains(enabled, "fluxcd") || slices.Contains(enabled, "flux") {
		checks = append(checks, fluxReconciling(ctx, r))
	}
	if slices.Contains(enabled, "olm") {
		checks = append(checks, operatorsInstalled(ctx, r))
	}
	checks = append(checks, workloadsReady(ctx, r, enabled)...)
	return checks
}

// Discover finds which known services are present, for a caller that has a
// cluster but no configuration to read.
func Discover(ctx context.Context, r Runner) []string {
	namespaces := r.Run(ctx, "kubectl", "get", "namespace", "-o", "name")
	deployments := r.Run(ctx, "kubectl", "get", "deployment", "-A",
		"-o", "jsonpath={range .items[*]}{.metadata.labels.app\\.kubernetes\\.io/name}{\"\\n\"}{end}")
	haystack := namespaces.Stdout + "\n" + deployments.Stdout

	var found []string
	for _, candidate := range Known {
		for _, line := range strings.Split(haystack, "\n") {
			name := strings.TrimPrefix(strings.TrimSpace(line), "namespace/")
			if name == candidate {
				found = append(found, candidate)
				break
			}
		}
	}
	return found
}

// fluxReconciling. A Kustomization that is not Ready means the declared state
// and the running state have parted company, which is the one failure GitOps
// exists to prevent.
func fluxReconciling(ctx context.Context, r Runner) Check {
	// flux is optional tooling. Absent, this is unanswerable rather than
	// failed — and saying so beats reporting a healthy cluster as broken
	// because a binary was missing from the runner.
	if probe := r.Run(ctx, "flux", "--version"); !probe.OK() {
		return Check{
			Name: "Flux reconciling", Layer: layer.Platform, State: StateBlock,
			Cause:       "the flux CLI is not installed, so reconciliation could not be read",
			Remediation: "mise use -g flux@latest",
		}
	}

	sources := r.Run(ctx, "flux", "get", "sources", "all", "-A")
	kustomizations := r.Run(ctx, "flux", "get", "kustomizations", "-A")
	_ = r.Write("diagnostics/flux/sources.txt", []byte(sources.Stdout+sources.Stderr))
	_ = r.Write("diagnostics/flux/kustomizations.txt",
		[]byte(kustomizations.Stdout+kustomizations.Stderr))

	if !kustomizations.OK() || strings.Contains(kustomizations.Stdout, "False") {
		return Check{
			Name: "Flux reconciling", Layer: layer.Platform, State: StateFail,
			Expected: "every Flux kustomization Ready",
			Actual:   firstLine(kustomizations.Stdout + kustomizations.Stderr),
			Command:  kustomizations.String(), Cause: "Flux has not reconciled",
			Remediation: "flux get kustomizations -A, then flux logs --level=error",
			Evidence:    "diagnostics/flux/kustomizations.txt",
		}
	}
	return Check{Name: "Flux reconciling", Layer: layer.Platform, State: StatePass,
		Expected: "every Flux kustomization Ready"}
}

// operatorsInstalled reads OLM's own view of whether its operators finished.
func operatorsInstalled(ctx context.Context, r Runner) Check {
	csv := r.Run(ctx, "kubectl", "get", "csv", "-A")
	_ = r.Write("diagnostics/services/csv.txt", []byte(csv.Stdout+csv.Stderr))
	switch {
	case !csv.OK():
		return Check{
			Name: "operators installed", Layer: layer.Platform, State: StateBlock,
			Cause:   "ClusterServiceVersions could not be listed",
			Actual:  firstLine(csv.Stderr),
			Command: csv.String(),
		}
	case strings.Contains(csv.Stdout, "Succeeded"):
		return Check{Name: "operators installed", Layer: layer.Platform, State: StatePass,
			Expected: "at least one ClusterServiceVersion Succeeded"}
	}
	return Check{
		Name: "operators installed", Layer: layer.Platform, State: StateFail,
		Expected: "at least one ClusterServiceVersion Succeeded",
		Actual:   firstLine(csv.Stdout), Command: csv.String(),
		Cause:       "no operator reached Succeeded",
		Remediation: "kubectl get csv -A, then describe the one that is not Succeeded",
		Evidence:    "diagnostics/services/csv.txt",
	}
}

// workloadsReady is the generic check: a deployment per enabled service, if one
// exists under that name. Anything with no matching workload is not applicable
// rather than failed — the service may be a CRD, a webhook or a daemonset.
func workloadsReady(ctx context.Context, r Runner, enabled []string) []Check {
	var checks []Check
	for _, service := range enabled {
		got := r.Run(ctx, "kubectl", "get", "deployment", "-A",
			"-l", "app.kubernetes.io/name="+service, "--no-headers")
		if !got.OK() || strings.TrimSpace(got.Stdout) == "" {
			continue
		}
		if strings.Contains(got.Stdout, "0/") {
			checks = append(checks, Check{
				Name: service + " ready", Layer: layer.Platform, State: StateFail,
				Expected: service + " has ready replicas",
				Actual:   firstLine(got.Stdout), Command: got.String(),
				Cause:       service + " is deployed but not ready",
				Remediation: "kubectl get pods -A -l app.kubernetes.io/name=" + service,
			})
			continue
		}
		checks = append(checks, Check{
			Name: service + " ready", Layer: layer.Platform, State: StatePass,
			Expected: service + " has ready replicas",
		})
	}
	return checks
}
