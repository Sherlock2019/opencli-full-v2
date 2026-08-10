package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/opencenter-cloud/opencli-testbench/internal/cischedule"
)

const ciUsage = `bench ci schedule — when the nightly lifecycle runs

  bench ci schedule                      show the current schedule
  bench ci schedule --set "0 4 * * *"    change it, and update the workflow
  bench ci schedule --profile kind       change which profile runs nightly
  bench ci schedule --enable             turn the nightly on
  bench ci schedule --disable            turn it off, keeping the settings
  bench ci schedule --check              fail if the workflow has drifted
  bench ci schedule --apply              rewrite the workflow from the config

GitHub Actions will not read a cron from anywhere but the workflow file itself,
so the expression has to be committed there. config/ci-schedule.yaml is the
source of truth, this command writes it into the workflow, and a Go test fails
the build if the two ever disagree — so editing either one is safe.

Times are UTC. GitHub has no timezone field and does not observe daylight
saving. Scheduled runs are also queued rather than guaranteed: expect a few
minutes' delay, and more on the hour.
`

func commandCI(args []string) error {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" {
		fmt.Print(ciUsage)
		return nil
	}
	if args[0] != "schedule" {
		return fmt.Errorf("unknown ci command %q. Try: bench ci schedule", args[0])
	}

	var (
		set     string
		profile string
		local   string
		timeout int
		enable  bool
		disable bool
		check   bool
		apply   bool
	)
	flags := flag.NewFlagSet("ci schedule", flag.ContinueOnError)
	flags.StringVar(&set, "set", "", "")
	flags.StringVar(&profile, "profile", "", "")
	flags.StringVar(&local, "local-time", "", "")
	flags.IntVar(&timeout, "timeout-minutes", 0, "")
	flags.BoolVar(&enable, "enable", false, "")
	flags.BoolVar(&disable, "disable", false, "")
	flags.BoolVar(&check, "check", false, "")
	flags.BoolVar(&apply, "apply", false, "")
	flags.SetOutput(os.Stderr)
	if err := flags.Parse(args[1:]); err != nil {
		return err
	}
	if enable && disable {
		return fmt.Errorf("--enable and --disable contradict each other")
	}

	root, err := repositoryRoot()
	if err != nil {
		return err
	}
	schedule, err := cischedule.Load(root)
	if err != nil {
		return err
	}
	workflow := filepath.Join(root, cischedule.WorkflowPath)

	// --check first and alone: it is what CI runs, and it must not be able to
	// change anything on its way to an answer.
	if check {
		drift, err := schedule.Drift(workflow)
		if err != nil {
			return err
		}
		if drift != "" {
			return exitWith(2, "the nightly schedule has drifted.\n  "+drift+
				"\n\n  Fix it with: bench ci schedule --apply")
		}
		fmt.Printf("  nightly schedule agrees with the workflow: %s\n", describe(schedule))
		return nil
	}

	changed := false
	if set != "" {
		if err := cischedule.ValidateCron(set); err != nil {
			return err
		}
		schedule.Cron, changed = set, true
		// A stale human-readable time is worse than none: it is the line people
		// read instead of the cron. Cleared unless the caller replaces it.
		if local == "" {
			schedule.LocalTime = ""
		}
	}
	if local != "" {
		schedule.LocalTime, changed = local, true
	}
	if profile != "" {
		schedule.Profile, changed = profile, true
	}
	if timeout > 0 {
		schedule.TimeoutMinutes, changed = timeout, true
	}
	if enable {
		schedule.Enabled, changed = true, true
	}
	if disable {
		schedule.Enabled, changed = false, true
	}

	if changed {
		if err := schedule.Validate(); err != nil {
			return err
		}
		if err := save(root, schedule); err != nil {
			return err
		}
		fmt.Printf("  %s updated: %s\n", cischedule.Path, describe(schedule))
	}

	if changed || apply {
		written, err := schedule.Apply(workflow)
		if err != nil {
			return err
		}
		if written {
			fmt.Printf("  %s updated\n", cischedule.WorkflowPath)
			fmt.Printf("\n  Commit both files together — the test that keeps them in\n")
			fmt.Printf("  step fails on whichever one is committed alone.\n\n")
		} else {
			fmt.Printf("  %s was already correct\n", cischedule.WorkflowPath)
		}
		return nil
	}

	// No flags: report.
	fmt.Printf("\n  nightly: %s\n", describe(schedule))
	fmt.Printf("  profile: %s, timeout %d minutes\n", schedule.Profile, schedule.TimeoutMinutes)
	if drift, err := schedule.Drift(workflow); err == nil && drift != "" {
		fmt.Printf("\n  ⚠️  drifted from the workflow:\n     %s\n", drift)
		fmt.Printf("     fix with: bench ci schedule --apply\n")
	}
	fmt.Printf("\n  change it with: bench ci schedule --set \"0 4 * * *\"\n\n")
	return nil
}

func describe(s cischedule.Schedule) string {
	if !s.Enabled {
		return "disabled (workflow_dispatch still works)"
	}
	if s.LocalTime != "" {
		return fmt.Sprintf("%s  (%s)", s.Cron, s.LocalTime)
	}
	return s.Cron + " UTC"
}

// save rewrites only the values, leaving every comment in the file intact.
//
// A YAML round-trip through a struct would delete the whole explanation at the
// top of config/ci-schedule.yaml — including the two paragraphs about UTC and
// about scheduled runs being queued, which are the two things people get wrong.
// Documentation that a tool silently eats is documentation nobody can rely on.
func save(root string, s cischedule.Schedule) error {
	path := filepath.Join(root, cischedule.Path)
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	lines := strings.Split(string(raw), "\n")
	replacements := map[string]string{
		"enabled:":         fmt.Sprintf("  enabled: %t", s.Enabled),
		"cron:":            fmt.Sprintf("  cron: %q", s.Cron),
		"local_time:":      fmt.Sprintf("  local_time: %q", s.LocalTime),
		"profile:":         fmt.Sprintf("  profile: %s", s.Profile),
		"timeout_minutes:": fmt.Sprintf("  timeout_minutes: %d", s.TimeoutMinutes),
	}
	for index, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "#") {
			continue
		}
		for key, replacement := range replacements {
			if strings.HasPrefix(trimmed, key) {
				lines[index] = replacement
				delete(replacements, key)
				break
			}
		}
	}
	if len(replacements) > 0 {
		missing := make([]string, 0, len(replacements))
		for key := range replacements {
			missing = append(missing, strings.TrimSuffix(key, ":"))
		}
		return fmt.Errorf("%s is missing %s — add the key back rather than letting "+
			"this command guess where it goes", cischedule.Path, strings.Join(missing, ", "))
	}
	return os.WriteFile(path, []byte(strings.Join(lines, "\n")), 0o644)
}

// repositoryRoot finds the tree this command is being run inside.
func repositoryRoot() (string, error) {
	start, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for directory := start; ; {
		if _, err := os.Stat(filepath.Join(directory, cischedule.Path)); err == nil {
			return directory, nil
		}
		parent := filepath.Dir(directory)
		if parent == directory {
			return "", fmt.Errorf("no %s above %s — run this from inside the repository",
				cischedule.Path, start)
		}
		directory = parent
	}
}
