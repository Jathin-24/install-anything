// Package state remembers which tools ia installed, so `ia list` and
// `ia upgrade --all` work like pip's list/upgrade.
//
// A tool can be tracked once per place: once on this PC (host), once
// inside WSL, and once in Docker. The file key is name + place, so
// installing jq in WSL does not erase the Docker record for jq.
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

func (e Entry) place() string {
	switch e.Env {
	case "wsl", "docker":
		return e.Env
	default:
		return "host"
	}
}

// Key is the file key for one entry: name for host (so old files stay
// readable), name+""+env for wsl/docker.
func (e Entry) Key() string {
	if p := e.place(); p != "host" {
		return e.Name + "@" + p
	}
	return e.Name
}

func keyFor(name, env string) string {
	return Entry{Name: name, Env: env}.Key()
}

// CorruptError marks a state file that cannot be read. Callers can show
// the user how to fix it instead of a raw file error.
type CorruptError struct {
	Path string
	Err  error
}

func (e *CorruptError) Error() string {
	return "state file is corrupt (" + e.Path + "): " + e.Err.Error() + " - run `ia doctor --fix-state` to back it up and start clean, or restore it from a copy"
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
		return f, &CorruptError{Path: s.path, Err: err}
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
	sort.Slice(out, func(i, j int) bool {
		if out[i].Name != out[j].Name {
			return out[i].Name < out[j].Name
		}
		return out[i].place() < out[j].place()
	})
	return out, nil
}

// Get returns one entry. With no env it returns the host entry, and
// falls back to any place when there is no host entry (old behaviour
// for callers that only know the name).
func (s *Store) Get(name string, env ...string) (Entry, bool) {
	f, err := s.read()
	if err != nil {
		return Entry{}, false
	}
	if len(env) > 0 && env[0] != "" {
		e, ok := f.Installed[keyFor(name, env[0])]
		return e, ok
	}
	if e, ok := f.Installed[name]; ok {
		return e, true
	}
	for _, key := range []string{name + "@wsl", name + "@docker"} {
		if e, ok := f.Installed[key]; ok {
			return e, true
		}
	}
	return Entry{}, false
}

// GetEnv returns the entry for one place exactly (host = no suffix).
func (s *Store) GetEnv(name, env string) (Entry, bool) {
	f, err := s.read()
	if err != nil {
		return Entry{}, false
	}
	e, ok := f.Installed[keyFor(name, env)]
	return e, ok
}

// HasEnv reports whether a tool is tracked in a place.
func (s *Store) HasEnv(name, env string) bool {
	_, ok := s.GetEnv(name, env)
	return ok
}

// BackupCorrupt moves a corrupt state file aside (state.json.corrupt-<time>)
// and starts a fresh empty file. It returns the backup path.
func (s *Store) BackupCorrupt() (string, error) {
	backup := s.path + ".corrupt-" + time.Now().UTC().Format("20060102-150405")
	if _, err := os.Stat(s.path); err == nil {
		if err := os.Rename(s.path, backup); err != nil {
			return "", err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	if err := s.write(file{Schema: 1, Installed: map[string]Entry{}}); err != nil {
		return backup, err
	}
	return backup, nil
}

// Record adds or replaces an entry for its place, keeping the original
// install time when the tool was already tracked in that place. A host
// entry keeps the plain name key, so old files stay valid.
func (s *Store) Record(e Entry) error {
	f, err := s.read()
	if err != nil {
		return err
	}
	key := e.Key()
	if e.Env == "" {
		e.Env = "host"
	}
	if old, ok := f.Installed[key]; ok && e.InstalledAt.IsZero() {
		e.InstalledAt = old.InstalledAt
	}
	if e.InstalledAt.IsZero() {
		e.InstalledAt = time.Now().UTC()
	}
	f.Installed[key] = e
	return s.write(f)
}

// Remove deletes entries. With no env it deletes every place for the
// tool. With an env it deletes only that place.
func (s *Store) Remove(name string, env ...string) error {
	f, err := s.read()
	if err != nil {
		return err
	}
	if len(env) > 0 && env[0] != "" {
		delete(f.Installed, keyFor(name, env[0]))
	} else {
		delete(f.Installed, name)
		delete(f.Installed, name+"@wsl")
		delete(f.Installed, name+"@docker")
	}
	return s.write(f)
}
