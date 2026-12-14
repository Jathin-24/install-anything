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
	"fmt"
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
	// Older files (before one record per place) kept the place inside the
	// entry and used the plain name as the key. Move those to name@place, so
	// uninstall can find them again. A key that is already correct wins.
	for k, e := range f.Installed {
		if e.Env != "wsl" && e.Env != "docker" {
			continue
		}
		want := e.Key()
		if k == want {
			continue
		}
		if _, taken := f.Installed[want]; taken {
			delete(f.Installed, k)
			continue
		}
		delete(f.Installed, k)
		f.Installed[want] = e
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
	if err := tmp.Sync(); err != nil { // write to disk before the swap, so a crash cannot leave a half file
		tmp.Close()
		return err
	}
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmp.Name(), s.path); err != nil {
		// Windows cannot replace a file that is open elsewhere.
		// Try the same dance as self-update: move the old file aside.
		if rbErr := s.replaceOnWindows(tmp.Name()); rbErr != nil {
			return fmt.Errorf("%w (fallback swap also failed: %v)", err, rbErr)
		}
		return nil
	}
	return nil
}

// replaceOnWindows swaps a new state file in when one rename is blocked
// (a reader holds the old file open). The old copy goes to .bak and is
// removed on success; on failure it is put back.
func (s *Store) replaceOnWindows(newPath string) error {
	bak := s.path + ".bak"
	os.Remove(bak)
	if _, err := os.Stat(s.path); err == nil {
		if err := os.Rename(s.path, bak); err != nil {
			return err
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	if err := os.Rename(newPath, s.path); err != nil {
		os.Rename(bak, s.path) // put the old file back
		return err
	}
	os.Remove(bak)
	return nil
}

// HistoryFile is the small log of recent installs, used by `ia undo`.
func (s *Store) HistoryFile() string { return s.path + ".history" }

// HistoryEntry is one finished install step in the history log.
type HistoryEntry struct {
	Name    string    `json:"name"`
	Version string    `json:"version,omitempty"`
	Manager string    `json:"manager"`
	Env     string    `json:"env,omitempty"`
	At      time.Time `json:"at"`
}

// AppendHistory adds one finished install to the log (newest last). Only
// the last 20 entries are kept, so the file stays tiny. A missing or
// corrupt log is treated as empty; history must never break an install.
func (s *Store) AppendHistory(h HistoryEntry) error {
	if h.At.IsZero() {
		h.At = time.Now().UTC()
	}
	entries := s.ReadHistory()
	entries = append(entries, h)
	if len(entries) > 20 {
		entries = entries[len(entries)-20:]
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return err
	}
	data, err := json.Marshal(entries)
	if err != nil {
		return err
	}
	return os.WriteFile(s.HistoryFile(), append(data, '\n'), 0o600)
}

// ReadHistory returns the install log, newest last. A missing or
// corrupt log returns an empty slice, so `ia undo` can say so clearly.
func (s *Store) ReadHistory() []HistoryEntry {
	data, err := os.ReadFile(s.HistoryFile())
	if err != nil {
		return nil
	}
	var entries []HistoryEntry
	if err := json.Unmarshal(data, &entries); err != nil {
		return nil
	}
	return entries
}

// PopHistory removes and returns the newest entry in the log.
func (s *Store) PopHistory() (HistoryEntry, bool) {
	entries := s.ReadHistory()
	if len(entries) == 0 {
		return HistoryEntry{}, false
	}
	last := entries[len(entries)-1]
	entries = entries[:len(entries)-1]
	if len(entries) == 0 {
		os.Remove(s.HistoryFile())
		return last, true
	}
	data, _ := json.Marshal(entries)
	os.WriteFile(s.HistoryFile(), append(data, '\n'), 0o600)
	return last, true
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

// Last reports the most recently installed entry in any place.
// It is empty (ok=false) when ia has tracked nothing yet.
func (s *Store) Last() (Entry, bool) {
	list, err := s.List()
	if err != nil || len(list) == 0 {
		return Entry{}, false
	}
	newest := list[0]
	for _, e := range list[1:] {
		if e.InstalledAt.After(newest.InstalledAt) {
			newest = e
		}
	}
	return newest, true
}

// LockFile is the file that marks one running ia at a time.
func (s *Store) LockFile() string { return s.path + ".lock" }

// ---- one-run lock -----------------------------------------------
// Two terminals running ia at once can overwrite each other's
// list file. AcquireLock creates the lock file before a write
// command runs and ReleaseLock removes it after. When a lock is
// already there, ia refuses to start a write command.

// ErrLocked says another ia is carrying out a job right now.
type ErrLocked struct{ Path string }

func (e *ErrLocked) Error() string {
	return fmt.Sprintf("another ia job is running (lock file %s). Wait for it to finish, then run the same command again. If no ia job is running, delete that lock file by hand.", e.Path)
}

// AcquireLock creates this home's lock file. It returns a release
// function the caller must call (defer it). A dry run never calls it.
func (s *Store) AcquireLock() (func(), error) {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(s.LockFile(), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		if os.IsExist(err) {
			return nil, &ErrLocked{Path: s.LockFile()}
		}
		return nil, err
	}
	fmt.Fprintf(f, "%d\n", os.Getpid())
	f.Close()
	return func() { os.Remove(s.LockFile()) }, nil
}

// RemoveLock deletes a stale lock file. It is only for the user-facing
// doctor fix and for tests; a caller must not remove another job's lock.
func (s *Store) RemoveLock() error {
	if err := os.Remove(s.LockFile()); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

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
