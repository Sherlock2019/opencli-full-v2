# openCenter CLI Test Bench

**Can this build of `openCenter-cli` create, run and remove the Kubernetes
platform it claims to manage — and does every command do what it says?**

Those are two different questions, and a build can pass one while failing the
other. This bench asks both, on your machine or on GitHub's, and answers with
evidence rather than a colour.

---

## Table of contents

- [Who it is for](#who-it-is-for)
- [What it tests](#what-it-tests)
- [Where it runs](#where-it-runs)
- [How to run it](#how-to-run-it)
- [What you give it — inputs](#what-you-give-it--inputs)
- [What you get back — outputs](#what-you-get-back--outputs)
- [Reading the results](#reading-the-results)
- [Choosing a scope](#choosing-a-scope)
- [Safety](#safety)
- [Layout](#layout)
- [Adding a check](#adding-a-check)

---

## Who it is for

| You are | What you want from it | Where to start |
|---|---|---|
| **Working on the CLI** | Did my change break something, and what exactly | [Run it locally](#how-to-run-it), read *What is broken* |
| **Deciding whether to ship** | Is this build releasable | The verdict and the count of *product defects* |
| **Running CI** | Every commit judged, without anybody remembering to | [GitHub Actions](#where-it-runs) |
| **Handed a red build** | Which command, on which provider, and how to reproduce | The *What is broken* table — every row carries all three |

It is deliberately **not** a unit test suite. It runs the real binary, against
real or emulated providers, and judges what came out.

---

## What it tests

### 1. Every CLI command

Around **388 command invocations across 4 environments**, each checked against
what the documentation promises — not merely that it exited zero.

That distinction is the point. `cluster backup list --output json` exits 0 while
printing an English sentence; an exit-code check calls that a pass. This bench
parses the JSON and fails it.

Grouped into thirty modules: command tree and help, configuration, secrets,
generation, GitOps, exit codes, documented recovery text, drift, backups,
diagnostics, cleanup.

### 2. The cluster lifecycle, end to end

**21 phases** in order, on one of eight profiles:

```
 1 Prerequisites   plan · workspace · prerequisites
 2 Build           build · verify-binary
 3 Init            configure
 4 Validate        validate-config · doctor
 5 Generate        render-preview · generate · validate-artifacts
 6 Deploy          deploy · infrastructure
 7 Health          kubernetes-health · platform-health
 8 Operate         smoke · failure-tests
 9 Reset           diagnostics · destroy · verify-cleanup
10 Results         report
```

It builds the CLI from source, makes a cluster definition, validates it,
generates manifests and Terraform, deploys a real Kubernetes cluster, proves the
platform services are up, runs an app on it, **deletes a pod on purpose to see
whether Kubernetes puts it back**, tears the whole thing down, and then proves
nothing was left behind.

That last phase matters more than it sounds. `verify-cleanup` is how the bench
found that a container was creating root-owned files the run could not delete.

### Why both

Every command can pass on its own while the whole cycle fails — ordering, state
carried between steps, whether teardown removed what setup made. Only the
lifecycle sees that. And the cycle can pass while individual commands lie about
their results. Only the command run sees that.

---

## Where it runs

Both run the **same** engine. CI is not a second implementation — it invokes the
same binaries with the same flags, which is why a local result and a CI result
are comparable.

### GitHub Actions — CI

A testing pyramid: cheap and broad at the bottom, expensive and narrow at the
top, each rung gating the next. One workflow file, six jobs — not six files,
because the last time this pipeline lived in two places they drifted and nobody
noticed for weeks.

| # | Job | Trigger | What runs | Target | Live infra? |
|---|---|---|---|---|---|
| 1 | `fast` | every push and PR | `gofmt -l`, `go vet`, `go test ./...`, CLI smoke, schedule drift check | ~3 min | No |
| 2 | `integration` | every push and PR | `uses: ./` with `mode: commands` — 30 modules **× OpenStack, VMware and bare metal in parallel** | ~10 min | Only on dispatch with `approve_live` |
| 3 | `platform` | merge to `main`, nightly, dispatch | a real Kind cluster, then the shared platform suite against its kubeconfig | ~8 min | A local Kind cluster |
| 4 | `nightly` | schedule + dispatch | `uses: ./` with `mode: lifecycle` — the full 21-phase lifecycle, destroy, verify cleanup | ~90 min | Yes, on a schedule |
| 5 | `real` | dispatch only, `*-real` profile | real OpenStack, VMware or bare metal, behind a GitHub Environment with reviewers | long | **Yes** |
| 6 | `gate` | always | one board: every stage, its layer, and `NOT RUN` where nothing ran | seconds | No |

Underneath them:

| Where | Called by | What it is |
|---|---|---|
| `action.yml` | jobs 2, 4, 5 and any external repo | The actual pipeline: stage bench → build CLI → run → image → GitOps PR |
| `test-bench.yml` (generated) | written into *other* repos by `bench actions install` | thin caller of the published action, `mode: commands` |
| `opencenter-e2e.yml` (generated) | same, `mode: lifecycle` | lifecycle caller, optional nightly cron |

The two generated files are rendered by `internal/actionsetup/` and never exist
in this repository — they are the install product. Installing writes **one file**.

#### Provider and platform are scored separately

The change that matters most for reading a failure. A run used to produce one
blended verdict, so "the VMware run failed" left you to work out whether VMware
had failed to build the machines or whether Kubernetes had come up broken on
top of them — two different teams, two different fixes.

Every finding now carries a **layer**, derived from its phase by
`internal/layer` and filled in by the engine so no phase body can forget it:

| Layer | What it means | Phases |
|---|---|---|
| `CLI` | the binary as a program — builds, parses, generates | build, verify-binary, configure, validate, generate |
| `Provider` | infrastructure exists — machines, networks, the provider API | doctor, deploy, infrastructure, destroy, verify-cleanup |
| `Kubernetes` | the cluster works — API, nodes, pods, claims, DNS | kubernetes-health |
| `Platform` | what openCenter installs above it — Flux, operators, services, a real app | platform-health, smoke, failure-tests |
| `Test Bench` | the harness. Never a verdict on the product | plan, workspace, prerequisites, diagnostics, report |

So `Provider PASS` beside `Kubernetes FAIL` is now a thing the report can say,
and it sends one person to one place.

#### The platform suite runs anywhere

`internal/platform` holds the Kubernetes and platform assertions, and takes a
**kubeconfig** rather than a lifecycle. The lifecycle calls it as phases 13–15;
so does the standalone command:

```bash
mise run platform-e2e ENVIRONMENT=vmware              # a cluster you already have
./bin/opencenter-e2e platform-e2e --environment kind  # the same thing, directly
mise run platform-e2e-readonly ENVIRONMENT=openstack  # deploy nothing at all
```

One implementation, two callers — deliberately, because two copies of a test
suite disagree exactly when a cluster is broken in an interesting way. It means
a cluster can be checked **without rebuilding it**, and that OpenStack, VMware,
bare metal and Kind are held to one standard rather than three suites asserting
three different things and all reporting PASS.

#### `NOT RUN` is a state

The `gate` job renders a stage nobody ran as `NOT RUN`, in its own row, in the
same table as the ones that did. Leaving the row blank reads as "that part was
fine" — which is how a release goes out with VMware untested and a green tick
beside it. Same rule the lifecycle already applies to `SIMULATED`.

#### The nightly time is configurable

GitHub will not accept a variable in `on: schedule` — the cron has to be a
literal in the workflow. So `config/ci-schedule.yaml` is the source of truth,
one command writes it into the workflow, and a test fails the build if the two
ever disagree:

```bash
mise run nightly                          # when does it run?
mise run nightly-set -- "0 4 * * *"       # 04:00 UTC — rewrites both files
mise run nightly-off                      # keep the settings, stop the schedule
```

Times are UTC; GitHub has no timezone field and does not observe daylight
saving. Scheduled runs are queued rather than guaranteed, so expect a few
minutes' delay — and pick a minute other than `:00` if you would rather not
wait behind everybody else.

The workflow calls the action rather than reimplementing it, and
`repoworkflow_test.go` asserts that it keeps doing so: every `with:` key must be
an input `action.yml` declares, and every dispatch input must be read somewhere.
Both rules exist because the workflow had already drifted from the action once —
it lost `--continue-on-blocking-failure`, never gained the lifecycle mode, and
carried a required `gitops_preview` input that nothing read.

> **Token note.** GitHub refuses writes under `.github/workflows/**` unless the
> token carries the `workflow` scope, and reports it as a **404, not a 403** — a
> plain `contents:write` token looks like a missing repository. An SSH deploy key
> has no scopes and can push what the token cannot.

### Local — the same code, no runner

| Entry point | Command | Equivalent CI job |
|---|---|---|
| Build everything | `mise run build` | `action.yml` "Build the Test Bench" |
| Unit tests | `mise run test` / `go test ./...` | job `fast` |
| Format + vet + console render | `mise run check` → `scripts/check.sh` | job `fast` |
| Console (the 30 modules, one button) | `mise run console` → `./bin/testlab` | — |
| **Command bench, headless** | `./bin/bench run full [--environment …] [--provider …]` | job `integration` |
| **Check a running cluster** | `mise run platform-e2e ENVIRONMENT=…` | job `platform` |
| Check one you do not own | `mise run platform-e2e-readonly ENVIRONMENT=…` | — |
| Nightly schedule | `mise run nightly` / `nightly-set` / `nightly-off` | job `nightly`'s trigger |
| Lifecycle, safe | `mise run e2e-safe` (`configuration-only`) | job `nightly` on push |
| Lifecycle, real cluster | `mise run e2e-kind` | job `nightly` on a schedule |
| Lifecycle, emulated | `mise run e2e-emulated PROVIDER=…` | dispatch with `profile: *-emulated` |
| Dry plan | `mise run e2e-plan PROFILE=…` | — |
| Rerun one phase | `mise run e2e-phase RUN_ID=… PHASE=…` | — |
| Resume / diagnose / cleanup | `mise run e2e-resume\|e2e-diagnose\|e2e-cleanup RUN_ID=…` | `action.yml`'s always-on cleanup step |
| Catalogues | `mise run profiles` / `mise run phases` | — |
| GitOps preview/update | `./bin/bench gitops preview\|update <run-id>` | `action.yml` "Propose the GitOps update" |
| Connect a repo to the bench | `./bin/bench actions workflow\|preview\|install\|trigger\|runs` | — (this is what writes rows 5–6) |

Plus around forty ad-hoc scripts in `scripts/` — `command-gap.sh`,
`live-kind.sh`, `run-coverage.sh`, `verify-cli-fixes.sh` and so on. These are
developer tools, not CI: none is invoked by any workflow. All resolve the CLI
through `scripts/lib/opencli-paths.sh`, which searches for a binary and says
what it looked for when it finds none.

### What differs between local and CI

| Aspect | Local | CI |
|---|---|---|
| Blocking-module failure | stops the run (correct at a desk) | `--continue-on-blocking-failure` — a build report wants full coverage |
| CLI under test | your checkout, via `--source` | checked out fresh; blank input = the calling repo |
| Module 29 | `OPENCLI_ALLOW_MUTATE=1` + three confirmations | dispatch + `approve_live` only — never on a push |
| Environment | `--environment` flag | `OPENCLI_ENV_MODE`, same resolver |
| Evidence | `artifacts/runs/<id>/` | same, uploaded as an artifact, 30-day retention |

Neither column is a shortcut for the other. The rows that differ are the ones
where a desk and a build report genuinely want different behaviour; everything
else is the same code path, which is what makes the two results comparable.

---

## How to run it

### The console

```bash
export OPENCLI_BIN=/path/to/openCenter-cli/bin/opencenter
./start.sh
```

Opens on `127.0.0.1:7700`. Without `OPENCLI_BIN` it looks in `./bin/opencenter`,
then a sibling checkout, then `PATH`.

The console is one page: choose where it runs, what to test, and against which
environment; press one button, or press Run on individual commands.

### The command line

```bash
# Every command, judged
bin/bench run full --source /path/to/openCenter-cli --provider kind

# Against a different far end. emulated (the default) costs nothing;
# kind and real create resources and need the live approval below.
bin/bench run full --source /path/to/openCenter-cli --environment emulated

# The whole lifecycle
bin/opencenter-e2e e2e run --profile kind

# One phase again, against a run that already happened
bin/opencenter-e2e e2e phase --run-id <id> --only-phase kubernetes-health
```

That last line is printed on **every finding**, filled in — so reproducing a
failure is a paste, not a reconstruction.

`--environment` takes `emulated` (the simulator), `local`, `kind` or `real`, and
falls back to `OPENCLI_ENV_MODE` when the flag is absent — the variable CI sets.
A value it does not recognise is refused by name rather than quietly resolving
to the simulator, because a run that answered every question against a far end
nobody chose is indistinguishable from one that did what it was asked.

---

## What you give it — inputs

| Input | Required | Where it comes from |
|---|---|---|
| **A CLI build** | yes | `OPENCLI_BIN`, or a checkout it builds itself |
| **A profile** | yes | `configuration-only` (default, creates nothing) … `kind` … `*-real` |
| **Provider credentials** | only for real providers | the Credentials panel, saved `0600` and gitignored |
| **A GitOps repository** | only to test promotion | optional; never merges, never deploys |
| **Scope** | no | *What to test* — all commands, all stages, or chosen stages |
| **Approval** | for anything live | three separate confirmations, none of which implies another |

**The safe default creates nothing at all.** `configuration-only` generates and
validates a cluster definition and touches no infrastructure. You have to ask
for more, in writing, three times.

---

## What you get back — outputs

Every run writes to `artifacts/runs/<run-id>/reports/`:

| File | For |
|---|---|
| `report.html` | reading — the whole run, expandable |
| `report.md` | pasting into a ticket or a pull request |
| `report.json` | machines; the console and CI both parse this |
| `results.csv` | a spreadsheet |
| `junit.xml` | any CI that understands JUnit |

Plus the run's own workspace: `home`, `config`, `state`, `work`, `bin`,
`evidence`, `logs`.

### The verdict

| Verdict | Exit | Means |
|---|---|---|
| **PASS** | 0 | everything asked, everything answered |
| **WARNING** | 0 | something non-blocking, named |
| **FAIL** | 2 | a phase or command did not do what it says |
| **INCONCLUSIVE** | 3 | blocked by the environment — *not* a verdict about the CLI |
| **SIMULATED** | 4 | a fake provider answered; cannot be read as a pass |

`INCONCLUSIVE` exists so a port conflict on your laptop is never reported as an
openCenter defect.

### On GitHub

Each failing command becomes a **`::error::` annotation**, so the run's front
page names the commands rather than saying "Process completed with exit code 1".
The console reads those back through the checks API and shows them beside the
local ones.

---

## Reading the results

The results panel is two things.

**Test scope** — did each half run, and what did each conclude:

```
TEST SCOPE                      ON THIS MACHINE                 ON GITHUB
Test all CLI commands           0/388 not run                   failure · 10 problems
Test E2E lifecycle stages only  WARNING · 19/21 phases passed    success
```

**What is broken** — one row per *distinct problem*, whichever bench found it:

```
WHERE       WHAT                              WHY               FOUND BY          SEEN  WHEN         GITHUB RUN  EVIDENCE
5 Generate  cluster generate <run>            --render-only     lifecycle · here  29×   08 Aug 09:15  —          08 Aug 09:15 …
            --render-only                     has side effects
—           cluster backup list … --output    not JSON          commands · here+CI 2×   2 min ago    run #61     —
            json parses
```

Thirty runs printed fifty-six failure lines and carried **fourteen** problems
between them. Reading the same defect twenty-nine times is not more information
than reading it once — so the row is the defect, and the runs hang off it.

**`FOUND BY` is the column that makes merging safe.** `commands · here+CI` means
reproducible on your machine. `commands · CI` means it needs a clean runner —
a different investigation.

### Whose fault is it

Findings are classified, and the classification is fixed rather than free text —
a release gate that cannot tell a provider outage from a product defect will
either block good builds or ship broken ones:

`Product defect` · `Regression` · `Provider issue` · `Environment issue` ·
`Missing prerequisite` · `Invalid configuration` · `Expected injected failure` ·
`Test Bench defect` · `Cleanup defect`

The first two are openCenter's. The rest are separated below a divider so they
cannot crowd out the ones that block a release.

---

## Choosing a scope

Under **Run options → What to test**:

1. **CLI commands** — all 388.
2. **E2E lifecycle stages** — all 21 phases.
3. **E2E lifecycle stages — chosen** — tick the stages you want.

All stages start ticked. Two rules are not preferences:

- **Deploy cannot be unticked.** Everything after it needs a running cluster, so
  leaving it out does not shorten the run — it empties it.
- **Reset and Results always run.** A run that skipped tearing down leaves a
  cluster on somebody's account; one that skipped reporting proves nothing.

The choice travels to CI. A scope that only applied on your laptop is not a
scope — the console and CI would disagree about what "the lifecycle" means, and
CI is the answer people quote. A shortened CI run posts a `::notice::` naming
what it left out.

---

## Safety

The bench handles credentials and can drive real infrastructure, so the rules
are not left implicit:

- **A workspace per run**, at `artifacts/runs/<run-id>/`, with its own `home`,
  `config`, `state`, `work`, `bin`, `evidence`, `logs` and `reports`.
- **The environment is rebuilt, not filtered.** Variables are constructed from an
  allowlist rather than by deleting known credential names. Deleting is a losing
  game: it needs updating every time a provider invents a variable, and the cost
  of missing one is a real credential in a test process.
- **Nothing touches your real configuration.** `OPENCENTER_CONFIG_DIR`,
  `OPENCENTER_STATE_DIR` and the XDG variables all point inside the workspace.
- **Redaction is one chokepoint and cannot be turned off.** Every value that
  looks like a credential is removed on the way to the console, the log, the
  evidence files and all five report formats. `internal/redact` has its own test
  suite, including that redaction never changes the shape of what it redacts.
- **Canaries, not hope.** Unmistakable fake credentials are injected before each
  run and hunted for afterwards in every byte of output and every file on disk.
  If one turns up, a real secret would have too.
- **Every external process has a deadline**, and children run in their own
  process group so a cancellation reaches OpenTofu and Ansible too.
- **Secrets never reach a command line**, where they would land in shell history.
  What the CLI receives is a `clouds.yaml` written inside the run's own workspace
  and deleted with it.

Credentials you type go to `config/credentials.local.yaml`, written `0600` and
gitignored. They are never sent back to the browser — the field just reads
"saved".

---

## Layout

```
cmd/
  bench/              the command bench and the GitHub Actions setup
  opencenter-e2e/     the 21-phase lifecycle engine's CLI
  testlab/            the console: one Go server, one HTML page
internal/
  e2e/                phases, verdicts, findings, stages
  workflow/           the thirty modules and their order
  actionsetup/        workflow generation, install, trigger, run reading
  gitopsupdate/       the eleven promotion steps
  redact/             the one chokepoint
  sandbox/            the per-run workspace
config/               checklists, credentials, stage definitions
action.yml            the composite action CI calls
```

The lifecycle's phases, assertions, evidence and cleanup live in the binary and
nowhere else. `action.yml` chooses **when** to run and **what to keep** —
deliberately not **how** to test. There is one implementation of every gate.

---

## Adding a check

Checks are data, not code, wherever they can be. A new command check is an entry
in a checklist under `config/`, with the assertions it must satisfy. A new
lifecycle phase is a function in `internal/e2e` plus its place in `stage.go`.

Two rules:

- **A finding names its command and how to reproduce it.** A count is not an
  answer.
- **A check that cannot fail is not a check.** Assert on output, not on the
  existence of code.

### Requirements

`internal/e2e/requirements_test.go` holds 60 requirements, each pinned to a file
and the strings that prove it is met. It fails when a capability is removed —
including when it is removed by a rename, which is how it should be read: the
requirement is the behaviour, not the function name.

---

## Getting started

Go 1.24 or newer, and a build of the CLI to test. Everything else is optional
and gates only the module that needs it — the console says which.

```bash
git clone git@github.com:Sherlock2019/fullopenclitestbench.git
cd fullopenclitestbench
export OPENCLI_BIN=/path/to/openCenter-cli/bin/opencenter
./start.sh
```

Then press **Run the full test now**, or connect a repository under *GitHub
Action set up* and let CI do it on every commit.
