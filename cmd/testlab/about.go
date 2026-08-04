package main

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

// The "What is openCenter" panel: the digital-city diagram and the table that
// goes with it.
//
// The table is data rather than markup because it is the same metaphor the
// command table's "like building a city" column uses, and two copies of a
// metaphor drift. Keeping it in config/ means they can be compared.

// Overview is config/what-is-opencenter.yaml.
type Overview struct {
	Title      string      `yaml:"title"      json:"title"`
	Lead       string      `yaml:"lead"       json:"lead"`
	Image      []string    `yaml:"image"      json:"-"`
	ImageAlt   string      `yaml:"image_alt"  json:"image_alt"`
	Components []Component `yaml:"components" json:"components"`
	// ImageURL is the route the page loads, set only when a file was found.
	// Empty means the panel shows the table alone rather than a broken image.
	ImageURL string `yaml:"-" json:"image_url,omitempty"`
}

// Component is one row: what it is, what it is like, what it does.
type Component struct {
	Number   int    `yaml:"n"        json:"n"`
	Name     string `yaml:"name"     json:"name"`
	Metaphor string `yaml:"metaphor" json:"metaphor"`
	Role     string `yaml:"role"     json:"role"`
}

// loadOverview reads the panel, and locates the diagram if it is there.
//
// A missing file is not an error. The bench does not ship the picture — it is
// an illustration somebody drops in — and a console that refused to start
// without it would be holding the whole page hostage to an optional image.
func loadOverview(root string) *Overview {
	raw, err := os.ReadFile(filepath.Join(root, "config", "what-is-opencenter.yaml"))
	if err != nil {
		return nil
	}
	var overview Overview
	if err := yaml.Unmarshal(raw, &overview); err != nil {
		return nil
	}
	for _, candidate := range overview.Image {
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(candidate))); err == nil {
			overview.ImageURL = "/assets/city"
			break
		}
	}
	return &overview
}

// handleAsset serves the diagram.
//
// It serves exactly the candidates the configuration names and nothing else.
// The obvious alternative — a path parameter under a directory — is a file
// server reachable without credentials, and every one of those is a traversal
// bug waiting for someone to write it slightly wrong. There is one picture, so
// there is one route and no parameter to get wrong.
func (c *console) handleAsset(w http.ResponseWriter, r *http.Request) {
	if c.overview == nil {
		http.NotFound(w, r)
		return
	}
	for _, candidate := range c.overview.Image {
		path := filepath.Join(c.root, filepath.FromSlash(candidate))
		info, err := os.Stat(path)
		if err != nil || info.IsDir() {
			continue
		}
		w.Header().Set("Content-Type", contentTypeFor(candidate))
		// Long enough to stop a re-fetch on every render, short enough that
		// replacing the picture shows up without an explanation.
		w.Header().Set("Cache-Control", "public, max-age=300")
		http.ServeFile(w, r, path)
		return
	}
	http.NotFound(w, r)
}

func contentTypeFor(name string) string {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".png":
		return "image/png"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".webp":
		return "image/webp"
	case ".svg":
		// Served as a picture, not as a document. An SVG rendered as
		// image/svg+xml in a top-level context can carry script; as an <img>
		// source it cannot, and this route only ever feeds an <img>.
		return "image/svg+xml"
	}
	return "application/octet-stream"
}
