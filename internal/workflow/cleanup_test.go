package workflow

import "testing"

// Module 30 is the one place the bench claims proof rather than an exit code,
// so the matching behind that claim is asserted rather than assumed.
func TestListsResourceMatchesWholeNamesOnly(t *testing.T) {
	cases := []struct {
		name     string
		resource string
		output   string
		want     bool
	}{
		{"exact line", "test", "test\n", true},
		{"in a table row", "web-01", "| web-01 | ACTIVE |\n", true},
		{"in json", "web-01", `{"name":"web-01","status":"ACTIVE"}`, true},
		{"as a hostname component", "web", "web.example.com\n", true},
		{"among several", "beta", "alpha\nbeta\ngamma\n", true},

		// The regressions strings.Contains produced: a clean teardown reported
		// as a survival because some longer word shared a prefix or a suffix.
		{"longer name sharing a prefix", "test", "test-cluster ACTIVE\n", false},
		{"longer name sharing a suffix", "test", "latest ACTIVE\n", false},
		{"embedded in a longer word", "cluster", "myclusterthing\n", false},
		{"underscore continues the name", "db", "db_backup\n", false},
		{"digits continue the name", "node", "node2\n", false},
		{"nothing at all", "test", "", false},
		{"empty name never matches", "", "anything at all\n", false},

		// A real name appearing after a near miss still has to be found: the
		// scan must not stop at the first rejected candidate.
		{"near miss then a real one", "test", "test-cluster\ntest\n", true},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := listsResource(c.output, c.resource); got != c.want {
				t.Errorf("listsResource(%q, %q) = %v, want %v",
					c.output, c.resource, got, c.want)
			}
		})
	}
}
