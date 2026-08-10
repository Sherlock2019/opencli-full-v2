// Package cischedule owns when the nightly runs.
//
// GitHub Actions will not accept a variable, an expression or a repository
// setting in `on: schedule` — the cron expression must be a literal in the
// workflow file. So "make the nightly time configurable" cannot mean reading it
// at run time; it has to mean one place a developer edits, and a mechanism that
// stops that place and the workflow from disagreeing.
//
// The mechanism is deliberately the same one this repository already uses for
// the workflow-calls-the-action rule: generate, and then assert in a test that
// what is committed matches what would be generated. A comment asking people to
// keep two files in step is not a mechanism.
package cischedule

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// Path is where the settings live, relative to the repository root.
const Path = "config/ci-schedule.yaml"

// WorkflowPath is the file the cron is written into.
const WorkflowPath = ".github/workflows/opencenter-test-bench.yml"

// Marker labels the generated line. Everything between this and the end of the
// schedule block belongs to this package; anything else in the workflow is
// hand-written and left alone.
const Marker = "# opencli:nightly-cron"

// Schedule is the nightly's settings.
type Schedule struct {
	Enabled        bool   `yaml:"enabled"`
	Cron           string `yaml:"cron"`
	LocalTime      string `yaml:"local_time"`
	Profile        string `yaml:"profile"`
	TimeoutMinutes int    `yaml:"timeout_minutes"`
}

type file struct {
	Nightly Schedule `yaml:"nightly"`
}

// Load reads the settings from a repository root.
func Load(root string) (Schedule, error) {
	raw, err := os.ReadFile(filepath.Join(root, Path))
	if err != nil {
		return Schedule{}, fmt.Errorf("reading %s: %w", Path, err)
	}
	var parsed file
	if err := yaml.Unmarshal(raw, &parsed); err != nil {
		return Schedule{}, fmt.Errorf("parsing %s: %w", Path, err)
	}
	if err := parsed.Nightly.Validate(); err != nil {
		return Schedule{}, fmt.Errorf("%s: %w", Path, err)
	}
	return parsed.Nightly, nil
}

// Validate refuses a schedule GitHub would silently ignore.
//
// Silently is the word that matters. A malformed cron does not fail the
// workflow — GitHub drops the trigger and the run simply never happens, which
// looks identical to "nothing broke last night" for as long as nobody checks.
func (s Schedule) Validate() error {
	if s.Profile == "" {
		return fmt.Errorf("nightly.profile is required")
	}
	if s.TimeoutMinutes <= 0 {
		return fmt.Errorf("nightly.timeout_minutes must be positive, got %d", s.TimeoutMinutes)
	}
	return ValidateCron(s.Cron)
}

// fieldBounds are the five cron fields, in order, with the range each accepts.
var fieldBounds = []struct {
	name     string
	min, max int
}{
	{"minute", 0, 59},
	{"hour", 0, 23},
	{"day of month", 1, 31},
	{"month", 1, 12},
	{"day of week", 0, 6},
}

var stepPattern = regexp.MustCompile(`^(.+)/(\d+)$`)

// ValidateCron checks a five-field POSIX cron expression.
//
// Deliberately not a full cron implementation: it accepts the subset GitHub
// documents — numbers, *, ranges, lists and steps — and rejects everything
// else rather than guessing. A rejected expression is a build failure with a
// message; an accepted-but-wrong one is a nightly that never runs.
func ValidateCron(expression string) error {
	trimmed := strings.TrimSpace(expression)
	if trimmed == "" {
		return fmt.Errorf("nightly.cron is empty")
	}
	fields := strings.Fields(trimmed)
	if len(fields) != 5 {
		return fmt.Errorf("nightly.cron needs exactly 5 fields "+
			"(minute hour day-of-month month day-of-week), got %d in %q",
			len(fields), trimmed)
	}
	for index, field := range fields {
		bounds := fieldBounds[index]
		if err := validateField(field, bounds.min, bounds.max); err != nil {
			return fmt.Errorf("nightly.cron %s field %q: %w", bounds.name, field, err)
		}
	}
	// GitHub rejects an every-minute schedule outright, and anything more
	// frequent than every five minutes is throttled. A nightly asking for
	// "* * * * *" is a typo every time.
	if fields[0] == "*" {
		return fmt.Errorf("nightly.cron would run every minute; GitHub refuses that. " +
			"Give a minute, for example \"17 3 * * *\"")
	}
	return nil
}

func validateField(field string, min, max int) error {
	for _, part := range strings.Split(field, ",") {
		if part == "" {
			return fmt.Errorf("empty item in a list")
		}
		if match := stepPattern.FindStringSubmatch(part); match != nil {
			step, err := strconv.Atoi(match[2])
			if err != nil || step <= 0 {
				return fmt.Errorf("step must be a positive number, got %q", match[2])
			}
			part = match[1]
		}
		if part == "*" {
			continue
		}
		if from, to, ok := strings.Cut(part, "-"); ok {
			if err := inRange(from, min, max); err != nil {
				return err
			}
			return inRange(to, min, max)
		}
		if err := inRange(part, min, max); err != nil {
			return err
		}
	}
	return nil
}

func inRange(value string, min, max int) error {
	number, err := strconv.Atoi(value)
	if err != nil {
		return fmt.Errorf("%q is not a number, a range, a list or *", value)
	}
	if number < min || number > max {
		return fmt.Errorf("%d is outside %d-%d", number, min, max)
	}
	return nil
}

// Block renders the workflow's schedule trigger.
//
// Returns the empty string when the nightly is disabled, which removes the
// trigger rather than leaving a commented-out one behind. A commented-out cron
// is indistinguishable from a broken one at a glance.
func (s Schedule) Block(indent string) string {
	if !s.Enabled {
		return ""
	}
	out := &strings.Builder{}
	fmt.Fprintf(out, "%sschedule:\n", indent)
	fmt.Fprintf(out, "%s  %s — generated from %s, do not edit by hand\n",
		indent, Marker, Path)
	if s.LocalTime != "" {
		fmt.Fprintf(out, "%s  # %s\n", indent, s.LocalTime)
	}
	fmt.Fprintf(out, "%s  - cron: %q\n", indent, s.Cron)
	return out.String()
}

// cronLine finds the `- cron: "…"` a workflow actually carries.
var cronLine = regexp.MustCompile(`(?m)^\s*-\s*cron:\s*["']?([^"'\n]+)["']?\s*$`)

// WorkflowCron reads the cron committed in a workflow file.
//
// The second return is false when the file has no schedule trigger at all,
// which is a legitimate state (the nightly disabled) rather than an error.
func WorkflowCron(path string) (string, bool, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", false, err
	}
	match := cronLine.FindSubmatch(raw)
	if match == nil {
		return "", false, nil
	}
	return strings.TrimSpace(string(match[1])), true, nil
}

// Drift reports how a workflow disagrees with the settings, or "" when they
// agree. This is what the test and `bench ci schedule --check` both call, so
// the failure a developer sees locally is word for word the one CI shows.
func (s Schedule) Drift(workflowPath string) (string, error) {
	committed, present, err := WorkflowCron(workflowPath)
	if err != nil {
		return "", err
	}
	switch {
	case s.Enabled && !present:
		return fmt.Sprintf(
			"%s enables the nightly at %q, but %s has no schedule trigger",
			Path, s.Cron, workflowPath), nil
	case !s.Enabled && present:
		return fmt.Sprintf(
			"%s disables the nightly, but %s still schedules %q",
			Path, workflowPath, committed), nil
	case s.Enabled && committed != s.Cron:
		return fmt.Sprintf(
			"%s says %q but %s says %q", Path, s.Cron, workflowPath, committed), nil
	}
	return s.driftExtras(workflowPath)
}

// Apply writes the settings into the workflow, and reports whether anything
// changed.
func (s Schedule) Apply(workflowPath string) (bool, error) {
	raw, err := os.ReadFile(workflowPath)
	if err != nil {
		return false, err
	}
	original := string(raw)

	updated, err := s.rewrite(original)
	if err != nil {
		return false, err
	}
	updated, err = s.applyExtras(updated)
	if err != nil {
		return false, err
	}
	if updated == original {
		return false, nil
	}
	return true, os.WriteFile(workflowPath, []byte(updated), 0o644)
}

// rewrite replaces the managed schedule block, leaving every other line alone.
func (s Schedule) rewrite(content string) (string, error) {
	lines := strings.Split(content, "\n")

	start, end := -1, -1
	for index, line := range lines {
		if strings.HasPrefix(strings.TrimSpace(line), "schedule:") && start == -1 {
			start = index
			continue
		}
		if start >= 0 {
			trimmed := strings.TrimSpace(line)
			// The block ends at the first line that is neither a comment nor a
			// cron entry: the next trigger, or the blank line before it.
			if trimmed == "" || (!strings.HasPrefix(trimmed, "#") &&
				!strings.HasPrefix(trimmed, "- cron:")) {
				end = index
				break
			}
		}
	}

	block := s.Block("  ")
	if start == -1 {
		if block == "" {
			return content, nil
		}
		// No schedule yet. Insert after the last existing trigger inside `on:`,
		// which is the line before `permissions:` — asserted rather than
		// assumed, because writing a trigger into the wrong block produces a
		// workflow GitHub rejects outright.
		anchor := -1
		for index, line := range lines {
			if strings.HasPrefix(line, "permissions:") {
				anchor = index
				break
			}
		}
		if anchor < 1 {
			return "", fmt.Errorf("cannot find where to insert the schedule: " +
				"no top-level permissions: block to anchor against")
		}
		for anchor > 0 && strings.TrimSpace(lines[anchor-1]) == "" {
			anchor--
		}
		out := append([]string{}, lines[:anchor]...)
		out = append(out, strings.TrimRight(block, "\n"))
		out = append(out, lines[anchor:]...)
		return strings.Join(out, "\n"), nil
	}
	if end == -1 {
		end = len(lines)
	}

	out := append([]string{}, lines[:start]...)
	if block != "" {
		out = append(out, strings.Split(strings.TrimRight(block, "\n"), "\n")...)
	}
	out = append(out, lines[end:]...)
	return strings.Join(out, "\n"), nil
}
