// Package state remembers which tools ia installed, so `ia list` and
// `ia upgrade --all` work like pip's list/upgrade.
package state

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"time"
)

// Entry records one tool installed by ia.
type Entry struct {
	Name    string `json:"name"`
	Version string `json:"version,omitempty"`
	Manager string `json:"manager"`
	// Env says where the tool lives: "host" (this system), "wsl" (inside
	// the default WSL distro) or "docker" (inside the ia-<tool> container).
	Env         string    `json:"env,omitempty"`
	InstalledAt time.Time `json:"installed_at"`
}

type file struct {
	Schema    int              `json:"schema"`
	Installed map[string]Entry `json:"installed"`
}

// Store is a JSON file holding Entries.
type Store struct{ path string }

// New returns a Store that keeps its file inside dir.
func New(dir string) *Store { return &Store{path: filepath.Join(dir, "state.json")} }

// DefaultDir is ia's per-user config directory. IA_HOME overrides it.
func DefaultDir() string {
	if d := os.Getenv("IA_HOME"); d != "" {
		return d
	}
	if d, err := os.UserConfigDir(); err == nil {
		return filepath.Join(d, "ia")
	}
	return filepath.Join(os.TempDir(), "ia")
}

// Path returns the state file location.
func (s *Store) Path() string { return s.path }

func (s *Store) read() (file, error) {
	f := file{Schema: 1, Installed: map[string]Entry{}}
	data, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return f, nil
	}
	if err != nil {
		return f, err
	}
	if err := json.Unmarshal(data, &f); err != nil {
		return f, errors.New("state file is corrupt (" + s.path + "): " + err.Error())
	}
	if f.Installed == nil {
		f.Installed = map[string]Entry{}
	}
	return f, nil
}

func (s *Store) write(f file) error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(s.path), ".state-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(append(data, '\n')); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), s.path) // atomic: never leaves a half-written file
}

// List returns all entries sorted by name.
func (s *Store) List() ([]Entry, error) {
	f, err := s.read()
	if err != nil {
		return nil, err
	}
	out := make([]Entry, 0, len(f.Installed))
	for _, e := range f.Installed {
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// Get returns one entry.
func (s *Store) Get(name string) (Entry, bool) {
	f, err := s.read()
	if err != nil {
		return Entry{}, false
	}
	e, ok := f.Installed[name]
	return e, ok
}

// Record adds or replaces an entry, keeping the original install time when the
// tool was already recorded.
func (s *Store) Record(e Entry) error {
	f, err := s.read()
	if err != nil {
		return err
	}
	if old, ok := f.Installed[e.Name]; ok && e.InstalledAt.IsZero() {
		e.InstalledAt = old.InstalledAt
	}
	if e.InstalledAt.IsZero() {
		e.InstalledAt = time.Now().UTC()
	}
	f.Installed[e.Name] = e
	return s.write(f)
}

// Remove deletes an entry (no error if it was not there).
func (s *Store) Remove(name string) error {
	f, err := s.read()
	if err != nil {
		return err
	}
	delete(f.Installed, name)
	return s.write(f)
}
