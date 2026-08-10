// Package ghsummary puts results where a developer will actually see them.
//
// A verdict buried on line 3,000 of a job log is a verdict nobody reads. GitHub
// gives two places that are genuinely in the way, and this package writes to
// both:
//
//   - GITHUB_STEP_SUMMARY, rendered as Markdown at the top of the run page.
//     This is the board: what passed, what failed, at which layer.
//   - Workflow commands (::error, ::warning), which become annotations shown on
//     the run page and, when they carry a file and line, inline on the pull
//     request diff.
//
// Both degrade to nothing outside GitHub Actions. The same binary runs on a
// laptop, and a laptop run must not print ::error lines at somebody.
package ghsummary

import (
	"fmt"
	"io"
	"os"
	"strings"
)

// Writer appends Markdown to the job summary.
//
// A no-op when GITHUB_STEP_SUMMARY is unset, so callers never have to ask
// whether they are in CI. Errors are deliberately swallowed: failing a test run
// because a summary file could not be appended to would be the tail wagging the
// dog.
type Writer struct {
	out io.WriteCloser
}

// Open returns a writer for the job summary, or a no-op writer off GitHub.
func Open() *Writer {
	path := os.Getenv("GITHUB_STEP_SUMMARY")
	if path == "" {
		return &Writer{}
	}
	file, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return &Writer{}
	}
	return &Writer{out: file}
}

// Active reports whether anything is actually being written.
func (w *Writer) Active() bool { return w != nil && w.out != nil }

// Printf appends a line.
func (w *Writer) Printf(format string, args ...any) {
	if !w.Active() {
		return
	}
	fmt.Fprintf(w.out, format+"\n", args...)
}

// Close releases the file.
func (w *Writer) Close() {
	if w.Active() {
		_ = w.out.Close()
		w.out = nil
	}
}

// Table writes a Markdown table. Rows shorter than the header are padded, so a
// caller building rows in a loop cannot produce a table GitHub renders as raw
// text.
func (w *Writer) Table(header []string, rows [][]string) {
	if !w.Active() || len(header) == 0 {
		return
	}
	w.Printf("| %s |", strings.Join(header, " | "))
	w.Printf("|%s", strings.Repeat("---|", len(header)))
	for _, row := range rows {
		cells := make([]string, len(header))
		for i := range cells {
			if i < len(row) {
				cells[i] = escape(row[i])
			}
		}
		w.Printf("| %s |", strings.Join(cells, " | "))
	}
	w.Printf("")
}

// escape keeps a cell inside its cell. A pipe in a command line — and there are
// plenty — otherwise splits the row and shifts every column after it.
func escape(cell string) string {
	cell = strings.ReplaceAll(cell, "|", "\\|")
	return strings.ReplaceAll(cell, "\n", " ")
}

// Level is an annotation's severity.
type Level string

const (
	LevelError   Level = "error"
	LevelWarning Level = "warning"
	LevelNotice  Level = "notice"
)

// Annotation is one marker on the run, and on the diff when File is set.
type Annotation struct {
	Level   Level
	Title   string
	Message string
	// File and Line put the marker on the pull request diff. Optional: a
	// cluster failure has no source line, and inventing one would point at code
	// that is not the problem.
	File string
	Line int
}

// Annotate emits a workflow command. Off GitHub it prints nothing, because a
// developer running this at a terminal is already reading the real output.
func Annotate(a Annotation) {
	if os.Getenv("GITHUB_ACTIONS") != "true" {
		return
	}
	var parts []string
	if a.Title != "" {
		parts = append(parts, "title="+command(a.Title))
	}
	if a.File != "" {
		parts = append(parts, "file="+command(a.File))
		if a.Line > 0 {
			parts = append(parts, fmt.Sprintf("line=%d", a.Line))
		}
	}
	prefix := "::" + string(a.Level)
	if len(parts) > 0 {
		prefix += " " + strings.Join(parts, ",")
	}
	fmt.Printf("%s::%s\n", prefix, command(a.Message))
}

// command escapes the characters that would otherwise end the workflow command
// early. A message containing a newline silently truncates without this, which
// loses exactly the detail somebody needed.
func command(text string) string {
	replacer := strings.NewReplacer(
		"%", "%25", "\r", "%0D", "\n", "%0A", ":", "%3A", ",", "%2C")
	return replacer.Replace(text)
}

// Output sets a workflow output so a later job can read it. The gate job reads
// every earlier job's verdict this way rather than re-deriving it.
func Output(name, value string) {
	path := os.Getenv("GITHUB_OUTPUT")
	if path == "" {
		return
	}
	file, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer func() { _ = file.Close() }()
	// The heredoc form, because a verdict reason is free text and a value
	// containing a newline breaks the name=value form in a way that silently
	// swallows everything after it.
	fmt.Fprintf(file, "%s<<__OPENCLI_EOF__\n%s\n__OPENCLI_EOF__\n", name, value)
}
