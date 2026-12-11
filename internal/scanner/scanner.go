// Package scanner inspects the machine ia is running on: OS, distro, WSL,
// privileges, available package managers, and installed tool versions.
package scanner

import (
	"context"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"strings"
	"time"

	"github.com/Jathin-24/install-anything/internal/pkgmgr"
	"github.com/Jathin-24/install-anything/internal/preset"
)

// Info is a snapshot of the host.
type Info struct {
	OS            string   `json:"os"`
	Arch          string   `json:"arch"`
	Distro        string   `json:"distro,omitempty"`
	DistroVersion string   `json:"distro_version,omitempty"`
	WSL           bool     `json:"wsl"`
	IsRoot        bool     `json:"is_root"`
	HasSudo       bool     `json:"has_sudo"`
	Managers      []string `json:"package_managers"`
}

// Detection is the result of probing for one tool.
type Detection struct {
	Installed bool   `json:"installed"`
	Version   string `json:"version,omitempty"`
}

// Scanner is a host inspector. All system access goes through its function
// fields so tests can fake any machine.
type Scanner struct {
	GOOS     string
	GOARCH   string
	LookPath func(string) (string, error)
	ReadFile func(string) ([]byte, error)
	Getenv   func(string) string
	Getuid   func() int
	// Run executes argv and returns its combined output.
	Run func(ctx context.Context, argv []string) (string, error)
}

// New returns a Scanner for the real machine.
func New() *Scanner {
	return &Scanner{
		GOOS:     runtime.GOOS,
		GOARCH:   runtime.GOARCH,
		LookPath: exec.LookPath,
		ReadFile: os.ReadFile,
		Getenv:   os.Getenv,
		Getuid:   os.Getuid,
		Run: func(ctx context.Context, argv []string) (string, error) {
			ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
			defer cancel()
			out, err := exec.CommandContext(ctx, argv[0], argv[1:]...).CombinedOutput()
			return string(out), err
		},
	}
}

// Scan inspects the host.
func (s *Scanner) Scan(_ context.Context) Info {
	info := Info{OS: s.GOOS, Arch: s.GOARCH, Managers: []string{}}
	if s.GOOS == "linux" {
		if data, err := s.ReadFile("/etc/os-release"); err == nil {
			info.Distro, info.DistroVersion = ParseOSRelease(string(data))
		}
		info.WSL = s.detectWSL()
	}
	info.IsRoot = s.GOOS != "windows" && s.Getuid() == 0
	if s.GOOS != "windows" {
		_, err := s.LookPath("sudo")
		info.HasSudo = err == nil
	}
	for _, m := range pkgmgr.All() {
		if !contains(m.OS, s.GOOS) {
			continue
		}
		if _, err := s.LookPath(m.Binary); err == nil {
			info.Managers = append(info.Managers, m.Name)
		}
	}
	return info
}

func (s *Scanner) detectWSL() bool {
	if s.Getenv("WSL_DISTRO_NAME") != "" || s.Getenv("WSL_INTEROP") != "" {
		return true
	}
	if data, err := s.ReadFile("/proc/version"); err == nil {
		return strings.Contains(strings.ToLower(string(data)), "microsoft")
	}
	return false
}

// ParseOSRelease extracts ID and VERSION_ID from /etc/os-release content.
func ParseOSRelease(data string) (id, versionID string) {
	for _, line := range strings.Split(data, "\n") {
		k, v, ok := strings.Cut(strings.TrimSpace(line), "=")
		if !ok {
			continue
		}
		v = strings.Trim(v, `"'`)
		switch k {
		case "ID":
			id = v
		case "VERSION_ID":
			versionID = v
		}
	}
	return id, versionID
}

var defaultVersionRe = regexp.MustCompile(`\d+(?:\.\d+)+`)

// Detect runs each probe in order and returns the first that finds the tool.
func (s *Scanner) Detect(ctx context.Context, probes []preset.Probe) Detection {
	for _, p := range probes {
		if len(p.Command) == 0 {
			continue
		}
		if _, err := s.LookPath(p.Command[0]); err != nil {
			continue
		}
		out, err := s.Run(ctx, p.Command)
		version := ExtractVersion(out, p.VersionRegex)
		if err != nil && version == "" {
			continue // e.g. a Windows Store python stub that just errors
		}
		return Detection{Installed: true, Version: version}
	}
	return Detection{}
}

// ExtractVersion pulls a version out of command output. With a regex it uses
// the first capture group; without one it uses the first dotted number.
func ExtractVersion(output, pattern string) string {
	if pattern != "" {
		re, err := regexp.Compile(pattern)
		if err != nil {
			return ""
		}
		if m := re.FindStringSubmatch(output); len(m) > 1 {
			return m[1]
		}
		return ""
	}
	return defaultVersionRe.FindString(output)
}

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}
