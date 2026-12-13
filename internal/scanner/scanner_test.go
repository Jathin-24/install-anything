package scanner

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/Jathin-24/install-anything/internal/preset"
)

// fake builds a Scanner for an imaginary machine.
func fake(goos string, uid int, bins map[string]string, files map[string]string, env map[string]string) *Scanner {
	return &Scanner{
		GOOS: goos, GOARCH: "amd64",
		LookPath: func(n string) (string, error) {
			if _, ok := bins[n]; ok {
				return "/usr/bin/" + n, nil
			}
			return "", errors.New("not found")
		},
		ReadFile: func(p string) ([]byte, error) {
			if v, ok := files[p]; ok {
				return []byte(v), nil
			}
			return nil, errors.New("no such file")
		},
		Getenv: func(k string) string { return env[k] },
		Getuid: func() int { return uid },
		Run: func(_ context.Context, argv []string) (string, error) {
			if out, ok := bins[argv[0]]; ok {
				return out, nil
			}
			return "", errors.New("not found")
		},
	}
}

func TestScanUbuntuWSL(t *testing.T) {
	s := fake("linux", 1000,
		map[string]string{"apt-get": "", "sudo": ""},
		map[string]string{
			"/etc/os-release": "NAME=\"Ubuntu\"\nID=ubuntu\nVERSION_ID=\"24.04\"\n",
			"/proc/version":   "Linux version 5.15.0-microsoft-standard-WSL2",
		}, nil)
	got := s.Scan(context.Background())
	want := Info{OS: "linux", Arch: "amd64", Distro: "ubuntu", DistroVersion: "24.04", WSL: true, HasSudo: true, Managers: []string{"apt"}, ManagerInstalled: map[string]string{}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v\nwant %+v", got, want)
	}
}

func TestParseManagerListAndDetection(t *testing.T) {
	if got := parseManagerList("choco", "python|3.14.5\nmake|4.4.1\n"); got["choco:python"] != "3.14.5" || got["choco:make"] != "4.4.1" {
		t.Fatalf("choco parse: %v", got)
	}
	if got := parseManagerList("scoop", "Installed apps matching 'git':\n\nName    Version Source Updated\n----    ------- ------ -------\nlazygit 0.65.0  extras 2026-09-09\ngit     2.47.0  main   2026-09-09\n"); got["scoop:git"] != "2.47.0" || got["scoop:lazygit"] != "0.65.0" {
		t.Fatalf("scoop parse: %v", got)
	}
	wingetOut := "Name Id Version Available Source\nGit Git.Git 2.47.0 2.56.1.2 winget\nVisual Studio Code Microsoft.VisualStudioCode 1.150.0 winget\n"
	if got := parseManagerList("winget", wingetOut); got["winget:git.git"] != "2.47.0" || got["winget:microsoft.visualstudiocode"] != "1.150.0" {
		t.Fatalf("winget parse: %v", got)
	}
	if got := parseManagerList("brew", "git 2.43.0\nnode 20.11.1\n"); got["brew:git"] != "2.43.0" {
		t.Fatalf("brew parse: %v", got)
	}
	if got := parseManagerList("apt", "Desired=Unknown\nii  git  2.43.0  amd64\nrc  old  1.0  amd64\n"); got["apt:git"] != "2.43.0" {
		t.Fatalf("apt parse: %v", got)
	}
	if _, ok := parseManagerList("apt", "rc  old  1.0  amd64\n")["apt:old"]; ok {
		t.Fatal("apt must only count ii rows")
	}

	s := &Scanner{GOOS: "windows"}
	info := Info{OS: "windows", Managers: []string{"winget"}, ManagerInstalled: map[string]string{"winget:git.git": "2.47.0", "winget:ezwinports.make": "4.4.1"}}
	methods := []preset.Method{{Manager: "winget", Packages: []string{"Git.Git"}}, {Manager: "winget", Packages: []string{"ezwinports.make"}}}
	d := s.ManagerDetection(context.Background(), info, methods[:1])
	if !d.Installed || d.OnPath || d.Via != "winget" || d.Version != "" || d.ManagerVersion != "2.47.0" || d.Package != "Git.Git" {
		t.Fatalf("manager detection: %+v", d)
	}
	d = s.ManagerDetection(context.Background(), info, nil)
	if d.Installed {
		t.Fatalf("no methods must not report installed: %+v", d)
	}
}

func TestScanRootAlpineNoSudo(t *testing.T) {
	s := fake("linux", 0, map[string]string{"apk": ""}, map[string]string{"/etc/os-release": "ID=alpine\nVERSION_ID=3.20.1\n"}, nil)
	got := s.Scan(context.Background())
	if !got.IsRoot || got.HasSudo || got.WSL || got.Distro != "alpine" || !reflect.DeepEqual(got.Managers, []string{"apk"}) {
		t.Fatalf("unexpected: %+v", got)
	}
}

func TestScanMacHasBrewOnly(t *testing.T) {
	s := fake("darwin", 501, map[string]string{"brew": "", "apt-get": "", "sudo": ""}, nil, nil)
	got := s.Scan(context.Background())
	if !reflect.DeepEqual(got.Managers, []string{"brew"}) {
		t.Fatalf("apt must be ignored on darwin, got %v", got.Managers)
	}
	if got.WSL || got.Distro != "" {
		t.Fatalf("unexpected: %+v", got)
	}
}

func TestScanWindows(t *testing.T) {
	s := fake("windows", -1, map[string]string{"winget": "", "scoop": "", "sudo": ""}, nil, nil)
	got := s.Scan(context.Background())
	if got.IsRoot || got.HasSudo || !reflect.DeepEqual(got.Managers, []string{"winget", "scoop"}) {
		t.Fatalf("unexpected: %+v", got)
	}
}

func TestWSLDetectedFromEnv(t *testing.T) {
	s := fake("linux", 1000, nil, nil, map[string]string{"WSL_DISTRO_NAME": "Ubuntu"})
	if !s.Scan(context.Background()).WSL {
		t.Fatal("WSL_DISTRO_NAME should mark WSL")
	}
}

func TestParseOSRelease(t *testing.T) {
	id, v := ParseOSRelease("# comment\nID='fedora'\nVERSION_ID=40\nPRETTY_NAME=\"Fedora Linux 40\"\n")
	if id != "fedora" || v != "40" {
		t.Fatalf("got %q %q", id, v)
	}
}

func TestExtractVersion(t *testing.T) {
	tests := []struct{ out, re, want string }{
		{"git version 2.43.0\n", `git version (\d+(?:\.\d+)+)`, "2.43.0"},
		{"v20.11.1\n", `v(\d+(?:\.\d+)+)`, "20.11.1"},
		{"jq-1.7.1", "", "1.7.1"},
		{"Python 3.12.3", `Python (\d+(?:\.\d+)+)`, "3.12.3"},
		{"no version here", "", ""},
		{"x", `(`, ""}, // invalid regex must not panic
	}
	for _, tt := range tests {
		if got := ExtractVersion(tt.out, tt.re); got != tt.want {
			t.Errorf("ExtractVersion(%q,%q)=%q want %q", tt.out, tt.re, got, tt.want)
		}
	}
}

func TestDetect(t *testing.T) {
	s := fake("linux", 1000, map[string]string{"git": "git version 2.43.0\n"}, nil, nil)
	probes := []preset.Probe{
		{Command: []string{"missing", "--version"}},
		{Command: []string{"git", "--version"}, VersionRegex: `git version (\d+(?:\.\d+)+)`},
	}
	d := s.Detect(context.Background(), probes)
	if !d.Installed || d.Version != "2.43.0" {
		t.Fatalf("got %+v", d)
	}
	if d := s.Detect(context.Background(), probes[:1]); d.Installed {
		t.Fatalf("missing tool reported installed: %+v", d)
	}
}

func TestDetectSkipsBrokenStub(t *testing.T) {
	s := fake("windows", -1, map[string]string{"python": ""}, nil, nil)
	s.Run = func(context.Context, []string) (string, error) { return "", errors.New("exit 9009") }
	d := s.Detect(context.Background(), []preset.Probe{{Command: []string{"python", "--version"}}})
	if d.Installed {
		t.Fatal("a probe that fails with no version must not count as installed")
	}
	if !d.BinaryOnPath || !d.ProbeFailed || d.OnPath {
		t.Fatalf("broken probe must be remembered without OnPath: %+v", d)
	}
}

func TestDetectBrokenFirstProbeFallsThrough(t *testing.T) {
	s := fake("windows", -1, map[string]string{"gmake": "", "make": "GNU Make 4.4.1\n"}, nil, nil)
	s.Run = func(_ context.Context, argv []string) (string, error) {
		if argv[0] == "gmake" {
			return "", errors.New("exit 1")
		}
		return "GNU Make 4.4.1\n", nil
	}
	probes := []preset.Probe{
		{Command: []string{"gmake", "--version"}, VersionRegex: `GNU Make (\d+(?:\.\d+)+)`},
		{Command: []string{"make", "--version"}, VersionRegex: `GNU Make (\d+(?:\.\d+)+)`},
	}
	d := s.Detect(context.Background(), probes)
	if !d.Installed || !d.OnPath || d.Version != "4.4.1" || d.ProbeFailed {
		t.Fatalf("a later working probe must win:\n%+v", d)
	}
}

func TestRealScannerRuns(t *testing.T) {
	info := New().Scan(context.Background())
	if info.OS == "" || info.Arch == "" {
		t.Fatalf("empty scan: %+v", info)
	}
}

func TestPickWSLDistroSkipsDockerDesktopInternal(t *testing.T) {
	if got := pickWSLDistro([]string{"docker-desktop", "Ubuntu"}, ""); got != "Ubuntu" {
		t.Fatalf("docker-desktop default must be skipped, got %q", got)
	}
	if got := pickWSLDistro([]string{"Ubuntu", "docker-desktop"}, ""); got != "Ubuntu" {
		t.Fatalf("first real distro must win, got %q", got)
	}
	if got := pickWSLDistro([]string{"docker-desktop"}, ""); got != "" {
		t.Fatalf("internal-only must report no usable distro, got %q", got)
	}
	if got := pickWSLDistro(nil, ""); got != "" {
		t.Fatalf("no distros must stay empty, got %q", got)
	}
}

func TestParseWSLListV(t *testing.T) {
	raw := "  NAME              STATE           VERSION\r\n* docker-desktop    Running         2\r\n  Ubuntu            Stopped         2\r\n"
	names, defs := ParseWSLListV(raw)
	if len(names) != 2 || names[0] != "docker-desktop" || names[1] != "Ubuntu" || !defs[0] || defs[1] {
		t.Fatalf("names=%v defs=%v", names, defs)
	}
	// UTF-16LE input (real wsl.exe output) must decode the same way.
	var b []byte
	for _, r := range raw {
		b = append(b, byte(r), 0)
	}
	names, defs = ParseWSLListV(string(b))
	if len(names) != 2 || names[1] != "Ubuntu" || !defs[0] {
		t.Fatalf("utf16 names=%v defs=%v", names, defs)
	}
	if names := ParseWSLList("Windows Subsystem for Linux has no installed distributions.\r\nUse 'wsl.exe --list --online' to list.\r\n"); len(names) != 0 {
		t.Fatalf("no-distro text must give no names, got %v", names)
	}
}
