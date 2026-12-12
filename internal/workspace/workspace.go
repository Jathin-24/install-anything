// Package workspace defines portable, project-local ia workspace files.
package workspace

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

const SchemaVersion = 1

var (
	namePattern    = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,39}$`)
	repoPattern    = regexp.MustCompile(`^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$`)
	versionPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._+-]{0,63}$`)
)

// Workspace lists presets that make up a repeatable project environment.
type Workspace struct {
	Schema      int    `json:"schema"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Tools       []Tool `json:"tools"`
}

// Tool is either a local preset name or an approved gh:owner/repo alias.
type Tool struct {
	Name    string `json:"name"`
	Version string `json:"version,omitempty"`
}

// Validate checks the portable file format and rejects duplicate entries.
func (w *Workspace) Validate() error {
	if w.Schema != SchemaVersion {
		return fmt.Errorf("unsupported workspace schema %d (this ia understands %d)", w.Schema, SchemaVersion)
	}
	if !namePattern.MatchString(w.Name) {
		return fmt.Errorf("invalid workspace name %q (use lowercase letters, digits, and hyphens)", w.Name)
	}
	if strings.TrimSpace(w.Description) != w.Description {
		return errors.New("workspace description must not have leading or trailing whitespace")
	}
	if len(w.Tools) > 50 {
		return errors.New("workspace cannot contain more than 50 tools")
	}
	seen := make(map[string]bool, len(w.Tools))
	for _, tool := range w.Tools {
		name := strings.TrimSpace(tool.Name)
		if name == "" || name != tool.Name {
			return errors.New("tool names must be non-empty and have no surrounding whitespace")
		}
		if strings.HasPrefix(strings.ToLower(name), "gh:") {
			repo := name[3:]
			if !repoPattern.MatchString(repo) {
				return fmt.Errorf("invalid GitHub project reference %q", name)
			}
		} else if !namePattern.MatchString(name) {
			return fmt.Errorf("invalid preset name %q", name)
		}
		if tool.Version != "" && !versionPattern.MatchString(tool.Version) {
			return fmt.Errorf("%s: invalid version %q", name, tool.Version)
		}
		if strings.HasPrefix(strings.ToLower(name), "gh:") && tool.Version != "" {
			return fmt.Errorf("%s: version pinning for GitHub aliases is not supported yet; use the mapped preset name", name)
		}
		key := strings.ToLower(name)
		if seen[key] {
			return fmt.Errorf("duplicate workspace tool %q", name)
		}
		seen[key] = true
	}
	return nil
}

// Load reads, strictly decodes, and validates a workspace file.
func Load(path string) (*Workspace, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var w Workspace
	if err := dec.Decode(&w); err != nil {
		return nil, fmt.Errorf("%s: invalid workspace JSON: %w", path, err)
	}
	if err := w.Validate(); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return &w, nil
}

// Save writes a workspace atomically with private file permissions.
func Save(path string, w *Workspace) error {
	if err := w.Validate(); err != nil {
		return err
	}
	data, err := json.MarshalIndent(w, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".workspace-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(append(data, '\n')); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
