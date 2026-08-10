package platform

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/opencenter-cloud/opencli-testbench/internal/layer"
)

// Smoke deploys a real application and calls it through its service.
//
// A real application, not a pod that sleeps: the point is to exercise
// scheduling, image pull, service discovery, DNS and in-cluster networking, and
// a sleeping pod proves only the first two.
func Smoke(ctx context.Context, r Runner, opts Options) []Check {
	namespace := opts.namespace()

	// Deferred, not placed at the end. A smoke test that returns early on a
	// failure is exactly the case where the namespace is most likely to be left
	// behind, and a leaked namespace is a cleanup failure attributed to the
	// product.
	defer cleanup(r, namespace)

	if out := r.Run(ctx, "kubectl", "create", "namespace", namespace); !out.OK() &&
		!strings.Contains(out.Stderr, "already exists") {
		return []Check{{
			Name: "smoke namespace", Layer: layer.Platform, State: StateFail,
			Expected: "a namespace", Actual: firstLine(out.Stderr), Command: out.String(),
			Cause:       "the cluster rejected a namespace",
			Remediation: "kubectl auth can-i create namespace",
		}}
	}

	create := r.Run(ctx, "kubectl", "-n", namespace,
		"create", "deployment", "smoke",
		"--image=registry.k8s.io/e2e-test-images/agnhost:2.47",
		"--", "/agnhost", "netexec", "--http-port=8080")
	if !create.OK() {
		return []Check{{
			Name: "smoke deployment created", Layer: layer.Platform, State: StateFail,
			Expected: "a running deployment", Actual: firstLine(create.Stderr),
			Command: create.String(), Cause: "the cluster rejected a deployment",
		}}
	}

	checks := []Check{{Name: "smoke deployment created", Layer: layer.Platform,
		State: StatePass, Expected: "a deployment"}}

	ready := waitFor(ctx, opts.appReady(), func() bool {
		got := r.Run(ctx, "kubectl", "-n", namespace,
			"get", "deployment", "smoke", "-o", "jsonpath={.status.readyReplicas}")
		return strings.TrimSpace(got.Stdout) == "1"
	})
	if !ready {
		describe := r.Run(ctx, "kubectl", "-n", namespace, "describe", "pods")
		_ = r.Write("diagnostics/smoke/pods.txt", []byte(describe.Stdout+describe.Stderr))
		return append(checks, Check{
			Name: "smoke application ready", Layer: layer.Platform, State: StateFail,
			Expected: "1 ready replica within " + opts.appReady().String(), Actual: "0",
			Cause:       "the workload could not be scheduled, pulled or started",
			Remediation: "kubectl -n " + namespace + " describe pods",
			Evidence:    "diagnostics/smoke/pods.txt",
		})
	}
	checks = append(checks, Check{Name: "smoke application ready", Layer: layer.Platform,
		State: StatePass, Expected: "1 ready replica"})

	if out := r.Run(ctx, "kubectl", "-n", namespace,
		"expose", "deployment", "smoke", "--port=8080"); !out.OK() {
		return append(checks, Check{
			Name: "smoke service created", Layer: layer.Platform, State: StateFail,
			Expected: "a service", Actual: firstLine(out.Stderr), Command: out.String(),
			Cause: "service creation failed",
		})
	}

	checks = append(checks, reachable(ctx, r, opts, namespace))
	return checks
}

// reachable calls the application from inside the cluster, through its service
// name. This is the assertion that covers DNS and service networking at once —
// the two things a deployment being Ready does not prove.
func reachable(ctx context.Context, r Runner, opts Options, namespace string) Check {
	var probe Command
	ok := waitFor(ctx, opts.probeReady(), func() bool {
		probe = r.Run(ctx, "kubectl", "-n", namespace,
			"run", "smoke-probe-"+fmt.Sprint(time.Now().UnixNano()%100000),
			"--rm", "-i", "--restart=Never",
			// busybox rather than agnhost, because agnhost is a server and this
			// end of the conversation needs a client. Its subcommand list has
			// netexec, nettest and connect — connect opens a TCP socket and
			// stops there, and there is no HTTP client anywhere in the image.
			//
			// The probe asked it for `client` for two minutes and was told
			//
			//     Error: unknown command "client" for "app"
			//
			// on every attempt, after which the bench reported that in-cluster
			// DNS and service networking were broken and filed it as a product
			// defect against openCenter. The cluster was fine each time. Before
			// that the argument was `/agnhost client`, which `kubectl run`
			// appends to the entrypoint rather than replacing it — so the probe
			// was asking a server to be a client, twice over.
			//
			// Same registry as agnhost, so this adds no new dependency, and
			// wget makes the assertion a real HTTP round trip rather than a
			// bare TCP connect: DNS for the service name, routing through the
			// ClusterIP, and the application answering on the other side.
			"--image=registry.k8s.io/e2e-test-images/busybox:1.36.1-1",
			"--command", "--", "wget", "-q", "-T", "5", "-O", "-",
			"http://smoke:8080/echo?msg=opencenter")
		return strings.Contains(probe.Stdout, "opencenter")
	})
	_ = r.Write("diagnostics/smoke/probe.txt", []byte(probe.Stdout+probe.Stderr))

	if !ok {
		return Check{
			Name: "application reachable through its service", Layer: layer.Platform,
			State:    StateFail,
			Expected: "http://smoke:8080/echo returns the message sent",
			Actual:   firstLine(probe.Stdout + probe.Stderr), Command: probe.String(),
			Cause:       "in-cluster DNS or service networking is not working",
			Remediation: "kubectl -n " + namespace + " get endpoints smoke",
			Evidence:    "diagnostics/smoke/probe.txt",
		}
	}
	return Check{Name: "application reachable through its service", Layer: layer.Platform,
		State: StatePass, Expected: "an HTTP round trip through the service name"}
}

// cleanup removes the smoke namespace whatever happened.
func cleanup(r Runner, namespace string) {
	// A fresh context: the caller's may already be cancelled, and cleanup that
	// gives up because somebody pressed Ctrl-C is cleanup that never happens.
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	r.Run(ctx, "kubectl", "delete", "namespace", namespace,
		"--ignore-not-found", "--wait=false")
}
