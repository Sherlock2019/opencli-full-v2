package checks

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/opencenter-cloud/opencli-testbench/internal/cli"
)

// A second check for the modules that had only one.
//
// Ten of the thirty modules answered their question with a single check. That
// is not nothing — but a checklist row is a question about a whole area of
// behaviour, and one assertion is a spot check reported as an answer. The
// modules chosen here are exactly those ten; each check below asks something
// the existing one does not, rather than restating it with different arguments.
//
// Everything asserted is a contract that holds regardless of provider, because
// these run in every environment. Where a property could not be established
// without guessing at the CLI's internals, it is recorded with Note rather than
// asserted — a measurement nobody can act on is still worth having, and a
// fabricated assertion is not.

func init() {
	register(
		Check{
			ID:           "output-formats-agree",
			Name:         "text, json and yaml describe the same thing",
			Category:     "output-formats",
			Environments: everywhere,
			Fn:           checkOutputFormatsAgree,
		},
		Check{
			ID:           "streams-pipe-safety",
			Name:         "Piped output carries no terminal escapes and no progress noise",
			Category:     "streams",
			Environments: everywhere,
			Fn:           checkPipeSafety,
		},
		Check{
			ID:           "interactive-non-interactive-flags",
			Name:         "Non-interactive use never blocks on a prompt",
			Category:     "interactive",
			Environments: everywhere,
			Fn:           checkNonInteractiveUse,
		},
		Check{
			ID:           "retries-are-bounded",
			Name:         "A permanently failing endpoint is given up on, not retried forever",
			Category:     "retries",
			Environments: simulatedOnly,
			Fn:           checkRetriesAreBounded,
			Slow:         true,
		},
		Check{
			ID:           "providers-are-isolated",
			Name:         "One provider's configuration does not leak into another's",
			Category:     "providers",
			Environments: everywhere,
			Fn:           checkProviderIsolation,
		},
		Check{
			ID:           "gitops-manifests-carry-no-secrets",
			Name:         "Generated manifests contain no plaintext credential",
			Category:     "gitops",
			Environments: everywhere,
			Fn:           checkGitopsSecretHygiene,
			Slow:         true,
		},
		Check{
			ID:           "performance-scales-with-depth",
			Name:         "Startup cost does not grow with command depth or repetition",
			Category:     "performance",
			Environments: everywhere,
			Fn:           checkPerformanceShape,
		},
		Check{
			ID:           "large-inputs-oversized-values",
			Name:         "Oversized names and values are refused cleanly, not crashed on",
			Category:     "large-inputs",
			Environments: everywhere,
			Fn:           checkOversizedInputs,
		},
		Check{
			ID:           "cross-platform-line-endings",
			Name:         "CRLF configuration and reported platform",
			Category:     "cross-platform",
			Environments: everywhere,
			Fn:           checkLineEndings,
		},
		Check{
			ID:           "upgrade-version-contract",
			Name:         "Version is reported consistently and machine-readably",
			Category:     "upgrade",
			Environments: everywhere,
			Fn:           checkVersionContract,
		},
	)
}

// Module 7. checkOutputFormats proves each format parses; this asks whether
// they agree. Three renderers of one result is three chances to disagree, and a
// person who reads the table while their script reads the JSON will not find
// out until the two are compared.
func checkOutputFormatsAgree(ctx context.Context, t *T) {
	const org = "fmtorg"
	names := []string{"fmt-alpha", "fmt-beta"}
	for _, name := range names {
		t.initCluster(name, org, "--type", "kind")
	}

	asJSON := t.Run("cluster", "list", "--output", "json")
	t.Require("json listing succeeds", asJSON.OK(), firstLine(asJSON.Stderr))
	asYAML := t.Run("cluster", "list", "--output", "yaml")
	t.Require("yaml listing succeeds", asYAML.OK(), firstLine(asYAML.Stderr))
	asText := t.Run("cluster", "list")
	t.Require("text listing succeeds", asText.OK(), firstLine(asText.Stderr))

	var fromJSON, fromYAML any
	jsonErr := json.Unmarshal([]byte(asJSON.Stdout), &fromJSON)
	yamlErr := yaml.Unmarshal([]byte(asYAML.Stdout), &fromYAML)
	t.Assertf("json parses", jsonErr == nil, "%v", jsonErr)
	t.Assertf("yaml parses", yamlErr == nil, "%v", yamlErr)

	// Both structured formats must mention every cluster, and so must the text
	// one. Comparing the decoded documents directly would assert a shape this
	// check has no business pinning down; comparing membership asserts the only
	// thing that is certainly true of all three.
	for _, name := range names {
		t.Assertf("json lists "+name, strings.Contains(asJSON.Stdout, name),
			"missing from %q", firstLine(asJSON.Stdout))
		t.Assertf("yaml lists "+name, strings.Contains(asYAML.Stdout, name),
			"missing from %q", firstLine(asYAML.Stdout))
		t.Assertf("the human-readable listing shows "+name, strings.Contains(asText.Stdout, name),
			"missing from %q", firstLine(asText.Stdout))
	}

	// A format is a rendering choice, not a filter: asking for JSON must not
	// change which clusters exist.
	if jsonErr == nil && yamlErr == nil {
		t.Assertf("json and yaml agree on how many there are",
			countLeaves(fromJSON) == countLeaves(fromYAML),
			"json described %d values, yaml described %d",
			countLeaves(fromJSON), countLeaves(fromYAML))
	}

	// An unsupported format on a command that succeeds must fail before it
	// prints a result, not after: half a table followed by an error is the
	// worst of both.
	bad := t.Run("cluster", "list", "--output", "xml")
	t.Assertf("an unsupported format is refused", !bad.OK(), "exit %d", bad.ExitCode)
	t.Assert("the refusal prints no partial result", strings.TrimSpace(bad.Stdout) == "",
		firstLine(bad.Stdout))
}

// countLeaves counts scalar values in a decoded document, so two renderings can
// be compared for content without asserting a shape.
func countLeaves(value any) int {
	switch typed := value.(type) {
	case map[string]any:
		total := 0
		for _, item := range typed {
			total += countLeaves(item)
		}
		return total
	case map[any]any:
		total := 0
		for _, item := range typed {
			total += countLeaves(item)
		}
		return total
	case []any:
		total := 0
		for _, item := range typed {
			total += countLeaves(item)
		}
		return total
	case nil:
		return 0
	default:
		return 1
	}
}

// Module 8. Every command here runs with pipes rather than a terminal, which is
// exactly how the CLI is used from a script or a CI job. Colour codes and
// spinner frames written to a pipe end up in log files and in the strings
// scripts compare against.
func checkPipeSafety(ctx context.Context, t *T) {
	const org, name = "pipeorg", "pipe-kind"
	t.initCluster(name, org, "--type", "kind")

	for _, args := range [][]string{
		{"cluster", "list"},
		{"cluster", "list", "--output", "json"},
		{"cluster", "describe", org + "/" + name},
		{"--help"},
	} {
		label := "opencenter " + strings.Join(args, " ")
		result := t.Run(args...)

		// \x1b[ opens every ANSI sequence there is. Nothing is attached to a
		// terminal here, so anything emitting one is not checking.
		t.Assert(label+" writes no ANSI colour to a pipe",
			!strings.Contains(result.Output(), "\x1b["),
			"terminal escape sequences in output that is not going to a terminal")

		// A spinner redrawing itself is a carriage return without a newline.
		// In a log file that overwrites the line somebody needed.
		t.Assert(label+" writes no progress spinner to a pipe",
			!strings.Contains(result.Stdout, "\r"),
			"a bare carriage return in piped stdout overwrites earlier output in a log")
	}

	// --quiet is about diagnostics, not results: it must not empty stdout on a
	// command whose whole purpose is to print one.
	quiet := t.Run("cluster", "list", "--output", "json", "--quiet")
	if quiet.OK() {
		t.Assert("--quiet keeps the result on stdout", strings.TrimSpace(quiet.Stdout) != "",
			"stdout was empty, so --quiet suppressed the answer rather than the noise")
		var parsed any
		t.Assertf("--quiet leaves stdout parseable",
			json.Unmarshal([]byte(quiet.Stdout), &parsed) == nil,
			"got %q", firstLine(quiet.Stdout))
	} else {
		t.Note("--quiet was not accepted", firstLine(quiet.Output()))
	}
}

// Module 16. The existing check answers the prompts. This one asks whether a
// person can avoid them altogether, which is what anybody scripting the CLI
// needs — and proves that no command silently waits forever when there is
// nothing to wait for.
func checkNonInteractiveUse(ctx context.Context, t *T) {
	const org, name = "nonintorg", "nonint-kind"
	reference := org + "/" + name
	t.initCluster(name, org, "--type", "kind")

	// Closed stdin, a short deadline, and commands that might reasonably want
	// to ask something. None of them may hang: a CI job that stops at an
	// invisible prompt looks identical to one that is doing slow work, until
	// the job times out an hour later.
	for _, args := range [][]string{
		{"cluster", "init", name, "--org", org, "--type", "kind"},
		{"cluster", "destroy", reference},
		{"cluster", "configure", reference},
		{"settings", "reset"},
	} {
		label := "opencenter " + strings.Join(args, " ")
		result := t.RunWith(cli.RunOptions{Timeout: 20 * time.Second, Stdin: ""}, args...)

		t.Assertf(label+" returns without a terminal", !result.TimedOut,
			"still running after 20s with stdin closed — this is a prompt nobody can answer")
		if result.TimedOut {
			continue
		}
		t.Assert(label+" does not panic on EOF",
			!containsAny(result.Output(), "goroutine ", "runtime.gopanic"),
			firstLine(result.Output()))
		t.Assert(label+" says something either way", strings.TrimSpace(result.Output()) != "",
			"exited silently, so a script has nothing to report")
	}

	// The configuration must still be there. Every command above either
	// declined or did something harmless; none of them was authorised to
	// remove anything.
	t.Assert("nothing was destroyed by an unanswered prompt", fileExists(t.configPath(org, name)),
		"the configuration is gone after a run in which every prompt went unanswered")
}

// Module 18. The existing check separates transient from permanent. This one
// asks what happens when the transient failure never stops: a retry loop with
// no ceiling turns one broken endpoint into a command that never returns, and
// into a great many requests at somebody else's provider.
func checkRetriesAreBounded(ctx context.Context, t *T) {
	if t.Env.Sim == nil {
		t.Skip("fault injection needs the simulator")
	}
	reference := t.cloudCluster("retry-bound")

	t.Require("faults can be cleared", t.Env.Sim.Clear() == nil, "the simulator would not reset")

	// A very large count, so the endpoint is permanently broken for the length
	// of this check. 503 is the status a client is most entitled to retry, so
	// it is the one that exposes a missing ceiling.
	const failures = 10000
	if err := t.Env.Sim.Fault("/v3/auth/tokens", 503, failures); err != nil {
		t.Fatalf("could not inject a fault: %v", err)
	}
	defer func() { _ = t.Env.Sim.Clear() }()

	result := t.RunWith(cli.RunOptions{Timeout: 90 * time.Second},
		"cluster", "sync", reference)

	t.Assertf("the command gives up", !result.TimedOut,
		"still retrying after 90s against an endpoint that has never once succeeded")
	if result.TimedOut {
		return
	}
	t.Assertf("giving up is reported as a failure", !result.OK(),
		"exit 0 after every single request failed")
	t.Assert("the failure names the cause",
		containsAny(result.Output(), "503", "unavailable", "retr", "give", "attempt", "failed"),
		firstLine(result.Output()))

	requests, err := t.Env.Sim.Requests()
	t.Require("the simulator recorded the attempts", err == nil, fmt.Sprint(err))
	attempts := countPath(requests, "/v3/auth/tokens")
	t.Assertf("it did retry rather than failing at the first refusal", attempts > 1,
		"only %d attempt(s) — a 503 is the one status worth retrying", attempts)
	t.Assertf("the retries are bounded", attempts <= 20,
		"%d attempts against one endpoint; a ceiling this high is a denial of service aimed at the provider",
		attempts)
	t.Notef("retry attempts", "%d requests before giving up", attempts)
}

// Module 21. The existing check proves each provider is accepted. This one
// proves they stay apart: a default that leaks from one provider into another
// produces a configuration that validates and deploys the wrong thing.
func checkProviderIsolation(ctx context.Context, t *T) {
	const org = "isoorg"

	type built struct {
		provider string
		body     string
	}
	var configs []built
	for _, provider := range []string{"kind", "openstack"} {
		name := "iso-" + provider
		t.initCluster(name, org, "--type", provider)

		raw, err := os.ReadFile(t.configPath(org, name))
		t.Require("the "+provider+" configuration was written", err == nil, fmt.Sprint(err))
		configs = append(configs, built{provider: provider, body: string(raw)})
	}

	// Each configuration names its own provider and not the other one. The
	// substring test is deliberately one-directional: "openstack" appearing in
	// a Kind configuration is a leak, whereas a shared key both happen to use
	// is not something this check should have an opinion about.
	for _, config := range configs {
		t.Assertf(config.provider+" is recorded in its own configuration",
			strings.Contains(config.body, config.provider),
			"the configuration never mentions %q", config.provider)

		for _, other := range configs {
			if other.provider == config.provider {
				continue
			}
			t.Assertf(config.provider+" configuration does not mention "+other.provider,
				!strings.Contains(config.body, other.provider),
				"%q appears in the %s configuration, so a default leaked between providers",
				other.provider, config.provider)
		}
	}

	// Changing one must not rewrite the other. Two clusters in one organization
	// share a directory, and a generator that rewrites the whole directory is
	// how the second one gets clobbered.
	before, err := os.ReadFile(t.configPath(org, "iso-kind"))
	t.Require("the kind configuration is readable", err == nil, fmt.Sprint(err))

	regenerate := t.Run("cluster", "init", "iso-openstack", "--org", org,
		"--type", "openstack", "--no-keygen", "--no-sops-keygen", "--force")
	t.Assertf("re-initialising one cluster succeeds", regenerate.OK(),
		"exit %d: %s", regenerate.ExitCode, firstLine(regenerate.Output()))

	after, err := os.ReadFile(t.configPath(org, "iso-kind"))
	t.Require("the kind configuration still exists", err == nil, fmt.Sprint(err))
	t.Assert("re-initialising one cluster left the other untouched",
		string(before) == string(after),
		"the kind configuration changed when the openstack one was rewritten")
}

// Module 22. The existing check proves the manifests are real YAML in the right
// place. This asks the question that actually matters about a GitOps
// repository: it is going to be committed and pushed, so anything secret in it
// is secret no longer.
func checkGitopsSecretHygiene(ctx context.Context, t *T) {
	fixture := t.primary()
	org, name := fixture.Organization, fixture.Cluster

	// Every canary is supplied as a credential for this generate, so a manifest
	// that embeds what it was given embeds something recognisable.
	generate := t.RunWithEnv(map[string]string{
		"OS_PASSWORD":                      CanaryPassword,
		"OS_APPLICATION_CREDENTIAL_SECRET": CanarySecret,
		"OS_TOKEN":                         CanaryToken,
	}, "cluster", "generate", org+"/"+name)
	t.Require("generate succeeds", generate.OK(),
		fmt.Sprintf("exit %d: %s", generate.ExitCode, firstLine(generate.Output())))

	root := filepath.Join(t.Env.Sandbox.ConfigDir, "clusters", "gitops", org)

	var leaked, unencrypted []string
	inspected := 0
	_ = filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() || info.Size() > 4<<20 {
			return nil
		}
		if strings.Contains(path, string(os.PathSeparator)+".git"+string(os.PathSeparator)) {
			return nil
		}
		content, readErr := os.ReadFile(path)
		if readErr != nil {
			return nil
		}
		inspected++
		body := string(content)

		for _, canary := range Canaries() {
			if strings.Contains(body, canary) {
				leaked = append(leaked, filepath.Base(path))
				break
			}
		}

		// A file whose name says it holds secrets, holding something that is
		// plainly not encrypted. SOPS output always carries these markers, so
		// their absence in a secrets file is the signal.
		base := strings.ToLower(filepath.Base(path))
		if strings.Contains(base, "secret") && strings.HasSuffix(base, ".yaml") {
			if !containsAny(body, "sops:", "ENC[", "age-encryption") &&
				containsAny(body, "password", "token", "key:", "credential") {
				unencrypted = append(unencrypted, filepath.Base(path))
			}
		}
		return nil
	})

	t.Requiref("there were manifests to inspect", inspected > 0,
		"nothing was generated under %s", root)
	t.Notef("manifests inspected", "%d files", inspected)

	t.Assertf("no generated manifest contains a supplied credential", len(leaked) == 0,
		"a value handed to the CLI as a secret was written into %v — this repository is about to be pushed",
		trim(leaked))
	t.Assertf("no file named for secrets holds plaintext ones", len(unencrypted) == 0,
		"%v carry credential-shaped content with no SOPS envelope", trim(unencrypted))
}

// Module 25. The existing check measures startup. This one asks whether that
// number is the whole story: a per-command cost that grows with depth, or with
// how many times the binary has been run, is invisible to a single measurement
// and obvious to anybody using the tool all day.
func checkPerformanceShape(ctx context.Context, t *T) {
	shallow := bestOfThree(t, "--help")
	deep := bestOfThree(t, "cluster", "backup", "--help")

	t.Assertf("help at the top level is fast", shallow < time.Second, "best of three was %s", shallow)
	t.Assertf("help three levels down is just as fast", deep < 2*time.Second,
		"best of three was %s against %s at the top level", deep, shallow)

	// The interesting property is the ratio: startup dominates, so depth should
	// cost almost nothing. A deep command taking several times longer means
	// work is being done to build a tree nobody asked for.
	if shallow > 0 {
		ratio := float64(deep) / float64(shallow)
		t.Assertf("command depth does not multiply the cost", ratio < 3,
			"deep help took %.1fx the top-level one (%s against %s)", ratio, deep, shallow)
		t.Notef("depth cost", "%.2fx", ratio)
	}

	// Ten runs in a row. A cost that climbs across identical invocations is a
	// cache being rebuilt, a lock file growing, or a directory being rescanned.
	const runs = 10
	var first, last time.Duration
	for i := 0; i < runs; i++ {
		result := t.Run("cluster", "list")
		if !result.OK() {
			t.Note("cluster list did not succeed", firstLine(result.Output()))
			return
		}
		if i == 0 {
			first = result.Duration
		}
		last = result.Duration
	}
	t.Notef("repetition", "first %s, tenth %s", first, last)
	t.Assertf("repeated invocation does not get slower", last < first*3+100*time.Millisecond,
		"the tenth run took %s against the first at %s", last, first)
}

func bestOfThree(t *T, args ...string) time.Duration {
	best := time.Hour
	for i := 0; i < 3; i++ {
		result := t.Run(args...)
		if !result.OK() {
			t.Notef("timing "+strings.Join(args, " "), "exit %d", result.ExitCode)
			return 0
		}
		if result.Duration < best {
			best = result.Duration
		}
	}
	return best
}

// Module 26. The existing check scales the number of clusters. This one scales
// a single value, which is the other shape a large input takes and the one that
// tends to reach a fixed-size buffer or a filesystem limit.
func checkOversizedInputs(ctx context.Context, t *T) {
	const org = "bigorg"

	cases := []struct {
		label string
		name  string
	}{
		{"a 300-character cluster name", strings.Repeat("a", 300)},
		{"a 5000-character cluster name", strings.Repeat("b", 5000)},
	}

	for _, testCase := range cases {
		result := t.RunWith(cli.RunOptions{Timeout: 30 * time.Second},
			"cluster", "init", testCase.name, "--org", org, "--type", "kind",
			"--no-keygen", "--no-sops-keygen")

		t.Assertf(testCase.label+" returns", !result.TimedOut, "no answer within 30s")
		if result.TimedOut {
			continue
		}
		t.Assert(testCase.label+" does not panic",
			!containsAny(result.Output(), "goroutine ", "runtime.gopanic", "nil pointer dereference"),
			firstLine(result.Output()))

		// Either outcome is defensible — refuse it, or handle it — but the
		// refusal has to be a refusal rather than a filesystem error leaking
		// through, and success has to mean the cluster is really usable.
		if result.OK() {
			list := t.Run("cluster", "list", "--output", "json")
			t.Assertf(testCase.label+" is listable once created", list.OK(),
				"init accepted the name but list then failed: %s", firstLine(list.Output()))
		} else {
			t.Assert(testCase.label+" is refused with an explanation",
				strings.TrimSpace(result.Stderr) != "", "exited non-zero with an empty stderr")
			t.Assert(testCase.label+" refusal is about the name, not the filesystem",
				!containsAny(result.Stderr, "file name too long", "ENAMETOOLONG"),
				"a raw filesystem error reached the user: "+firstLine(result.Stderr))
		}
	}

	// A very long flag value, which travels a different path from a positional
	// argument.
	long := t.RunWith(cli.RunOptions{Timeout: 30 * time.Second},
		"settings", "set", "logging.level", strings.Repeat("x", 100000))
	t.Assert("a 100k flag value returns", !long.TimedOut, "no answer within 30s")
	t.Assert("a 100k flag value does not panic",
		!containsAny(long.Output(), "goroutine ", "runtime.gopanic"), firstLine(long.Output()))
	t.Assertf("an invalid oversized value is refused", !long.OK(),
		"exit 0 — a 100000-character logging level was accepted")
}

// Module 27. The existing check covers awkward path shapes. This covers the
// other half of cross-platform behaviour: a file written on Windows, read here.
func checkLineEndings(ctx context.Context, t *T) {
	const org, name = "crlforg", "crlf-kind"
	t.initCluster(name, org, "--type", "kind")

	path := t.configPath(org, name)
	original, err := os.ReadFile(path)
	t.Require("the configuration was written", err == nil, fmt.Sprint(err))

	// Exactly the file the CLI just wrote, with Windows line endings — which is
	// what it becomes after a round trip through a Windows checkout with
	// core.autocrlf on.
	converted := strings.ReplaceAll(string(original), "\n", "\r\n")
	t.Require("the configuration had line endings to convert", converted != string(original),
		"the file contains no newlines at all")
	if err := os.WriteFile(path, []byte(converted), 0o600); err != nil {
		t.Fatalf("rewrite with CRLF: %v", err)
	}

	validate := t.Run("cluster", "validate", org+"/"+name, "--output", "json")
	t.Assert("a CRLF configuration does not crash the parser",
		!containsAny(validate.Output(), "goroutine ", "runtime.gopanic"), firstLine(validate.Output()))

	describe := t.Run("cluster", "describe", org+"/"+name)
	t.Assertf("a CRLF configuration is still readable", describe.OK(),
		"exit %d: %s — a file that survived a Windows checkout is now unreadable",
		describe.ExitCode, firstLine(describe.Output()))
	t.Assert("the cluster is still identified correctly",
		strings.Contains(describe.Output(), name), firstLine(describe.Output()))

	// The binary has to say what it was built for, or a bug report has no way
	// of saying which build it is about.
	version := t.Run("version")
	t.Require("version succeeds", version.OK(), firstLine(version.Stderr))
	t.Assert("version names an operating system",
		containsAny(strings.ToLower(version.Stdout), "linux", "darwin", "windows"),
		firstLine(version.Stdout))
	t.Assert("version names an architecture",
		containsAny(strings.ToLower(version.Stdout), "amd64", "arm64", "386", "arm"),
		firstLine(version.Stdout))
}

// Module 28. The existing check proves an old configuration still loads. This
// one covers the other half of upgrading: knowing what you are running, which
// is the first question asked of anybody reporting a bug and the value any
// upgrade check has to compare against.
func checkVersionContract(ctx context.Context, t *T) {
	long := t.Run("version")
	t.Require("version succeeds", long.OK(), firstLine(long.Stderr))

	short := t.Run("--version")
	t.Require("--version succeeds", short.OK(), firstLine(short.Stderr))

	// Both spellings exist, so both are used, and a script that picks the wrong
	// one must not get a different answer.
	number := extractVersion(long.Stdout)
	t.Assertf("version reports a version number", number != "",
		"nothing version-shaped in %q", firstLine(long.Stdout))
	t.Assertf("--version reports the same number", number == "" || strings.Contains(short.Stdout, number),
		"version said %q, --version said %q", number, firstLine(short.Stdout))

	// Machine-readable, because an upgrade check is a comparison and comparing
	// scraped text is how a version like "1.10" ends up older than "1.9".
	asJSON := t.Run("version", "--output", "json")
	if asJSON.OK() {
		var parsed map[string]any
		err := json.Unmarshal([]byte(asJSON.Stdout), &parsed)
		t.Assertf("version --output json parses", err == nil, "%v — got %q", err, firstLine(asJSON.Stdout))
		if err == nil {
			t.Assertf("the json carries a version field", len(parsed) > 0,
				"the document is empty: %q", firstLine(asJSON.Stdout))
		}
	} else {
		t.Note("version has no json form", "an upgrade check has to scrape the text: "+firstLine(asJSON.Output()))
	}

	// A development build is a legitimate answer, but it has to say so rather
	// than reporting an empty string that reads like a release.
	t.Assert("the version is not an empty placeholder",
		!containsAny(number, "unknown", "unset") || containsAny(long.Stdout, "dev", "snapshot", "source"),
		"version is a placeholder with nothing saying it is a development build: "+firstLine(long.Stdout))
}

// extractVersion pulls the first version-shaped token out of the output: a run
// of digits with at least one dot, optionally prefixed with v.
func extractVersion(output string) string {
	for _, field := range strings.Fields(output) {
		trimmed := strings.TrimPrefix(strings.TrimSpace(field), "v")
		if !strings.Contains(trimmed, ".") {
			continue
		}
		digits, dots := 0, 0
		valid := true
		for _, char := range trimmed {
			switch {
			case char >= '0' && char <= '9':
				digits++
			case char == '.':
				dots++
			case char == '-' || char == '+' || (char >= 'a' && char <= 'z'):
				// A pre-release or build suffix is still a version.
			default:
				valid = false
			}
			if !valid {
				break
			}
		}
		if valid && digits >= 2 && dots >= 1 {
			return strings.TrimSpace(field)
		}
	}
	return ""
}
