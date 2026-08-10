package cischedule

import (
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
)

// The two settings that are not the cron, and cannot be read at run time
// either.
//
// timeout-minutes is evaluated before any step executes, so a job cannot read
// it out of a file and then apply it — it has to be a literal. The nightly
// profile could technically be read by a step, but then the workflow would
// carry a shell fragment parsing YAML, which is a second parser for a file that
// already has one. Both are generated and drift-checked instead, on the same
// argument as the cron: a comment asking people to keep two files in step is
// not a mechanism.

// TimeoutMarker labels the generated timeout-minutes line.
const TimeoutMarker = "# opencli:nightly-timeout"

// ProfileMarker labels the generated nightly profile expression.
const ProfileMarker = "# opencli:nightly-profile"

// scheduleProfile matches the profile the workflow uses when the event is a
// schedule. Anchored on the event test so it cannot accidentally match the
// dispatch fallback beside it.
var scheduleProfile = regexp.MustCompile(
	`(github\.event_name == 'schedule' && ')([a-z0-9][a-z0-9-]*)(')`)

var timeoutLine = regexp.MustCompile(`(?m)^(\s*timeout-minutes:\s*)(\d+)\s*$`)

// WorkflowTimeout reads the nightly job's timeout, found by its marker.
func WorkflowTimeout(path string) (int, bool, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return 0, false, err
	}
	after, found := afterMarker(string(raw), TimeoutMarker)
	if !found {
		return 0, false, nil
	}
	match := timeoutLine.FindStringSubmatch(after)
	if match == nil {
		return 0, false, nil
	}
	value, err := strconv.Atoi(match[2])
	if err != nil {
		return 0, false, nil
	}
	return value, true, nil
}

// WorkflowProfile reads the profile the workflow runs on a schedule.
func WorkflowProfile(path string) (string, bool, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", false, err
	}
	match := scheduleProfile.FindStringSubmatch(string(raw))
	if match == nil {
		return "", false, nil
	}
	return match[2], true, nil
}

// afterMarker returns everything following the marker line, so a regex applied
// to it cannot match an identical line elsewhere in the file. There are several
// timeout-minutes in this workflow and only one of them is managed.
func afterMarker(content, marker string) (string, bool) {
	index := strings.Index(content, marker)
	if index < 0 {
		return "", false
	}
	rest := content[index:]
	if newline := strings.IndexByte(rest, '\n'); newline >= 0 {
		return rest[newline+1:], true
	}
	return "", false
}

// applyExtras writes the timeout and profile into the workflow content.
func (s Schedule) applyExtras(content string) (string, error) {
	// Timeout: replace the first timeout-minutes after the marker, and only
	// that one.
	index := strings.Index(content, TimeoutMarker)
	if index < 0 {
		return "", fmt.Errorf("%s not found in the workflow. Add it above the nightly "+
			"job's timeout-minutes, or this command cannot tell which of several "+
			"timeouts it owns", TimeoutMarker)
	}
	head, tail := content[:index], content[index:]
	replaced := false
	tail = timeoutLine.ReplaceAllStringFunc(tail, func(match string) string {
		if replaced {
			return match
		}
		replaced = true
		parts := timeoutLine.FindStringSubmatch(match)
		return parts[1] + strconv.Itoa(s.TimeoutMinutes)
	})
	if !replaced {
		return "", fmt.Errorf("no timeout-minutes line after %s", TimeoutMarker)
	}
	content = head + tail

	if !strings.Contains(content, ProfileMarker) {
		return "", fmt.Errorf("%s not found in the workflow", ProfileMarker)
	}
	if !scheduleProfile.MatchString(content) {
		return "", fmt.Errorf("no schedule profile expression found; expected " +
			"github.event_name == 'schedule' && '<profile>'")
	}
	content = scheduleProfile.ReplaceAllString(content, "${1}"+s.Profile+"${3}")
	return content, nil
}

// driftExtras reports disagreement in the two generated settings that are not
// the cron.
func (s Schedule) driftExtras(workflowPath string) (string, error) {
	timeout, found, err := WorkflowTimeout(workflowPath)
	if err != nil {
		return "", err
	}
	if !found {
		return fmt.Sprintf("%s has no %s marker, so the nightly timeout is unmanaged",
			workflowPath, TimeoutMarker), nil
	}
	if timeout != s.TimeoutMinutes {
		return fmt.Sprintf("%s says timeout_minutes %d but %s says %d",
			Path, s.TimeoutMinutes, workflowPath, timeout), nil
	}

	profile, found, err := WorkflowProfile(workflowPath)
	if err != nil {
		return "", err
	}
	if !found {
		return fmt.Sprintf("%s has no schedule profile expression", workflowPath), nil
	}
	if profile != s.Profile {
		return fmt.Sprintf("%s says profile %q but %s runs %q on a schedule",
			Path, s.Profile, workflowPath, profile), nil
	}
	return "", nil
}
