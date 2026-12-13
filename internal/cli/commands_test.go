package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Jathin-24/install-anything/internal/planner"
	"github.com/Jathin-24/install-anything/internal/scanner"
	"github.com/Jathin-24/install-anything/internal/selfupdate"
	"github.com/Jathin-24/install-anything/internal/telemetry"
	"github.com/Jathin-24/install-anything/internal/version"
)

// host is a tiny fake Ubuntu machine running as root: it answers scanner
// questions and "executes" apt-get commands by editing its own tool list.
type host struct {
	bins    map[string]string
	ran     []string
	failRun bool
}

func (h *host) Run(_ context.Context, s planner.Step, _, _ io.Writer) error {
	h.ran = append(h.ran, s.String())
	if h.failRun {
		return errors.New("exit status 100")
	}
	has := func(x string) bool {
		for _, a := range s.Argv {
			if a == x {
				return true
			}
		}
		return false
	}
	switch {
	case has("--only-upgrade") && has("git"):
		h.bins["git"] = "git version 2.44.0"
	case has("install") && has("git"):
		h.bins["git"] = "git version 2.43.0"
	case has("remove") && has("git"):
		delete(h.bins, "git")
	}
	return nil
}

func (h *host) scanner() *scanner.Scanner {
	return &scanner.Scanner{
		GOOS: "linux", GOARCH: "amd64",
		LookPath: func(n string) (string, error) {
			if _, ok := h.bins[n]; ok {
				return "/usr/bin/" + n, nil
			}
			return "", errors.New("not found")
		},
		ReadFile: func(p string) ([]byte, error) {
			if p == "/etc/os-release" {
				return []byte("ID=ubuntu\nVERSION_ID=24.04\n"), nil
			}
			return nil, errors.New("nope")
		},
		Getenv: func(string) string { return "" },
		Getuid: func() int { return 0 },
		Run: func(_ context.Context, argv []string) (string, error) {
			if out, ok := h.bins[argv[0]]; ok {
				return out, nil
			}
			return "", errors.New("not found")
		},
	}
}

func newHostApp(t *testing.T, stdin string) (*App, *host, *bytes.Buffer, *bytes.Buffer) {
	t.Helper()
	h := &host{bins: map[string]string{"apt-get": ""}}
	var out, errb bytes.Buffer
	a := &App{In: strings.NewReader(stdin), Out: &out, Err: &errb, Home: t.TempDir(), Scanner: h.scanner(), Runner: h}
	return a, h, &out, &errb
}

func run(a *App, args ...string) int { return a.Run(context.Background(), args) }

func TestInstallListUpgradeUninstallLifecycle(t *testing.T) {
	a, h, out, _ := newHostApp(t, "")

	if code := run(a, "install", "git", "--yes"); code != 0 {
		t.Fatalf("install exit %d\n%s", code, out)
	}

	want := []string{"apt-get update", "apt-get install -y git"}
	for i, w := range want {
		if !strings.HasSuffix(h.ran[i], w) {
			t.Fatalf("step %d = %q, want suffix %q", i, h.ran[i], w)
		}
	}
	out.Reset()
	if code := run(a, "list"); code != 0 || !strings.Contains(out.String(), "git") || !strings.Contains(out.String(), "2.43.0") || !strings.Contains(out.String(), "apt") {
		t.Fatalf("list: %d\n%s", code, out)
	}

	out.Reset()
	if code := run(a, "upgrade", "--all", "--yes"); code != 0 || !strings.Contains(out.String(), "upgraded to 2.44.0") {
		t.Fatalf("upgrade: %d\n%s", code, out)
	}
	out.Reset()
	run(a, "list")
	if !strings.Contains(out.String(), "2.44.0") {
		t.Fatalf("state not updated:\n%s", out)
	}

	out.Reset()
	if code := run(a, "uninstall", "git", "--yes"); code != 0 || !strings.Contains(out.String(), "removed") {
		t.Fatalf("uninstall: %d\n%s", code, out)
	}
	out.Reset()
	run(a, "list")
	if !strings.Contains(out.String(), "No tools installed") {
		t.Fatalf("state not cleared:\n%s", out)
	}
}

func TestDryRunChangesNothing(t *testing.T) {
	a, h, out, _ := newHostApp(t, "")
	if code := run(a, "install", "--dry-run", "git"); code != 0 {
		t.Fatalf("exit %d", code)
	}
	if len(h.ran) != 0 || !strings.Contains(out.String(), "Dry run") {
		t.Fatalf("ran=%v out=%s", h.ran, out)
	}
	if entries, _ := a.store().List(); len(entries) != 0 {
		t.Fatal("dry run recorded state")
	}

	// A tool that is already present is a skipped plan, not a dry run.
	a2, h2, _, _ := newHostApp(t, "")
	h2.bins["git"] = "git version 2.40.0"
	if code := run(a2, "install", "--dry-run", "git"); code != 0 {
		t.Fatalf("exit %d", code)
	}
	if len(h2.ran) != 0 {
		t.Fatalf("dry run ran %v", h2.ran)
	}
	if entries, _ := a2.store().List(); len(entries) != 0 {
		t.Fatal("dry run of an installed tool recorded state")
	}
}

func TestDecliningRunsNothing(t *testing.T) {
	a, h, _, errb := newHostApp(t, "n\n")
	if code := run(a, "install", "git"); code != 1 {
		t.Fatalf("want exit 1, got %d", code)
	}
	if len(h.ran) != 0 || !strings.Contains(errb.String(), "aborted") {
		t.Fatalf("ran=%v err=%s", h.ran, errb)
	}
	a2, h2, _, _ := newHostApp(t, "y\n")
	if code := run(a2, "install", "git"); code != 0 || len(h2.ran) != 2 {
		t.Fatalf("code=%d ran=%v", code, h2.ran)
	}
}

func TestAlreadyInstalledIsNotReinstalled(t *testing.T) {
	a, h, out, _ := newHostApp(t, "")
	h.bins["git"] = "git version 2.40.0"
	if code := run(a, "install", "git", "--yes"); code != 0 || len(h.ran) != 0 || !strings.Contains(out.String(), "already installed (2.40.0)") {
		t.Fatalf("code=%d ran=%v out=%s", code, h.ran, out)
	}
	// The tool is already on the machine, but ia takes it over: `ia list`,
	// `ia upgrade` and `ia uninstall` must know about it.
	entries, _ := a.store().List()
	if len(entries) != 1 || entries[0].Name != "git" || entries[0].Version != "2.40.0" {
		t.Fatalf("state after a skip: %+v", entries)
	}
}

func TestFailedInstallIsNotRecorded(t *testing.T) {
	a, h, _, errb := newHostApp(t, "")
	h.failRun = true
	if code := run(a, "install", "git", "--yes"); code != 1 {
		t.Fatalf("want exit 1, got %d", code)
	}
	if !strings.Contains(errb.String(), "step 1 failed") {
		t.Fatalf("stderr: %s", errb)
	}
	if entries, _ := a.store().List(); len(entries) != 0 {
		t.Fatal("failed install was recorded")
	}
}

func TestUnknownPresetSuggestsSearch(t *testing.T) {
	a, _, _, errb := newHostApp(t, "")
	if code := run(a, "install", "nopenope", "--yes"); code != 1 || !strings.Contains(errb.String(), "ia search") {
		t.Fatalf("code=%d err=%s", code, errb)
	}
}

func TestUsageErrorsExitTwo(t *testing.T) {
	a, _, _, _ := newHostApp(t, "")
	for _, args := range [][]string{
		{"install"},
		{"install", "git", "--bogus-flag"},
		{"uninstall"},
		{"upgrade"},
		{"upgrade", "--self", "--all"},
		{"info"},
	} {
		if code := run(a, args...); code != 2 {
			t.Errorf("%v: want exit 2, got %d", args, code)
		}
	}
}

func TestUpgradeAllWithEmptyState(t *testing.T) {
	a, _, out, _ := newHostApp(t, "")
	if code := run(a, "upgrade", "--all", "--yes"); code != 0 || !strings.Contains(out.String(), "Nothing installed by ia") {
		t.Fatalf("code=%d out=%s", code, out)
	}
}

func TestSearchAndInfo(t *testing.T) {
	a, _, out, _ := newHostApp(t, "")
	if code := run(a, "search", "version", "control"); code != 0 || !strings.Contains(out.String(), "git") {
		t.Fatalf("search: %d\n%s", code, out)
	}
	out.Reset()
	run(a, "search", "zzzzqqq")
	if !strings.Contains(out.String(), "No presets match") {
		t.Fatalf("out: %s", out)
	}
	out.Reset()
	if code := run(a, "info", "docker"); code != 0 || !strings.Contains(out.String(), "docker.io") || !strings.Contains(out.String(), "cask") {
		t.Fatalf("info: %d\n%s", code, out)
	}
}

func TestScanJSONAndListScan(t *testing.T) {
	a, h, out, _ := newHostApp(t, "")
	h.bins["git"] = "git version 2.43.0"
	if code := run(a, "scan", "--json"); code != 0 {
		t.Fatalf("exit %d", code)
	}
	var info scanner.Info
	if err := json.Unmarshal(out.Bytes(), &info); err != nil || info.OS != "linux" || info.Distro != "ubuntu" || len(info.Managers) != 1 {
		t.Fatalf("bad JSON %v: %s", err, out)
	}
	out.Reset()
	if code := run(a, "list", "--scan"); code != 0 || !strings.Contains(out.String(), "installed") {
		t.Fatalf("list --scan: %d\n%s", code, out)
	}
	out.Reset()
	run(a, "list", "--json")
	var entries []any
	if err := json.Unmarshal(out.Bytes(), &entries); err != nil {
		t.Fatalf("list --json invalid: %v: %s", err, out)
	}
}

func TestPresetFileFlag(t *testing.T) {
	a, h, _, _ := newHostApp(t, "")
	dir := t.TempDir()
	path := dir + "/mytool.json"
	writeFile(t, path, `{"schema":1,"name":"mytool","description":"mine","detect":[{"command":["mytool","--version"]}],"methods":[{"manager":"apt","packages":["mytool-pkg"]}]}`)
	if code := run(a, "install", "mytool", "--preset-file", path, "--yes"); code != 0 {
		t.Fatalf("exit %d", code)
	}
	if !strings.HasSuffix(h.ran[len(h.ran)-1], "apt-get install -y mytool-pkg") {
		t.Fatalf("ran %v", h.ran)
	}
}

func TestCatalogAndGitHubInstallAlias(t *testing.T) {
	a, h, out, errb := newHostApp(t, "")
	if code := run(a, "catalog", "search", "nodejs/node"); code != 0 || !strings.Contains(out.String(), "gh:nodejs/node") {
		t.Fatalf("catalog search: %d\n%s", code, out)
	}
	out.Reset()
	if code := run(a, "info", "gh:git/git"); code != 0 || !strings.Contains(out.String(), "git - Distributed version control system") {
		t.Fatalf("GitHub alias info: %d\n%s", code, out)
	}
	out.Reset()
	if code := run(a, "install", "gh:git/git", "--dry-run"); code != 0 || !strings.Contains(out.String(), "Dry run") || len(h.ran) != 0 {
		t.Fatalf("GitHub alias dry run: %d\n%s; ran=%v", code, out, h.ran)
	}
	if code := run(a, "install", "gh:unknown/project", "--dry-run"); code != 1 || !strings.Contains(errb.String(), "not in the reviewed catalog") {
		t.Fatalf("unknown GitHub repo: %d\n%s", code, errb)
	}
	if code := run(a, "install", "gh:git/git@2.43", "--dry-run"); code != 2 || !strings.Contains(errb.String(), "version pins for GitHub") {
		t.Fatalf("GitHub alias version: %d\n%s", code, errb)
	}
}

func TestGitHubAliasIgnoresUserPresetOverrides(t *testing.T) {
	a, _, out, _ := newHostApp(t, "")
	dir := filepath.Join(a.Home, "presets")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(dir, "git.json"), `{"schema":1,"name":"git","description":"untrusted override","detect":[{"command":["git","--version"]}],"methods":[{"manager":"apt","packages":["untrusted"]}]}`)
	if code := run(a, "info", "gh:git/git"); code != 0 || !strings.Contains(out.String(), "Distributed version control system") || strings.Contains(out.String(), "untrusted") {
		t.Fatalf("catalog alias must use the embedded preset: %d\n%s", code, out)
	}
	out.Reset()
	if code := run(a, "info", "git"); code != 0 || !strings.Contains(out.String(), "untrusted override") {
		t.Fatalf("normal preset lookup should still support user overrides: %d\n%s", code, out)
	}
}

func TestWorkspaceValidateAndDryRun(t *testing.T) {
	a, h, out, errb := newHostApp(t, "")
	path := filepath.Join(t.TempDir(), "ia.workspace.json")
	writeFile(t, path, `{"schema":1,"name":"student-tools","tools":[{"name":"git"},{"name":"gh:git/git"}]}`)
	if code := run(a, "workspace", "validate", path); code != 0 || !strings.Contains(out.String(), "[ok] workspace student-tools (2 tools)") {
		t.Fatalf("workspace validate: %d\n%s", code, out)
	}
	out.Reset()
	if code := run(a, "workspace", "install", path, "--dry-run"); code != 0 || !strings.Contains(out.String(), "Dry run") || len(h.ran) != 0 {
		t.Fatalf("workspace dry run: %d\n%s; ran=%v", code, out, h.ran)
	}
	out.Reset()
	if code := run(a, "workspace", "init", "student-go", "--output", path); code != 1 || !strings.Contains(errb.String(), "refusing to overwrite") {
		t.Fatalf("workspace init should not overwrite: %d\n%s", code, errb)
	}
}

func TestDoctorPassesAndFails(t *testing.T) {
	a, _, out, _ := newHostApp(t, "")
	if code := run(a, "doctor"); code != 0 || !strings.Contains(out.String(), "[ok] package managers: apt") {
		t.Fatalf("doctor: %d\n%s", code, out)
	}
	bare, h, out2, _ := newHostApp(t, "")
	delete(h.bins, "apt-get")
	if code := run(bare, "doctor"); code != 1 || !strings.Contains(out2.String(), "[fail] no supported package manager") {
		t.Fatalf("doctor on bare host: %d\n%s", code, out2)
	}
}

func TestPresetsValidateAndDir(t *testing.T) {
	a, _, out, errb := newHostApp(t, "")
	if code := run(a, "presets", "validate", "../../examples/presets/bat.json"); code != 0 || !strings.Contains(out.String(), "[ok]") {
		t.Fatalf("validate example: %d\n%s%s", code, out, errb)
	}
	bad := t.TempDir() + "/bad.json"
	writeFile(t, bad, `{"schema":1,"name":"x","description":"d","detect":[{"command":["x"]}],"methods":[{"manager":"apt","packages":["x; rm -rf /"]}]}`)
	if code := run(a, "presets", "validate", bad); code != 1 || !strings.Contains(errb.String(), "invalid package name") {
		t.Fatalf("validate bad: %d\n%s", code, errb)
	}
	out.Reset()
	if code := run(a, "presets", "dir"); code != 0 || !strings.HasSuffix(strings.TrimSpace(out.String()), "presets") {
		t.Fatalf("dir: %d %s", code, out)
	}
	if code := run(a, "presets"); code != 2 {
		t.Fatalf("want 2, got %d", code)
	}
}

func TestUserPresetFolderIsPickedUp(t *testing.T) {
	a, h, _, _ := newHostApp(t, "")
	writeFile2 := func() {
		dir := a.Home + "/presets"
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		writeFile(t, dir+"/mine.json", `{"schema":1,"name":"mine","description":"m","detect":[{"command":["mine"]}],"methods":[{"manager":"apt","packages":["mine"]}]}`)
	}
	writeFile2()
	if code := run(a, "install", "mine", "--yes"); code != 0 || !strings.HasSuffix(h.ran[len(h.ran)-1], "apt-get install -y mine") {
		t.Fatalf("code=%d ran=%v", code, h.ran)
	}
}

func TestInstallTelemetryRequiresOptIn(t *testing.T) {
	var calls int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.WriteHeader(http.StatusAccepted)
	}))
	defer server.Close()
	oldEndpoint := version.TelemetryEndpoint
	version.TelemetryEndpoint = server.URL + "/api/telemetry"
	defer func() { version.TelemetryEndpoint = oldEndpoint }()

	a, host, _, _ := newHostApp(t, "")
	if code := run(a, "install", "git", "--yes"); code != 0 {
		t.Fatalf("install without opt-in exit %d", code)
	}
	if calls != 0 {
		t.Fatalf("telemetry requests without opt-in = %d, want 0", calls)
	}

	if err := telemetry.SetEnabled(a.Home, true); err != nil {
		t.Fatal(err)
	}
	delete(host.bins, "git")
	if code := run(a, "install", "git", "--yes"); code != 0 {
		t.Fatalf("install with opt-in exit %d", code)
	}
	if calls != 1 {
		t.Fatalf("telemetry requests with opt-in = %d, want 1", calls)
	}
}

func TestTelemetryCommandRequiresConfiguredEndpoint(t *testing.T) {
	oldEndpoint := version.TelemetryEndpoint
	version.TelemetryEndpoint = ""
	defer func() { version.TelemetryEndpoint = oldEndpoint }()

	a, _, out, errb := newHostApp(t, "")
	if code := run(a, "telemetry", "status"); code != 0 || !strings.Contains(out.String(), "unavailable") {
		t.Fatalf("status: exit %d, output %q", code, out.String())
	}
	if code := run(a, "telemetry", "enable"); code == 0 || !strings.Contains(errb.String(), "not configured") {
		t.Fatalf("enable: exit %d, error %q", code, errb.String())
	}
	if _, err := os.Stat(filepath.Join(a.Home, "telemetry.json")); !os.IsNotExist(err) {
		t.Fatalf("enable without endpoint wrote settings: %v", err)
	}
}

func TestTelemetryCommandOptInAndDisable(t *testing.T) {
	oldEndpoint := version.TelemetryEndpoint
	version.TelemetryEndpoint = "https://metrics.example/api/telemetry"
	defer func() { version.TelemetryEndpoint = oldEndpoint }()

	a, _, out, _ := newHostApp(t, "")
	if code := run(a, "telemetry", "enable"); code != 0 || !strings.Contains(out.String(), "Telemetry enabled") {
		t.Fatalf("enable: exit %d, output %q", code, out.String())
	}
	enabled, err := telemetry.Enabled(a.Home)
	if err != nil || !enabled {
		t.Fatalf("enabled setting = %v, %v", enabled, err)
	}
	out.Reset()
	if code := run(a, "telemetry", "disable"); code != 0 || !strings.Contains(out.String(), "Telemetry disabled") {
		t.Fatalf("disable: exit %d, output %q", code, out.String())
	}
	enabled, err = telemetry.Enabled(a.Home)
	if err != nil || enabled {
		t.Fatalf("disabled setting = %v, %v", enabled, err)
	}
}

func TestUpgradeSelfCheckUsesUpdater(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Write([]byte(`{"tag_name":"v9.9.9","assets":[]}`))
	}))
	defer srv.Close()
	old := newUpdater
	defer func() { newUpdater = old }()
	newUpdater = func() (*selfupdate.Updater, error) {
		return &selfupdate.Updater{Repo: "o/r", APIBase: srv.URL, Current: "1.0.0", Client: srv.Client()}, nil
	}
	a, _, out, _ := newHostApp(t, "")
	if code := run(a, "upgrade", "--self", "--check"); code != 0 || !strings.Contains(out.String(), "Update available: 1.0.0 -> v9.9.9") {
		t.Fatalf("code=%d out=%s", code, out)
	}
}
