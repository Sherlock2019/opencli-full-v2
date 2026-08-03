# Findings

What the bench found on its last full A-to-Z pass. Regenerate with:

```bash
bin/bench run full --source /path/to/openCenter-cli
bash scripts/summarise-run.sh <run-id>
```

Binary under test: `opencenter version: 0.0.1-b1907da`, `go1.26.4`, `linux/amd64`.
Run `20260803-181247` · 30 modules · 143s · far end: the simulated OpenStack.

| | |
|---|---|
| Passed | 24 modules |
| Failed | 5 modules |
| Locked | 1 module (29, real environment — not approved) |
| Blocked / not run | 0 |

Module 29 was locked, so **nothing here says whether a real deployment works**.

---

## 1. `cluster sync openstack` writes a configuration the CLI cannot read

Module 5 · Successful results

```
$ opencenter cluster sync openstack cloudorg/discovery --os-cloud flex-sim --yes
Synchronized OpenStack profile "flex-sim" …
  ensured container discovery-etcd-backup
  created s3 credentials for etcd-backup
→ exit 0

$ opencenter cluster export cloudorg/discovery
Error: failed to load configuration: failed to parse YAML configuration:
stage 1 (load): YAML type errors (4):
  - line 383: field etcd-backup not found in type v2.SecretsConfig
→ exit 1
```

Sync reports success and writes `etcd-backup` (and three siblings) under the
secrets section. The schema the loader validates against has no such field, so
every later command that reads the configuration fails. The CLI has written a
file it cannot itself open.

This is the most serious finding here: it is not a cosmetic error, it is a
command leaving the configuration in a state the rest of the product rejects.

## 2. A missing cluster does not honour its documented contract

Module 6 · Errors

```
$ opencenter cluster validate no-such-cluster-anywhere
Error: validation error: resolving cluster paths: cluster no-such-cluster-anywhere
not found in any organization (blueprints directory does not exist: …)
→ exit 1
```

`docs/reference/exit-codes.md` documents exit code `3` for a configuration that
does not exist, plus this recovery text on stderr:

```
Check available clusters with: opencenter cluster list
Initialize a new cluster with: opencenter cluster init nonexistent-cluster
```

The binary returns `1` and prints neither line. Both halves matter separately:
a script branching on `3` cannot tell "no such cluster" from any other failure,
and a person is told what went wrong but not what to do about it.

## 3. An unknown subcommand of `secrets` succeeds

Module 6 · Errors

```
$ opencenter secrets definitely-not-a-command
Manage secrets across different backends (Barbican, SOPS, file)…
→ exit 0
```

`opencenter definitely-not-a-command` and `opencenter cluster
definitely-not-a-command` both fail correctly with `unknown command`. The
`secrets` group prints its own help and exits `0`.

A typo that exits zero is the dangerous kind: a pipeline running `opencenter
secrets encryptt …` is told the work succeeded.

## 4. `cluster doctor` reports a broken tool as OK

Module 14 · External tools

The check puts a `kubectl` and a `git` on `PATH` that exist, are executable and
exit `1` on every invocation. Doctor produces byte-identical output to a run
with working tools:

```
git: OK
kubectl: OK
Doctor checks complete.
→ exit 0
```

Doctor's stated job is to "check local tools, credentials, and provider
readiness". Presence on `PATH` is not readiness — a `kubectl` that cannot run
is exactly what doctor exists to catch, and it is what doctor calls fine.

## 5. An unsupported provider is accepted and silently replaced

Module 21 · Provider support

```
$ opencenter cluster init prov-bogus --org provorg --type not-a-real-provider
Created cluster configuration in organization 'provorg' at …
Using cluster_defaults from config.yaml:
  provider:            openstack
→ exit 0
```

`--type` accepts anything; the value is discarded and the provider falls back to
the default. The person believes they configured a provider they did not.

The neighbouring validation is right, which makes the gap clearer:
`--kind-disable-default-cni` with `--type openstack` is correctly refused.

## 6. `secrets encrypt` reports success after encrypting nothing

Module 23 · Secrets management

With a `sops` on `PATH` that fails on every invocation:

```
$ opencenter secrets encrypt --path …
🎉 Encryption completed: 0/2 files processed successfully
[stderr] ❌ Failed to encrypt secret.yaml: SOPS encryption failed
→ exit 0
```

Zero of two files processed, both errors printed, exit `0`. The check then
confirms the plaintext is still on disk. A pipeline running `secrets encrypt &&
git commit` commits the secret in clear.

The same command *does* fail correctly when it cannot load the Age key at all
(`exit 1`), so the failure path exists; the per-file tally does not reach it.

---

## Passing, and worth saying so

The security modules all hold, and they are not gentle:

- **No credential leak.** Four canaries injected through `OS_PASSWORD`,
  `OS_APPLICATION_CREDENTIAL_SECRET`, `OS_TOKEN` and `SOPS_AGE_KEY`, across
  seven invocations including `--log-level debug` and the failure paths. None
  reached stdout, stderr or any file on disk.
- **No path traversal.** `../escape`, `../../../escape`, an absolute path, a
  400-character name and a Unicode fraction slash. Nothing was written outside
  the configuration and state roots.
- **No shell injection.** Sixteen payloads using `;`, `&&`, `|`, `$()`,
  backticks, newlines and both quote styles, as cluster names, organizations
  and field values. The sentinel file was never created.
- **Cancellation is clean.** Interrupted with a hanging child, the CLI exits
  non-zero inside the deadline, the child is gone, no lock or partial file
  survives.
- **Generation is idempotent.** Two `cluster generate` runs produce a
  byte-identical repository.
- **Every API failure mode is handled.** Against the simulator: 401, 403, 404,
  409, 429, 500, 503, unparseable JSON and a stalled connection. All nine
  produce a non-zero exit and an explanation, none panics, none hangs. A
  rejected credential is not retried; the retry that does happen is bounded.

---

## Findings in the bench itself

Recorded because a bench that only reports other people's bugs is not being
looked at hard enough. All four were found by running it and are fixed.

1. **The redactor corrupted YAML.** A `\s*` in the secret-shaped pattern
   matched across newlines, so `secrets:` followed by an indented `backend:
   sops` was rewritten as `secrets:[REDACTED]`. Recorded output stopped
   parsing, and the bench reported that as a defect in `cluster export`. Every
   gap in every pattern is now `[ \t]*`, with a regression test asserting that
   redaction never changes the line count.
2. **A skip could bury a failure.** A check that failed an assertion and then
   skipped was reported as skipped. `Execute` now promotes that to a failure.
3. **A permission check matched on filenames.** `keycloak.yaml` matched "key"
   and `scan-secrets` matched "secret", so ordinary manifests were reported as
   loose key material. It reads the file and looks for actual key material now.
4. **A cleanup assertion was order-dependent.** It asserted the shared working
   directory was empty, which depended on what had run before it. It now
   snapshots before its own commands and asserts only about those.

---

## Not answered

- **Module 29, the real environment.** Locked: no approval and no mutation
  gate. Nothing here says whether a cluster deploys, whether nodes come up, or
  whether a destroy leaves orphans. Run with `--approve-live
  --approve-cleanup --confirm-disposable` and `OPENCLI_ALLOW_MUTATE=1`.
- **A real OpenStack project.** Every cloud result above is from the simulator.
  The same checks run against FLEX with credentials configured.
- **The SOPS round trip.** `sops` is not installed here, so encrypt-then-decrypt
  was not attempted; only the failure path was.
- **macOS.** Everything above is Linux. The cross-platform module covers paths,
  spaces and Unicode, not a second operating system.
