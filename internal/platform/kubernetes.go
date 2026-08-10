package platform

import (
	"context"
	"strings"

	"github.com/opencenter-cloud/opencli-testbench/internal/layer"
)

// Kubernetes asks whether the cluster is a working cluster.
//
// Nothing here knows or cares what built it. That is the property worth
// protecting: the same assertions against OpenStack, VMware, bare metal and
// Kind mean the four results are comparable, and a provider-specific test suite
// is three chances to assert three different standards and call them all PASS.
func Kubernetes(ctx context.Context, r Runner, opts Options) []Check {
	var checks []Check

	// The API, polled against a deadline. Everything below is unanswerable
	// until this is true, so it returns rather than continuing — twelve
	// failures that all mean "there is no API" is a report nobody reads.
	var last Command
	reachable := waitFor(ctx, opts.apiReady(), func() bool {
		last = r.Run(ctx, "kubectl", "cluster-info")
		return last.OK()
	})
	_ = r.Write("diagnostics/kubernetes/cluster-info.txt", []byte(last.Stdout+last.Stderr))
	if !reachable {
		return append(checks, Check{
			Name: "Kubernetes API reachable", Layer: layer.Kubernetes, State: StateFail,
			Expected: "cluster-info answers within " + opts.apiReady().String(),
			Actual:   firstLine(last.Stderr), Command: last.String(),
			Cause: "no reachable Kubernetes API",
			Remediation: "check the kubeconfig points at this cluster and the API server " +
				"is up: kubectl cluster-info",
			Evidence: "diagnostics/kubernetes/cluster-info.txt",
		})
	}
	checks = append(checks, Check{
		Name: "Kubernetes API reachable", Layer: layer.Kubernetes, State: StatePass,
		Expected: "cluster-info answers", Command: last.String(),
	})

	// Evidence first, so a failure below has context beside it rather than a
	// second run's worth of guessing.
	for _, argv := range [][]string{
		{"kubectl", "get", "nodes", "-o", "wide"},
		{"kubectl", "get", "pods", "-A"},
		{"kubectl", "get", "deployments", "-A"},
		{"kubectl", "get", "pvc", "-A"},
		{"kubectl", "get", "events", "-A"},
	} {
		out := r.Run(ctx, argv...)
		_ = r.Write("diagnostics/kubernetes/"+argv[2]+".txt", []byte(out.Stdout+out.Stderr))
	}

	checks = append(checks, nodesReady(ctx, r, opts))
	checks = append(checks, podsStarting(ctx, r)...)
	checks = append(checks, claimsBound(ctx, r)...)
	checks = append(checks, dnsUp(ctx, r, opts))
	return checks
}

// nodesReady: "the API answered" is not health. An API server answers perfectly
// well while every node it knows about is NotReady.
func nodesReady(ctx context.Context, r Runner, opts Options) Check {
	ready := waitFor(ctx, opts.nodeReady(), func() bool {
		got := r.Run(ctx, "kubectl", "get", "nodes",
			"-o", "jsonpath={.items[*].status.conditions[?(@.type==\"Ready\")].status}")
		statuses := strings.Fields(got.Stdout)
		if len(statuses) == 0 {
			return false
		}
		for _, status := range statuses {
			if status != "True" {
				return false
			}
		}
		return true
	})
	if ready {
		return Check{Name: "all nodes Ready", Layer: layer.Kubernetes, State: StatePass,
			Expected: "every node Ready"}
	}
	state := r.Run(ctx, "kubectl", "get", "nodes")
	return Check{
		Name: "all nodes Ready", Layer: layer.Kubernetes, State: StateFail,
		Expected: "every node Ready within " + opts.nodeReady().String(),
		Actual:   firstLine(state.Stdout), Command: state.String(),
		Cause: "nodes did not become Ready",
		Remediation: "kubectl describe node <name> — a NotReady node is usually kubelet, " +
			"the container runtime, or the CNI, in that order",
		Evidence: "diagnostics/kubernetes/nodes.txt",
	}
}

// podsStarting: CrashLoopBackOff and ImagePullBackOff are the two states that
// mean something is actually wrong rather than merely slow.
func podsStarting(ctx context.Context, r Runner) []Check {
	stuck := r.Run(ctx, "kubectl", "get", "pods", "-A",
		"--field-selector=status.phase!=Running,status.phase!=Succeeded", "--no-headers")

	var checks []Check
	for _, line := range strings.Split(strings.TrimSpace(stuck.Stdout), "\n") {
		if strings.Contains(line, "CrashLoopBackOff") || strings.Contains(line, "ImagePullBackOff") {
			checks = append(checks, Check{
				Name: "pod " + podName(line) + " can start", Layer: layer.Kubernetes,
				State:    StateFail,
				Expected: "no pod stuck in a back-off state",
				Actual:   strings.TrimSpace(line), Command: stuck.String(),
				Cause:       "a pod cannot start",
				Remediation: "kubectl -n <namespace> describe pod <name>",
				Evidence:    "diagnostics/kubernetes/pods.txt",
			})
		}
	}
	if len(checks) == 0 {
		return []Check{{Name: "no pods in back-off", Layer: layer.Kubernetes, State: StatePass,
			Expected: "no CrashLoopBackOff or ImagePullBackOff"}}
	}
	return checks
}

// podName pulls NAMESPACE/NAME out of a `kubectl get pods -A` line so the check
// has a name worth reading in a list of twenty.
func podName(line string) string {
	fields := strings.Fields(line)
	if len(fields) >= 2 {
		return fields[0] + "/" + fields[1]
	}
	return "unknown"
}

// claimsBound: a claim that never binds hangs everything that mounts it, and
// the pod-level symptom is a pending pod with no obvious reason.
func claimsBound(ctx context.Context, r Runner) []Check {
	pvcs := r.Run(ctx, "kubectl", "get", "pvc", "-A", "--no-headers")

	var checks []Check
	for _, line := range strings.Split(strings.TrimSpace(pvcs.Stdout), "\n") {
		if strings.Contains(line, "Pending") {
			checks = append(checks, Check{
				Name: "claim " + podName(line) + " bound", Layer: layer.Kubernetes,
				State:    StateFail,
				Expected: "every PersistentVolumeClaim Bound",
				Actual:   strings.TrimSpace(line), Command: pvcs.String(),
				Cause: "a claim never bound",
				Remediation: "kubectl get storageclass — an unbound claim usually means no " +
					"default StorageClass or no provisioner running",
			})
		}
	}
	if len(checks) == 0 {
		return []Check{{Name: "all claims Bound", Layer: layer.Kubernetes, State: StatePass,
			Expected: "no Pending PersistentVolumeClaim"}}
	}
	return checks
}

// dnsUp, checked directly. Everything above can be green while name resolution
// is broken, and then every service-to-service call fails with a message about
// a host nobody recognises.
//
// Polled, like the nodes, and not asked once.
//
// Asked once, this reported a brand-new Kind cluster as having no cluster DNS
// twenty-five seconds after it was created — CoreDNS was still pulling. Inside
// the lifecycle that never showed, because phase 13 runs after a full deploy
// and everything has long settled by then; pointed at a cluster that has just
// come up, a single shot fails on almost every run. A check that cries wolf on
// a healthy cluster is worse than no check, because the next real failure is
// the one somebody waves away.
//
// Two names, too. CoreDNS is the common answer and kube-dns is the label every
// distribution agrees on, so a cluster whose deployment is named differently is
// found by the label rather than reported as having no DNS at all.
func dnsUp(ctx context.Context, r Runner, opts Options) Check {
	var byName Command
	ready := waitFor(ctx, opts.nodeReady(), func() bool {
		byName = r.Run(ctx, "kubectl", "-n", "kube-system",
			"get", "deployment", "coredns", "-o", "jsonpath={.status.readyReplicas}")
		if replicas := strings.TrimSpace(byName.Stdout); replicas != "" && replicas != "0" {
			return true
		}
		byLabel := r.Run(ctx, "kubectl", "-n", "kube-system", "get", "pods",
			"-l", "k8s-app=kube-dns", "--field-selector=status.phase=Running",
			"--no-headers")
		return strings.TrimSpace(byLabel.Stdout) != ""
	})
	if !ready {
		return Check{
			Name: "cluster DNS running", Layer: layer.Kubernetes, State: StateFail,
			Expected: "CoreDNS ready within " + opts.nodeReady().String(),
			Actual:   "no ready replicas and no running kube-dns pod",
			Command:  byName.String(), Cause: "cluster DNS is not running",
			Remediation: "kubectl -n kube-system get pods -l k8s-app=kube-dns",
		}
	}
	return Check{Name: "cluster DNS running", Layer: layer.Kubernetes, State: StatePass,
		Expected: "CoreDNS has ready replicas"}
}
