package state

import (
	"os"
	"path/filepath"
	"testing"
)

// An older ia release stored a WSL record under the plain tool name, with
// "env":"wsl" inside the entry. uninstall must still be able to remove it.
func TestLegacyPlaceKeyIsRemoved(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "state.json")
	old := `{
  "schema": 1,
  "installed": {
    "git": {"name": "git", "version": "2.47.0", "manager": "winget", "installed_at": "2026-12-13T13:15:36Z"},
    "jq": {"name": "jq", "version": "1.8.1", "manager": "apt", "env": "wsl", "installed_at": "2026-12-13T15:01:38Z"}
  }
}`
	if err := os.WriteFile(path, []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	s := New(dir)

	if _, ok := s.GetEnv("jq", "wsl"); !ok {
		t.Fatal("legacy wsl record should be readable with the place key")
	}
	if err := s.Remove("jq", "wsl"); err != nil {
		t.Fatal(err)
	}
	if _, ok := s.GetEnv("jq", "wsl"); ok {
		t.Fatal("Remove(jq, wsl) should delete the legacy record")
	}
	if _, ok := s.GetEnv("git", "host"); !ok {
		t.Fatal("the host record must stay")
	}
	if entries, err := s.List(); err != nil || len(entries) != 1 {
		t.Fatalf("want 1 entry left, got %d (%v)", len(entries), err)
	}
}
