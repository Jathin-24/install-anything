package workspace

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWorkspaceValidate(t *testing.T) {
	valid := Workspace{
		Schema: SchemaVersion,
		Name:   "student-go",
		Tools:  []Tool{{Name: "git"}, {Name: "gh:golang/go"}, {Name: "node", Version: "20"}},
	}
	if err := valid.Validate(); err != nil {
		t.Fatalf("valid workspace rejected: %v", err)
	}
	for _, tc := range []struct {
		name string
		edit func(*Workspace)
	}{
		{"unsupported schema", func(w *Workspace) { w.Schema = 2 }},
		{"bad name", func(w *Workspace) { w.Name = "../oops" }},
		{"duplicate tools", func(w *Workspace) { w.Tools = []Tool{{Name: "git"}, {Name: "GIT"}} }},
		{"bad repository", func(w *Workspace) { w.Tools = []Tool{{Name: "gh:owner/a/../repo"}} }},
		{"bad version", func(w *Workspace) { w.Tools = []Tool{{Name: "node", Version: "20;bad"}} }},
		{"versioned repo alias", func(w *Workspace) { w.Tools = []Tool{{Name: "gh:golang/go", Version: "1.22"}} }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := valid
			w.Tools = append([]Tool(nil), valid.Tools...)
			tc.edit(&w)
			if err := w.Validate(); err == nil {
				t.Fatal("expected invalid workspace to be rejected")
			}
		})
	}
}

func TestLoadRejectsUnknownFields(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ia.workspace.json")
	err := os.WriteFile(path, []byte(`{"schema":1,"name":"tools","tools":[{"name":"git"}],"run":"echo bad"}`), 0o600)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil || !strings.Contains(err.Error(), "unknown field") {
		t.Fatalf("want unknown field error, got %v", err)
	}
}

func TestSaveAndLoadWorkspace(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "ia.workspace.json")
	want := &Workspace{Schema: SchemaVersion, Name: "student-go", Tools: []Tool{{Name: "gh:golang/go"}, {Name: "git"}}}
	if err := Save(path, want); err != nil {
		t.Fatal(err)
	}
	got, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != want.Name || len(got.Tools) != len(want.Tools) {
		t.Fatalf("loaded workspace = %#v", got)
	}
}
