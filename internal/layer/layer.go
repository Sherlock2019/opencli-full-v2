// Package layer names which part of the stack a result belongs to.
//
// The bench used to answer "did the VMware run pass" with one verdict. That
// question has at least two answers underneath it — did VMware build the
// machines, and did Kubernetes come up healthy on them — and blending them
// costs the reader the only thing they actually wanted to know: whose problem
// it is.
//
// The cost of not having this is visible in classifyDeployFailure, which reads
// command output looking for phrases like "no space left on device" to guess
// whether a failure was the environment or the product. That guess exists
// because the layers were blended. Scored apart, most of it is answered by
// construction: the provider either returned zero or it did not, and the health
// checks either passed or they did not.
//
// A separate package, and a tiny one, because both internal/e2e and
// internal/platform need it and neither may import the other.
package layer

// Layer is the part of the stack a finding or a check belongs to.
type Layer string

const (
	// CLI is the binary under test as a program: version, command tree, flag
	// parsing, configuration handling, artifact generation. Nothing has been
	// deployed yet.
	CLI Layer = "CLI"

	// Provider is infrastructure. Machines, networks, volumes, and the
	// provider API that was asked for them. A Provider failure means nothing
	// was built to run Kubernetes on.
	Provider Layer = "Provider"

	// Kubernetes is the cluster itself: API reachable, nodes Ready, pods able
	// to start, claims bound, DNS resolving. Provider PASS with Kubernetes
	// FAIL is the interesting case — the machines exist and the cluster on top
	// of them is broken.
	Kubernetes Layer = "Kubernetes"

	// Platform is what openCenter installs above Kubernetes: Flux, operators,
	// the enabled services, and a real application proving the whole stack
	// carries traffic.
	Platform Layer = "Platform"

	// Bench is the harness. A Bench failure is never a verdict on the product,
	// and a release gate that treats it as one blocks good builds.
	Bench Layer = "Test Bench"
)

// Order is the layers bottom-up, which is the order a reader wants them in: the
// first one that failed is the one to look at, and everything above it is
// usually a consequence rather than a second problem.
var Order = []Layer{CLI, Provider, Kubernetes, Platform, Bench}

// Valid reports whether l is one of the known layers.
func (l Layer) Valid() bool {
	for _, known := range Order {
		if l == known {
			return true
		}
	}
	return false
}

func (l Layer) String() string { return string(l) }

// Blames reports whether a failure at this layer is the product's fault by
// default. Bench is not: a harness defect says nothing about openCenter.
//
// Deliberately not a claim about any individual finding — a finding carries its
// own Category for that. This answers the coarser question the release board
// asks when it colours a row.
func (l Layer) Blames() bool { return l != Bench }
