// Package catalog maps reviewed GitHub projects to data-only install presets.
package catalog

import (
	"bytes"
	"embed"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

//go:embed index.json
var files embed.FS

var repoPattern = regexp.MustCompile(`^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$`)
var presetPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,39}$`)

// Repository is an approved upstream GitHub project and its install preset.
type Repository struct {
	Repo   string `json:"repo"`
	Preset string `json:"preset"`
}

// Index is the versioned community catalog snapshot shipped with ia.
type Index struct {
	Schema       int          `json:"schema"`
	Repositories []Repository `json:"repositories"`
}

// Load reads and validates the embedded catalog snapshot.
func Load() (*Index, error) {
	data, err := files.ReadFile("index.json")
	if err != nil {
		return nil, err
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var index Index
	if err := dec.Decode(&index); err != nil {
		return nil, fmt.Errorf("invalid community catalog: %w", err)
	}
	if err := index.Validate(); err != nil {
		return nil, err
	}
	return &index, nil
}

// Validate checks catalog structure without resolving presets.
func (i *Index) Validate() error {
	if i.Schema != 1 {
		return fmt.Errorf("unsupported catalog schema %d", i.Schema)
	}
	if len(i.Repositories) == 0 {
		return fmt.Errorf("community catalog is empty")
	}
	seen := make(map[string]bool, len(i.Repositories))
	for _, entry := range i.Repositories {
		key := normalizeRepo(entry.Repo)
		if !repoPattern.MatchString(entry.Repo) {
			return fmt.Errorf("invalid GitHub repository %q", entry.Repo)
		}
		if !presetPattern.MatchString(entry.Preset) {
			return fmt.Errorf("%s: invalid preset name %q", entry.Repo, entry.Preset)
		}
		if seen[key] {
			return fmt.Errorf("duplicate GitHub repository %q", entry.Repo)
		}
		seen[key] = true
	}
	return nil
}

// Resolve maps a GitHub shorthand such as gh:owner/repo to a preset name.
func (i *Index) Resolve(shorthand string) (string, bool) {
	shorthand = strings.TrimSpace(shorthand)
	if len(shorthand) < 4 || !strings.EqualFold(shorthand[:3], "gh:") {
		return "", false
	}
	repo := shorthand[3:]
	for _, entry := range i.Repositories {
		if strings.EqualFold(entry.Repo, repo) {
			return entry.Preset, true
		}
	}
	return "", false
}

func normalizeRepo(repo string) string { return strings.ToLower(repo) }
