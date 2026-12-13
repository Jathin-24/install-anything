package cli

import (
	"strings"
	"testing"

	"github.com/Jathin-24/install-anything/internal/preset"
	"github.com/Jathin-24/install-anything/internal/scanner"
	"github.com/Jathin-24/install-anything/internal/state"
)

func statusTestPreset() *preset.Preset {
	return &preset.Preset{
		Name: "rust",
		Methods: []preset.Method{
			{Manager: "winget", Packages: []string{"Rustlang.Rustup"}},
		},
	}
}

func TestBuildStatusRow(t *testing.T) {
	p := statusTestPreset()
	info := scanner.Info{OS: "windows", Managers: []string{"winget"}, ManagerInstalled: map[string]string{"winget:rustlang.rustup": "1.29.3"}}

	// Working probe on PATH: the tool version is the probe's, never the
	// manager's package version, and manager shows the real manager, not "path".
	row := buildStatusRow(p, scanner.Detection{Installed: true, Version: "1.89.0", Via: "path", OnPath: true, BinaryOnPath: true, Manager: "winget", Package: "Rustlang.Rustup", ManagerVersion: "1.29.3"}, info, state.Entry{}, false)
	if row.Status != "installed" || row.Version != "1.89.0" || row.Manager != "winget" || row.PackageVersion != "1.29.3" {
		t.Fatalf("working probe row: %+v", row)
	}
	if row.Manager == "path" {
		t.Fatal("manager must never be the literal path")
	}

	// PATH probe works, no manager copy: manager must be blank, never "path".
	row = buildStatusRow(p, scanner.Detection{Installed: true, Version: "1.89.0", Via: "path", OnPath: true}, scanner.Info{}, state.Entry{}, false)
	if row.Manager != "-" || row.Manager == "path" {
		t.Fatalf("PATH-only row manager: %+v", row)
	}

	// Broken Rust on this machine: ls binary exists, rustc --version fails,
	// winget reports Rustup 1.29.3. No fake tool version may be printed.
	row = buildStatusRow(p, scanner.Detection{Installed: true, Via: "winget", BinaryOnPath: true, ProbeFailed: true, Manager: "winget", Package: "Rustlang.Rustup", ManagerVersion: "1.29.3"}, info, state.Entry{}, false)
	if row.Status != "broken probe" || row.Version != "" || row.Manager != "winget" || row.PackageVersion != "1.29.3" {
		t.Fatalf("broken probe row: %+v", row)
	}

	// Manager-only install: probe never ran, status names PATH clearly.
	row = buildStatusRow(p, scanner.Detection{Installed: true, Via: "winget", Manager: "winget", Package: "Rustlang.Rustup", ManagerVersion: "1.29.3"}, info, state.Entry{}, false)
	if row.Status != "installed but not on PATH yet" {
		t.Fatalf("manager-only row: %+v", row)
	}

	// Tracked entry: its recorded version is the fallback only.
	row = buildStatusRow(p, scanner.Detection{Installed: true, Via: "winget", Manager: "winget"}, info, state.Entry{Name: "rust", Version: "1.85.0", Manager: "winget"}, true)
	if row.Version != "1.85.0" || row.Manager != "winget" {
		t.Fatalf("tracked fallback row: %+v", row)
	}

	// Not installed: everything blank.
	row = buildStatusRow(p, scanner.Detection{}, info, state.Entry{}, false)
	if row.Status != "not installed" || row.Version != "" || row.Manager != "" {
		t.Fatalf("not installed row: %+v", row)
	}
}

func TestStatusCommandDoesNotWriteStateWithoutAdopt(t *testing.T) {
	a, h, out, _ := newHostApp(t, "")
	h.bins["git"] = "git version 2.43.0"

	out.Reset()
	if code := run(a, "status"); code != 0 {
		t.Fatalf("status exit %d\n%s", code, out)
	}
	if !strings.Contains(out.String(), "git") || strings.Contains(out.String(), "path") && strings.Contains(out.String(), "MANAGER") && strings.Contains(out.String(), "path     no") {
		t.Fatalf("status output must not show manager=path:\n%s", out)
	}
	if entries, _ := a.store().List(); len(entries) != 0 {
		t.Fatalf("status without --adopt wrote state: %+v", entries)
	}

	out.Reset()
	if code := run(a, "status", "--adopt"); code != 0 {
		t.Fatalf("status --adopt exit %d\n%s", code, out)
	}
	entries, _ := a.store().List()
	if len(entries) != 1 || entries[0].Name != "git" {
		t.Fatalf("status --adopt entries: %+v", entries)
	}
}
