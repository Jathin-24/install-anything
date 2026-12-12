package state

import (
	"os"
	"testing"
	"time"
)

func TestRecordListRemove(t *testing.T) {
	s := New(t.TempDir())
	if list, err := s.List(); err != nil || len(list) != 0 {
		t.Fatalf("empty store: %v %v", list, err)
	}
	if err := s.Record(Entry{Name: "node", Version: "20.1.0", Manager: "brew"}); err != nil {
		t.Fatal(err)
	}
	if err := s.Record(Entry{Name: "git", Version: "2.43.0", Manager: "apt"}); err != nil {
		t.Fatal(err)
	}
	list, _ := s.List()
	if len(list) != 2 || list[0].Name != "git" || list[1].Name != "node" {
		t.Fatalf("not sorted: %+v", list)
	}
	if e, ok := s.Get("git"); !ok || e.Manager != "apt" || e.InstalledAt.IsZero() {
		t.Fatalf("get: %+v %v", e, ok)
	}
	if err := s.Remove("git"); err != nil {
		t.Fatal(err)
	}
	if _, ok := s.Get("git"); ok {
		t.Fatal("git should be gone")
	}
	if err := s.Remove("never-there"); err != nil {
		t.Fatalf("removing a missing entry must not fail: %v", err)
	}
}

func TestRecordKeepsOriginalInstallTime(t *testing.T) {
	s := New(t.TempDir())
	first := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	s.Record(Entry{Name: "git", Manager: "apt", InstalledAt: first})
	s.Record(Entry{Name: "git", Manager: "apt", Version: "2.44.0"})
	e, _ := s.Get("git")
	if !e.InstalledAt.Equal(first) || e.Version != "2.44.0" {
		t.Fatalf("got %+v", e)
	}
}

func TestCorruptFileIsReportedNotOverwritten(t *testing.T) {
	dir := t.TempDir()
	s := New(dir)
	os.WriteFile(s.Path(), []byte("{not json"), 0o600)
	if _, err := s.List(); err == nil {
		t.Fatal("expected a corrupt-state error")
	}
	if err := s.Record(Entry{Name: "x", Manager: "apt"}); err == nil {
		t.Fatal("must refuse to overwrite a corrupt file")
	}
	if data, _ := os.ReadFile(s.Path()); string(data) != "{not json" {
		t.Fatal("corrupt file was modified")
	}
}

func TestDefaultDirHonoursIAHome(t *testing.T) {
	t.Setenv("IA_HOME", "/custom/place")
	if DefaultDir() != "/custom/place" {
		t.Fatalf("got %s", DefaultDir())
	}
}
