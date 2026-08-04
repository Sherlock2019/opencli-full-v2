package main

import (
	"bytes"
	"context"
	"os/exec"
	"time"

	"github.com/opencenter-cloud/opencli-testbench/internal/cli"
	"github.com/opencenter-cloud/opencli-testbench/internal/redact"
)

// runShell runs one prerequisite check.
//
// Only ever called with text the server loaded from config/prerequisites.yaml,
// never with anything from a request body. That is the whole safety argument:
// the set of shell lines this process will run is fixed at startup and visible
// in a file, so the endpoint cannot be turned into a shell by a caller.
//
// The checks are read-only by the contract at the top of that file, and the
// conformance of that claim is a matter of review rather than enforcement —
// which is exactly why the `install` commands beside them, the ones that need
// root, are shown and never run.
func runShell(
	ctx context.Context, line, dir string, env []string, redactor *redact.Redactor,
) cli.Result {
	started := time.Now()

	// A generous bound rather than none. A check that hangs — a DNS lookup
	// against an unreachable endpoint, say — must not hold the console's
	// single run slot open for the rest of the session.
	bounded, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()

	// -c, not -lc. A login shell sources the user's profile, which changes the
	// answer: a check would report a tool as present because .bashrc puts it
	// on PATH, in a shell the CLI under test never runs in.
	command := exec.CommandContext(bounded, "bash", "-c", line)
	command.Dir = dir
	command.Env = env

	var stdout, stderr bytes.Buffer
	command.Stdout = &stdout
	command.Stderr = &stderr

	err := command.Run()

	result := cli.Result{
		Stdout:   redactor.String(stdout.String()),
		Stderr:   redactor.String(stderr.String()),
		Duration: time.Since(started),
	}
	if exitErr, ok := err.(*exec.ExitError); ok {
		result.ExitCode = exitErr.ExitCode()
	} else if err != nil {
		// bash itself could not be started. Distinct from the check failing,
		// and worth saying so rather than reporting a bare non-zero exit.
		result.ExitCode = -1
		result.Stderr = redactor.String(stderr.String() + "\n" + err.Error())
	}
	if bounded.Err() == context.DeadlineExceeded {
		result.TimedOut = true
	}
	return result
}

// lookupCommand finds a command in the loaded catalogue.
//
// The point of entry for the rule that a shell command's text comes from the
// server, not the caller.
func (c *console) lookupCommand(env, id string) (Command, bool) {
	for _, environment := range c.catalogue.Environments {
		if environment.ID != env {
			continue
		}
		for _, command := range environment.Commands {
			if command.ID == id {
				return command, true
			}
		}
	}
	return Command{}, false
}
