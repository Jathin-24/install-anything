// Package preset defines the JSON preset format and loads/validates presets.
//
// A preset is pure data: how to detect a tool, and which package(s) provide it
// on each package manager. Presets cannot contain shell commands, which is what
// keeps ia safe to run with community-written presets.
package preset

import (
	"bytes"
	"embed"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/Jathin-24/install-anything/internal/pkgmgr"
)

//go:embed builtin/*.json
var builtinFS embed.FS

// SchemaVersion is the preset format version understood by this build.
const SchemaVersion = 1

// Probe is one way of detecting an installed tool: run Command and read the
// version from its output using VersionRegex (first capture group).
type Probe struct {
	Command      []string `json:"command"`
	VersionRegex string   `json:"version_regex,omitempty"`
}

// Method says how a package manager installs the tool.
type Method struct {
	Manager  string   `json:"manager"`
	Packages []string `json:"packages"`
	// OS optionally restricts the method to some GOOS values.
	OS []string `json:"os,omitempty"`
	// Cask marks a Homebrew cask (macOS GUI apps).
	Cask bool `json:"cask,omitempty"`
	// VersionPackages replaces Packages when a version is requested. Each entry
	// may use {version} (as typed) and {major} (first number).
	VersionPackages []string `json:"version_packages,omitempty"`
	Notes           string   `json:"notes,omitempty"`
}

// Preset describes one installable tool.
type Preset struct {
	Schema      int      `json:"schema"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Homepage    string   `json:"homepage,omitempty"`
	Tags        []string `json:"tags,omitempty"`
	Detect      []Probe  `json:"detect"`
	Methods     []Method `json:"methods"`
}

var (
	nameRe    = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,39}$`)
	pkgRe     = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9+._:@=/-]{0,99}$`)
	binRe     = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._+-]{0,63}$`)
	validOS   = map[string]bool{"linux": true, "darwin": true, "windows": true}
	versionPH = strings.NewReplacer("{version}", "1.0", "{major}", "1")
)

// Validate checks that a preset is well formed and safe.
func (p *Preset) Validate() error {
	if p.Schema != SchemaVersion {
		return fmt.Errorf("unsupported schema %d (this ia understands %d)", p.Schema, SchemaVersion)
	}
	if !nameRe.MatchString(p.Name) {
		return fmt.Errorf("invalid name %q (use lowercase letters, digits, . _ -)", p.Name)
	}
	if strings.TrimSpace(p.Description) == "" {
		return fmt.Errorf("%s: description is required", p.Name)
	}
	if len(p.Detect) == 0 {
		return fmt.Errorf("%s: at least one detect probe is required", p.Name)
	}
	for i, d := range p.Detect {
		if len(d.Command) == 0 || !binRe.MatchString(d.Command[0]) {
			return fmt.Errorf("%s: detect[%d]: command must start with a bare program name", p.Name, i)
		}
		if d.VersionRegex != "" {
			re, err := regexp.Compile(d.VersionRegex)
			if err != nil {
				return fmt.Errorf("%s: detect[%d]: bad version_regex: %v", p.Name, i, err)
			}
			if re.NumSubexp() < 1 {
				return fmt.Errorf("%s: detect[%d]: version_regex needs one capture group", p.Name, i)
			}
		}
	}
	if len(p.Methods) == 0 {
		return fmt.Errorf("%s: at least one method is required", p.Name)
	}
	for i, m := range p.Methods {
		if _, ok := pkgmgr.Get(m.Manager); !ok {
			return fmt.Errorf("%s: methods[%d]: unknown manager %q (known: %s)", p.Name, i, m.Manager, strings.Join(pkgmgr.Names(), ", "))
		}
		if len(m.Packages) == 0 {
			return fmt.Errorf("%s: methods[%d]: packages is empty", p.Name, i)
		}
		for _, pk := range m.Packages {
			if !pkgRe.MatchString(pk) {
				return fmt.Errorf("%s: methods[%d]: invalid package name %q", p.Name, i, pk)
			}
		}
		for _, pk := range m.VersionPackages {
			if !pkgRe.MatchString(versionPH.Replace(pk)) {
				return fmt.Errorf("%s: methods[%d]: invalid version package %q", p.Name, i, pk)
			}
		}
		for _, o := range m.OS {
			if !validOS[o] {
				return fmt.Errorf("%s: methods[%d]: unknown os %q", p.Name, i, o)
			}
		}
	}
	return nil
}

// Parse decodes and validates one preset. Unknown fields are rejected so typos
// in hand-written presets are caught instead of silently ignored.
func Parse(data []byte) (*Preset, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var p Preset
	if err := dec.Decode(&p); err != nil {
		return nil, fmt.Errorf("invalid JSON: %w", err)
	}
	if err := p.Validate(); err != nil {
		return nil, err
	}
	return &p, nil
}

// LoadFile reads and validates a preset file.
func LoadFile(path string) (*Preset, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	p, err := Parse(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return p, nil
}

// Registry is a set of presets keyed by name.
type Registry struct {
	byName        map[string]*Preset
	builtinByName map[string]*Preset
}

// NewRegistry loads the built-in presets, then overlays every *.json file in
// userDir (if it exists) and every extra file. Later sources win.
func NewRegistry(userDir string, extra ...string) (*Registry, error) {
	r := &Registry{byName: map[string]*Preset{}, builtinByName: map[string]*Preset{}}
	entries, err := builtinFS.ReadDir("builtin")
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		data, err := builtinFS.ReadFile("builtin/" + e.Name())
		if err != nil {
			return nil, err
		}
		p, err := Parse(data)
		if err != nil {
			return nil, fmt.Errorf("builtin %s: %w", e.Name(), err)
		}
		r.byName[p.Name] = p
		r.builtinByName[p.Name] = p
	}
	if userDir != "" {
		files, _ := filepath.Glob(filepath.Join(userDir, "*.json"))
		sort.Strings(files)
		for _, f := range files {
			p, err := LoadFile(f)
			if err != nil {
				return nil, err
			}
			r.byName[p.Name] = p
		}
	}
	for _, f := range extra {
		p, err := LoadFile(f)
		if err != nil {
			return nil, err
		}
		r.byName[p.Name] = p
	}
	return r, nil
}

// Get returns the preset with the given name.
func (r *Registry) Get(name string) (*Preset, bool) {
	p, ok := r.byName[strings.ToLower(name)]
	return p, ok
}

// GetBuiltin returns a preset embedded in the binary, ignoring user overrides.
func (r *Registry) GetBuiltin(name string) (*Preset, bool) {
	p, ok := r.builtinByName[strings.ToLower(name)]
	return p, ok
}

// All returns all presets sorted by name.
func (r *Registry) All() []*Preset {
	out := make([]*Preset, 0, len(r.byName))
	for _, p := range r.byName {
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// Search returns presets whose name, description or tags contain q. An empty
// query returns everything.
func (r *Registry) Search(q string) []*Preset {
	q = strings.ToLower(strings.TrimSpace(q))
	if q == "" {
		return r.All()
	}
	var out []*Preset
	for _, p := range r.All() {
		hay := strings.ToLower(p.Name + " " + p.Description + " " + strings.Join(p.Tags, " "))
		if strings.Contains(hay, q) {
			out = append(out, p)
		}
	}
	return out
}
