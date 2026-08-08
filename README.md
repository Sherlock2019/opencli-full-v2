# openCenter CLI Full cycle Test bench

## Last test run

Build tested: **`openCenter-cli-testDzoan` @ `e7b0ad3`** · 8 August 2026

| Test | Where | Result |
|---|---|---|
| **Full cycle** — 21 steps, build to teardown | this machine (Kind) | **PASS** — 1 warning |
| **Full cycle** — 4 configurations | GitHub Actions | **PASS** — no warnings |
| **Every command** — 30 groups | GitHub Actions | **FAIL** — 20 groups passed, 9 failed |

**The full cycle works.** openCenter-cli builds, creates a cluster definition,
validates it, generates its files, deploys a real Kubernetes cluster, proves it
healthy, runs an application on it, recovers from deliberate breakage, tears
everything down and leaves nothing behind. Every one of the 21 steps ran.

**The command-by-command test found 16 problems in the CLI.** They are written
up in [docs/findings/opencenter-cli-findings.md](docs/findings/opencenter-cli-findings.md)
— what you type, what happens, what should happen, and which to fix first.

The one that matters most: **answering "no" to a destroy prompt destroys the
cluster anyway.** Four more commands report success when they have failed —
an invalid provider type is accepted, an unknown subcommand returns success,
encrypting nothing reports success, and an unanswered prompt exits cleanly.

The single warning on the full cycle is the same problem as finding 5.1:
`cluster generate --render-only` writes 120 files. A preview should write
nothing.

**None of these are faults in this bench.** A failing command test means the
bench is doing its job. The full cycle passing and the command test failing is
the correct picture of this build: it can stand a platform up and take it down,
and several individual commands do not behave as documented.

---

One button that takes the [openCenter CLI](https://github.com/opencenter-cloud/openCenter-cli)
from "is this machine ready?" to "here is the report", running thirty test
modules in order against the real binary.

```bash
./start.sh
```

That builds the bench, opens a console on <http://127.0.0.1:7676>, and checks
your prerequisites before you press anything.

<!-- The console is laid out like an editor on purpose: activity bar, side bar,
     tabbed editor, problems panel, status bar. Anyone who has used VS Code
     already knows where to look for the thing that failed. -->

---

## The front screen

```
Full openCenter CLI Test

This workflow checks the test machine, verifies tools and credentials,
runs all 30 test modules in order, performs a real disposable deployment,
cleans up resources and creates a complete report.

            [ Start Full A-to-Z Test ]

Estimated time        about 3 minutes
Real infrastructure   required for Module 29
Automatic cleanup     enabled
Current status        Not started
```

That is the whole front screen. The thirty-row catalogue is still there, under
**Advanced → Test catalogue**, because someone opening this for the first time
wants to start a test, not read a specification.

Headless, the same thing:

```bash
bin/bench run full --source /path/to/openCenter-cli
```

---

## What runs, and in what order

Five phases, thirty modules. The order is the checklist's and is not negotiable
— a module is never moved because it would be quicker somewhere else.

| Phase | Modules |
|---|---|
| **0 · Preflight** | not a module: machine, tools, credentials, workspace |
| **1 · CLI foundation** | 1 Installation · 2 Commands · 3 Arguments and flags · 4 Help · 5 Successful results · 6 Errors · 7 Output formats · 8 stdout and stderr · 9 Configuration · 10 File handling |
| **2 · Safety, providers, integrations** | 11 Security · 12 Authentication · 13 API communication · 14 External tools · 15 Dry run · 16 Interactive prompts · 17 Cancellation · 18 Retries · 19 Idempotency |
| **3 · Lifecycle and release** | 20 Lifecycle · 21 Provider support · 22 GitOps files · 23 Secrets · 24 Plugins · 25 Performance · 26 Large inputs · 27 Cross-platform · 28 Upgrade · 29 Real environment |
| **4 · Cleanup and report** | 30 Cleanup, then HTML, JSON, Markdown, JUnit XML and CSV |

Modules hand work to each other rather than each building its own world.
Module 5 creates the cluster configuration; 19 generates against it twice and
compares; 20 runs the whole journey on it; 22 validates what it produced; 30
removes it and then checks it is gone.

The workflow stops at a blocking module's failure and says so. Everything not
executed is reported as blocked, locked, skipped or not-run — never as a pass,
in any of the five formats.

---

## Running one thing at a time

Every command has a Run button in **Commands**, with the real terminal output
underneath and the shell equivalent above it, so the printed line and the
output beside it are the same thing.

```bash
bin/bench run full                    # the whole workflow
bin/bench run full --quick            # skip the checks measured in minutes
bin/bench preflight                   # read-only prerequisite probes
bin/bench credentials check           # do the configured credentials work
bin/bench runs                        # previous runs
bin/bench report <run-id>             # a previous run's report
bin/bench cleanup <run-id>            # what a run left, and how to remove it

bin/bench run --env sim               # advanced: one environment
bin/bench run --env sim --category api
bin/bench list                        # advanced: coverage matrix
bin/bench sim                         # advanced: the simulator on its own
```

`bench run full` exits non-zero when a module fails or a question goes
unanswered, so it drops into CI unchanged.

---

## Reports

Every run writes five files into `artifacts/runs/<run-id>/reports/`:

| File | For |
|---|---|
| `report.html` | reading and attaching — one self-contained file, no network |
| `results.csv` | a spreadsheet, a diff, a `grep` — one row per assertion |
| `report.md` | pasting into a ticket |
| `report.json` | anything programmatic |
| `junit.xml` | CI |

The CSV has a row for every module, including the ones that did not run: a row
saying `blocked, sops missing` is the point. Download it from the console, or
from `/api/export/<run-id>/results.csv`.

---

## The four far ends

| Environment | Far end | Cost | Gate |
|---|---|---|---|
| **local** | binary alone | free | — |
| **sim** | an OpenStack the bench runs itself | free | — |
| **flex** | a real Rackspace FLEX project | reads a real account | approval + `OPENCLI_ALLOW_MUTATE=1` to deploy |
| **kind** | a real Kubernetes cluster in containers | free | approval + `OPENCLI_ALLOW_MUTATE=1` |

The A-to-Z workflow uses **sim** throughout, which is what makes
authentication, API communication and retries answerable in a run that costs
nothing and touches no account. Module 29 gets its own world.

The simulator is a real HTTP server speaking Keystone, Nova, Glance, Neutron,
Cinder and Swift. The CLI authenticates, discovers and validates for real — the
same code path, the same HTTP client, the same parsing — only the far end is
fabricated. It can also be told to misbehave: 401, 403, 409, 429, 500, 503,
JSON that does not parse, or a request that stalls until the client gives up.
Those are the cases a healthy account will never show you and a bad afternoon
always will.

The same cloud checks run against **sim** and **flex**. If a command passes in
simulation and fails against FLEX, the difference is real cloud behaviour and
not test scaffolding.

---

## Live infrastructure

Module 29 is the only module that creates something outliving a command. It
needs both halves of the gate:

```bash
export OPENCLI_ALLOW_MUTATE=1        # intent, in the environment
bin/bench run full \
  --approve-live --approve-cleanup --confirm-disposable   # consent, explicit
```

In the console, the three confirmations are on the front screen next to the
button. Ticking them without the environment variable does nothing, and setting
the variable without ticking them does nothing either.

Everything Module 29 creates is registered before it is created, with both the
command that removes it and the command that asks whether it is really gone.
Module 30 walks that registry in dependency order — Kubernetes resources,
cluster, servers, floating IPs, ports, routers, networks, volumes, security
groups, then the local files — and asks the provider each time. A delete that
returned zero is not proof, and cleanup is not reported as passed until the
provider stops listing the thing.

---

## Getting started

Go 1.24 or newer, and a build of the CLI to test. Everything else is optional
and only gates the module that needs it — the console tells you which.

```bash
export OPENCLI_BIN=/path/to/openCenter-cli/bin/opencenter
./start.sh
```

Without `OPENCLI_BIN` the bench looks in `./bin/opencenter`, then in a sibling
`opencli-benchmark` checkout, then on `PATH`.

The dashboard keeps the detected CLI version, branch, commit, and binary path
visible at the top. The results export also includes the repository.

### Credentials

Every way of reaching a far end is in `config/credentials.yaml` and rendered as
a form in the console: an existing `clouds.yaml`, an application credential
(preferred), username and password, a pre-issued token, the simulator, Kind, a
GitOps repository, and SOPS.

What you type goes to `config/credentials.local.yaml`, written `0600` and
gitignored. Secrets are never sent back to the browser — the field shows
"saved" — never appear in a report, and never reach a command line, where they
would land in shell history. What the CLI actually receives is a `clouds.yaml`
written inside the run's own workspace and deleted with it.

---

## Safety

The bench handles credentials and can drive real infrastructure, so the rules
are not left implicit:

- **A workspace per run**, at `artifacts/runs/<run-id>/`, with its own `home`,
  `config`, `state`, `work`, `bin`, `evidence`, `logs` and `reports`.
- **The environment is rebuilt, not filtered.** Variables are constructed from
  an allowlist rather than by deleting known credential names. Deleting is a
  losing game: it needs updating every time a provider invents a variable, and
  the cost of missing one is a real credential in a test process.
- **Nothing touches your real configuration.** `OPENCENTER_CONFIG_DIR`,
  `OPENCENTER_STATE_DIR` and the XDG variables all point inside the workspace.
- **Redaction is one chokepoint and cannot be turned off.** Every value that
  looks like a credential is removed on the way to the console, the log, the
  evidence files and all five report formats. `internal/redact` has its own
  test suite, including that redaction never changes the shape of what it
  redacts.
- **Canaries, not hope.** Unmistakable fake credentials are injected before
  each run and hunted for afterwards in every byte of output and every file on
  disk. If one turns up, a real secret would have too.
- **Every external process has a deadline**, and children run in their own
  process group so a cancellation reaches OpenTofu and Ansible too.

---

## Layout

```
config/                  what is tested, where, and what is needed first
  about.yaml             the What / Why / How the console can show
  checklist.yaml         the thirty questions, in order
  workflow.yaml          phases, blocking, live, prerequisites, the agreement
  environments.yaml      local, sim, flex, kind
  prerequisites.yaml     read-only probes and install commands
  credentials.yaml       every authentication option
  flex-sim.yaml          the tenant the simulator serves

internal/
  spec/                  loads and validates config/
  workflow/              the thirty modules, the state machine, the engine
  runner/                builds a world (sandbox, binary, far end); runs checks
  checks/                the checks themselves, one file per concern
  sandbox/               the throwaway world each run gets
  cli/                   runs the binary; records streams, exit codes, timing
  flexsim/               the OpenStack simulator, with fault injection
  preflight/             prerequisite probing
  registry/              what a run created, and whether it is really gone
  redact/                the one place secrets are removed
  report/                HTML, JSON, Markdown, JUnit XML, CSV

cmd/bench/               the console server, the commands, ui.html
scripts/                 dev loop, smoke tests, run summaries
```

### Adding a check

A check is a function that drives the binary and records what it found. Its
`Category` is a module id from `checklist.yaml`, and that is what puts it in
the workflow:

```go
register(Check{
    ID:           "errors-missing-cluster-contract",
    Name:         "A missing cluster returns the documented exit code",
    Category:     "errors",
    Environments: []string{"local", "sim", "flex", "kind"},
    Fn: func(ctx context.Context, t *T) {
        result := t.Run("cluster", "validate", "no-such-cluster")
        t.Require("the command fails", !result.OK(), "a missing cluster must not succeed")
        t.Assertf("exit code is 3, as documented", result.ExitCode == 3,
            "got exit %d", result.ExitCode)
    },
})
```

The bench's own tests enforce the contract: a check filed under a module nobody
wrote down fails `go test`, a checklist row claiming to be answerable somewhere
no check answers it fails `go test`, and so does a module in no phase.

---

## Developing the bench

```bash
bash scripts/dev.sh                       # everything below, in order
bash scripts/check-ui.sh                  # parse the console's JavaScript
bash scripts/smoke-console.sh             # every endpoint, plus a real command run
bash scripts/inspect.sh sim <check-id>    # one check, assertions and commands in full
bash scripts/summarise-run.sh <run-id>    # the non-passing modules of a finished run
```

`scripts/dev.sh` is what to run before committing. It fails on unformatted
code, a vet finding, a failing self-test, an endpoint that stopped answering,
or a syntax error in the page — which would otherwise be a blank browser window
with nothing in any log.

`FINDINGS.md` records what the last full pass found, including four bugs the
bench had in itself.
