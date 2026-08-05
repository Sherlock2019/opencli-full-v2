package main

import (
	"context"
	"net/http"
	"os/exec"
	"sort"
	"strings"
	"time"
)

const openCLIRepository = "https://github.com/opencenter-cloud/openCenter-cli.git"

func (c *console) handleSourceBranches(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "GET only", http.StatusMethodNotAllowed)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "git", "ls-remote", "--heads", openCLIRepository).Output()
	branches := []string{"main"}
	if err == nil {
		branches = branches[:0]
		for _, line := range strings.Split(string(out), "\n") {
			if _, ref, ok := strings.Cut(line, "\t"); ok {
				branches = append(branches, strings.TrimPrefix(ref, "refs/heads/"))
			}
		}
		sort.Strings(branches)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"repository": openCLIRepository, "default": "main", "branches": branches,
	})
}
