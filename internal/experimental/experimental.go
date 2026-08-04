// Package experimental adds stages to the command table that the CLI's own
// command tree does not produce.
//
// The seven lifecycle stages are a fact: every command declares one, and the
// generator reads them out of the binary. A stage here is the bench's opinion
// about how a feature should be exercised — Kafka is a scenario across
// existing commands, not a new part of a cluster's life — so it is loaded
// separately, marked experimental, and drawn differently.
//
// Keeping the two apart matters. A reader should be able to tell which parts
// of the page come from the binary and which come from us.
package experimental

import (
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

// Command is one ready-to-run invocation in an experimental stage.
type Command struct {
	ID       string   `yaml:"id"       json:"id"`
	Task     string   `yaml:"task"     json:"task"`
	Short    string   `yaml:"short"    json:"short"`
	Ready    string   `yaml:"ready"    json:"ready"`
	Plain    string   `yaml:"plain"    json:"plain"`
	Metaphor string   `yaml:"metaphor" json:"metaphor"`
	Needs    []string `yaml:"needs"    json:"needs"`
	Mutating bool     `yaml:"mutating" json:"mutating"`
}

// Stage is an added band in the command table.
type Stage struct {
	ID           string    `yaml:"id"           json:"id"`
	Name         string    `yaml:"name"         json:"name"`
	Experimental bool      `yaml:"experimental" json:"experimental"`
	After        string    `yaml:"after"        json:"after"`
	Colour       string    `yaml:"colour"       json:"colour"`
	OnColour     string    `yaml:"on_colour"    json:"on_colour"`
	Summary      string    `yaml:"summary"      json:"summary"`
	Commands     []Command `yaml:"commands"     json:"commands"`
}

type file struct {
	Stages []Stage `yaml:"stages"`
}

// Load reads config/experimental-stages.yaml. A missing file is not an error:
// the extra stages are additions, and the console's job is the command table
// with or without them.
func Load(root string) []Stage {
	raw, err := os.ReadFile(filepath.Join(root, "config", "experimental-stages.yaml"))
	if err != nil {
		return nil
	}
	var parsed file
	if err := yaml.Unmarshal(raw, &parsed); err != nil {
		return nil
	}
	return parsed.Stages
}

// InsertOrder returns the stage order with the experimental stages placed
// after the stage each one names. A stage whose `after` names nothing real
// goes at the end rather than disappearing.
func InsertOrder(order []string, stages []Stage) []string {
	out := make([]string, 0, len(order)+len(stages))
	placed := map[string]bool{}

	for _, stage := range order {
		out = append(out, stage)
		for _, extra := range stages {
			if extra.After == stage && !placed[extra.ID] {
				out = append(out, extra.ID)
				placed[extra.ID] = true
			}
		}
	}
	for _, extra := range stages {
		if !placed[extra.ID] {
			out = append(out, extra.ID)
		}
	}
	return out
}

// Reference substitutes {{ref}} with an environment's own org/cluster, so one
// definition serves every environment rather than four near-copies.
func Reference(ready, org, cluster string) string {
	reference := cluster
	if org != "" && cluster != "" && !strings.Contains(cluster, "/") {
		reference = org + "/" + cluster
	}
	return strings.ReplaceAll(ready, "{{ref}}", reference)
}
