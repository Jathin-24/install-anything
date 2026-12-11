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
	want := Info{OS: "linux", Arch: "amd64", Distro: "ubuntu", DistroVersion: "24.04", WSL: true, HasSudo: true, Managers: []string{"apt"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v\nwant %+v", got, want)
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
	if d := s.Detect(context.Background(), []preset.Probe{{Command: []string{"python", "--version"}}}); d.Installed {
		t.Fatal("a probe that fails with no version must not count as installed")
	}
}

func TestRealScannerRuns(t *testing.T) {
	info := New().Scan(context.Background())
	if info.OS == "" || info.Arch == "" {
		t.Fatalf("empty scan: %+v", info)
	}
}
