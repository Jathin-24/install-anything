package cli

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Jathin-24/install-anything/internal/executor"
	"github.com/Jathin-24/install-anything/internal/planner"
)

var errTest = errors.New("exit status 100")

func TestBundleSaveShowInstallAndDelete(t *testing.T) {
	a, h, out, _ := newHostApp(t, "")

	if code := run(a, "bundle", "save", "dev", "git", "node"); code != 0 {
		t.Fatalf("save exit %d", code)
	}
	out.Reset()
	if code := run(a, "bundle", "show", "dev"); code != 0 || !strings.Contains(out.String(), "git") || !strings.Contains(out.String(), "bundle:dev") {
		t.Fatalf("show: %d\n%s", code, out)
	}
	out.Reset()
	if code := run(a, "bundle", "list"); code != 0 || !strings.Contains(out.String(), "dev") {
		t.Fatalf("list: %d\n%s", code, out)
	}
	// Install the bundle dry-run: git must appear in a plan.
	out.Reset()
	if code := run(a, "install", "bundle:dev", "--dry-run"); code != 0 || !strings.Contains(out.String(), "install git") {
		t.Fatalf("bundle install dry-run: %d\n%s", code, out)
	}
	if len(h.ran) != 0 {
		t.Fatalf("dry-run ran commands: %v", h.ran)
	}
	// Real install of the bundle installs git.
	if code := run(a, "install", "bundle:dev", "--yes"); code != 0 {
		t.Fatalf("bundle install exit %d", code)
	}
	foundGit := false
	for _, s := range h.ran {
		if strings.Contains(s, "install") && strings.Contains(s, "git") {
			foundGit = true
		}
	}
	if !foundGit {
		t.Fatalf("bundle install did not install git: %v", h.ran)
	}
	if code := run(a, "bundle", "delete", "dev"); code != 0 {
		t.Fatalf("delete exit %d", code)
	}
	if code := run(a, "install", "bundle:dev", "--dry-run"); code != 1 {
		t.Fatalf("deleted bundle should fail, got %d", code)
	}
}

func TestBundleRejectsUnknownTool(t *testing.T) {
	a, _, _, _ := newHostApp(t, "")
	if code := run(a, "bundle", "save", "bad", "nopenope"); code != 1 {
		t.Fatalf("want exit 1, got %d", code)
	}
}

func TestExportImportRoundTrip(t *testing.T) {
	a, h, out, errb := newHostApp(t, "")

	// Install git so there is something to export.
	if code := run(a, "install", "git", "--yes"); code != 0 {
		t.Fatalf("install git exit %d", code)
	}
	// Export to stdout.
	out.Reset()
	if code := run(a, "export"); code != 0 || !strings.Contains(out.String(), `"name": "git"`) {
		t.Fatalf("export: %d\n%s\nerr=%s", code, out, errb)
	}
	doc := out.String()
	// Export to a file.
	path := filepath.Join(t.TempDir(), "tools.json")
	if code := run(a, "export", "--output", path); code != 0 {
		t.Fatalf("export file exit %d", code)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"name": "git"`) {
		t.Fatalf("export file missing git:\n%s", data)
	}

	// Fresh app: import from the file. Git is already present in this
	// fake host, so this must succeed and record state.
	a2, _, _, _ := newHostApp(t, "")
	a2.Scanner = a.Scanner
	// a2 shares the same fake host bins via a.Scanner.
	if code := run(a2, "import", path, "--yes"); code != 0 {
		t.Fatalf("import exit %d", code)
	}
	entries, _ := a2.store().List()
	if len(entries) != 1 || entries[0].Name != "git" {
		t.Fatalf("import did not record git: %+v", entries)
	}
	_ = doc
	_ = h
}

func TestImportRejectsBadFile(t *testing.T) {
	a, _, _, _ := newHostApp(t, "")
	bad := filepath.Join(t.TempDir(), "bad.json")
	if err := os.WriteFile(bad, []byte(`{"schema":99,"tools":[]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if code := run(a, "import", bad, "--yes"); code != 1 {
		t.Fatalf("want exit 1, got %d", code)
	}
}

func TestFixHintOnFailure(t *testing.T) {
	a, h, _, errb := newHostApp(t, "")
	h.failRun = true
	if code := run(a, "install", "git", "--yes"); code != 1 {
		t.Fatalf("want exit 1, got %d", code)
	}
	if !strings.Contains(errb.String(), "Fix hint:") {
		t.Fatalf("expected a fix hint, got:\n%s", errb)
	}
}

func TestFixHintText(t *testing.T) {
	plan := &planner.Plan{Preset: "git", Env: "host"}
	se := &executor.StepError{Index: 1, Step: planner.Step{Argv: []string{"apt-get", "update"}}, Err: errTest, Output: "E: Could not get lock /var/lib/dpkg/lock-frontend"}
	h := fixHint(plan, se)
	if !strings.Contains(h, "Fix hint:") {
		t.Fatalf("missing hint: %q", h)
	}
	if !strings.Contains(h, "busy") {
		t.Fatalf("unexpected hint: %q", h)
	}
}
