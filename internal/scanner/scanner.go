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
	// ManagerInstalled maps "manager:package" (lowercase) to the version the
	// manager itself reports, for example "winget:git.git" -> "2.47.0". It
	// covers tools installed by a manager whose folder is not on this
	// terminal's PATH yet, which happens right after an install.
	ManagerInstalled map[string]string `json:"manager_installed,omitempty"`
	// WSLDistros names the Linux systems installed for Windows Subsystem for
	// Linux (WSL is a way to run Linux inside Windows). Empty when WSL has
	// no distro yet.
	WSLDistros []string `json:"wsl_distros,omitempty"`
	// WSLDistro is the one distro ia uses for --in wsl work: the default
	// distro, unless that is Docker Desktop's own hidden Linux. In that
	// case it is the first real distro (for example Ubuntu). It is set
	// only when a usable distro exists.
	WSLDistro string `json:"wsl_distro,omitempty"`
	// WSLManagers lists the package managers found inside the default WSL distro.
	WSLManagers []string `json:"wsl_managers,omitempty"`
	// DockerAvailable is true when the docker program is on PATH.
	// DockerRunning is true when the Docker engine answers. DockerVersion is
	// the engine version when it answered.
	DockerAvailable bool   `json:"docker_available,omitempty"`
	DockerRunning   bool   `json:"docker_running,omitempty"`
	DockerVersion   string `json:"docker_version,omitempty"`
}

// Detection is the result of probing for one tool.
//
// Version is the tool's own version, from a working probe command on PATH.
// It is empty when the probe did not run or failed. A package manager's
// version for its package is different (for rust via winget it is the Rustup
// installer version, not the rustc version), so it lives in ManagerVersion
// and must never be shown as the tool version.
type Detection struct {
	Installed bool   `json:"installed"`
	Version   string `json:"version,omitempty"`
	// Via says how the tool was confirmed: "path" for a working probe
	// command, or a package manager name ("winget", "choco", ...) when the
	// manager reports the package but the probe did not succeed.
	Via string `json:"via,omitempty"`
	// OnPath is true only when a probe command ran successfully from PATH.
	OnPath bool `json:"on_path"`
	// BinaryOnPath is true when a probe binary exists on PATH, even if
	// running it fails (for example a rustc whose toolchain is missing,
	// or a Windows Store stub).
	BinaryOnPath bool `json:"binary_on_path,omitempty"`
	// ProbeFailed is true when a binary is on PATH but its version probe
	// failed or printed no version. Such a tool counts as installed only
	// when a package manager also reports its package.
	ProbeFailed bool `json:"probe_failed,omitempty"`
	// Manager, Package and ManagerVersion describe the package a manager
	// reports for this tool, when one does.
	Manager        string `json:"manager,omitempty"`
	Package        string `json:"package,omitempty"`
	ManagerVersion string `json:"manager_version,omitempty"`
	// Env says where the tool was found: "host" (this system, the default),
	// "wsl" (inside the default WSL distro) or "docker" (inside the
	// ia-<tool> Docker container).
	Env string `json:"env,omitempty"`
	// Container is true when a Docker container ia-<tool> exists, even if
	// the tool inside it does not work yet.
	Container bool `json:"container,omitempty"`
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
			ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
			defer cancel()
			out, err := exec.CommandContext(ctx, argv[0], argv[1:]...).CombinedOutput()
			return string(out), err
		},
	}
}

// Scan inspects the host.
func (s *Scanner) Scan(ctx context.Context) Info {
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
	info.ManagerInstalled = s.scanManagerInstalled(ctx, info)
	if s.GOOS == "windows" {
		info.WSLDistros = s.scanWSLDistros(ctx)
		info.WSLDistro = pickWSLDistro(info.WSLDistros, "")
		if info.WSLDistro != "" {
			info.WSLManagers = s.scanWSLManagers(ctx, info.WSLDistro)
		}
	}
	if _, err := s.LookPath("docker"); err == nil {
		info.DockerAvailable = true
		if v := s.dockerServerVersion(ctx); v != "" {
			info.DockerRunning = true
			info.DockerVersion = v
		}
	}
	return info
}

// dockerServerVersion asks the Docker engine for its version.
// Docker Desktop can be slow while it starts, so this check retries once.
// A failure means not running, never an error for the caller.
func (s *Scanner) dockerServerVersion(ctx context.Context) string {
	for attempt := 0; attempt < 2; attempt++ {
		out, err := s.Run(ctx, []string{"docker", "info", "--format", "{{.ServerVersion}}"})
		if err == nil {
			if v := strings.TrimSpace(out); v != "" {
				return v
			}
		}
		if attempt == 0 {
			time.Sleep(2 * time.Second)
		}
	}
	return ""
}

// scanWSLDistros lists the WSL distro names from `wsl.exe --list --quiet`.
// WSL output is UTF-16LE, so it is decoded before each line is read. Any
// failure means "no distro found", never an error for the caller.
func (s *Scanner) scanWSLDistros(ctx context.Context) []string {
	if _, err := s.LookPath("wsl.exe"); err != nil {
		return nil
	}
	raw, err := s.Run(ctx, []string{"wsl.exe", "-l", "-v"})
	if err != nil && raw == "" {
		return nil
	}
	names, _ := ParseWSLListV(raw)
	return names
}

// ParseWSLList turns `wsl.exe -l -v` style output into distro names.
// The default distro is marked with `*`. Docker Desktop's own hidden
// Linux is also listed here; pickWSLDistro decides which one ia uses.
// A parallel `defaults` slice (same length) is filled when requested via
// ParseWSLListV. This simpler form is kept for callers that only need names.
func ParseWSLList(raw string) []string {
	names, _ := ParseWSLListV(raw)
	return names
}

// ParseWSLListV returns distro names in listed order and a parallel slice
// marking the default distro (the row starting with `*`).
func ParseWSLListV(raw string) ([]string, []bool) {
	if strings.Contains(raw, "\x00") {
		var b strings.Builder
		for i := 0; i+1 < len(raw); i += 2 {
			if raw[i] != 0 {
				b.WriteByte(raw[i])
			}
		}
		raw = b.String()
	}
	var names []string
	var defaults []bool
	for _, ln := range strings.Split(raw, "\n") {
		trim := strings.TrimSpace(ln)
		if trim == "" || strings.HasPrefix(trim, "NAME") && strings.Contains(trim, "STATE") {
			continue
		}
		low := strings.ToLower(trim)
		if strings.Contains(low, "no installed") || strings.Contains(low, "subsystem") && strings.Contains(low, "no ") {
			continue
		}
		def := strings.HasPrefix(trim, "*")
		trim = strings.TrimPrefix(trim, "*")
		f := strings.Fields(trim)
		if len(f) == 0 {
			continue
		}
		// A real distro line has a STATE and VERSION column; skip
		// hint lines that mention wsl.exe.
		if strings.Contains(trim, "wsl.exe") {
			continue
		}
		names = append(names, f[0])
		defaults = append(defaults, def)
	}
	return names, defaults
}

// pickWSLDistro chooses the distro ia should use for --in wsl.
// Docker Desktop marks its hidden distro as the default. That distro is
// not a normal Linux where you install tools, so ia uses the first real
// distro instead. When only the hidden distro exists, ia uses it only
// if it is named in WSLDistros and no other distro exists is false --
// see below: with no other distro, the hidden one is still not usable
// for installs, so ia reports no usable distro. `preferred` is the
// default distro name when known; tests pass it directly.
func pickWSLDistro(distros []string, preferred string) string {
	if len(distros) == 0 {
		return ""
	}
	isInternal := func(n string) bool {
		return strings.EqualFold(n, "docker-desktop")
	}
	// First real (non-internal) distro wins. This covers the common case
	// where Docker Desktop owns the default star.
	for _, d := range distros {
		if !isInternal(d) {
			return d
		}
	}
	// Only the internal distro exists: not usable for tool installs.
	return ""
}

// isInternalWSLDistro reports whether a distro is the internal one that
// Docker Desktop uses for its engine.
func isInternalWSLDistro(name string) bool {
	return strings.EqualFold(name, "docker-desktop")
}

// ScanWSLManagers exposes the WSL manager scan for a named distro.
// It is used after the user picks a distro with --distro, so the
// planner sees that distro's managers, not the default one's.
func (s *Scanner) ScanWSLManagers(ctx context.Context, distro string) []string {
	return s.scanWSLManagers(ctx, distro)
}

// scanWSLManagers checks which Linux package managers exist inside the
// chosen WSL distro, by running `command -v` there.
func (s *Scanner) scanWSLManagers(ctx context.Context, distro string) []string {
	c, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	args := []string{"wsl.exe"}
	if distro != "" {
		args = append(args, "-d", distro)
	}
	args = append(args, "--exec", "bash", "-lc", "command -v apt-get >/dev/null 2>&1 && echo apt; command -v dnf >/dev/null 2>&1 && echo dnf; command -v pacman >/dev/null 2>&1 && echo pacman; command -v zypper >/dev/null 2>&1 && echo zypper; command -v apk >/dev/null 2>&1 && echo apk; command -v brew >/dev/null 2>&1 && echo brew")
	out, err := s.Run(c, args)
	if err != nil && out == "" {
		// One retry: a cold WSL start can be slow on the first call.
		out, err = s.Run(c, args)
		if err != nil && out == "" {
			return nil
		}
	}
	bins := map[string]string{"apt": "apt-get", "dnf": "dnf", "pacman": "pacman", "zypper": "zypper", "apk": "apk", "brew": "brew"}
	var found []string
	for _, ln := range strings.Split(out, "\n") {
		ln = strings.TrimSpace(ln)
		if ln != "" {
			if _, ok := bins[ln]; ok {
				found = append(found, ln)
			}
		}
	}
	return found
}

// WSLDetect probes a tool inside the chosen WSL distro. It returns the same
// Detection shape as Detect, with Env "wsl". A missing distro is an empty
// Detection, never an error.
func (s *Scanner) WSLDetect(ctx context.Context, info Info, probes []preset.Probe) Detection {
	if info.WSLDistro == "" {
		return Detection{}
	}
	for _, p := range probes {
		if len(p.Command) == 0 {
			continue
		}
		c, cancel := context.WithTimeout(ctx, 30*time.Second)
		cmd := []string{"bash", "-lc", strings.Join(p.Command, " ")}
		out, err := s.Run(c, append([]string{"wsl.exe", "-d", info.WSLDistro, "--exec"}, cmd...))
		cancel()
		version := ExtractVersion(out, p.VersionRegex)
		if err != nil && version == "" {
			continue
		}
		return Detection{Installed: true, Version: version, Via: "wsl", OnPath: true, BinaryOnPath: true, Env: "wsl"}
	}
	return Detection{}
}

// DockerDetect probes a tool inside its ia-<tool> Docker container. It
// returns the container's tool version when the probe works. When Docker is
// not running it reports only that the container exists (or nothing).
func (s *Scanner) DockerDetect(ctx context.Context, info Info, tool string, probes []preset.Probe) Detection {
	if !info.DockerAvailable {
		return Detection{}
	}
	name := "ia-" + tool
	containerExists := false
	if info.DockerRunning {
		out, err := s.Run(ctx, []string{"docker", "inspect", "--format", "{{.State.Status}}", name})
		if err == nil && strings.TrimSpace(out) != "" {
			containerExists = true
		}
	} else {
		// Engine down: a saved container image may still exist, but we cannot
		// ask. Report nothing rather than a wrong answer.
		return Detection{}
	}
	if !containerExists {
		return Detection{}
	}
	for _, p := range probes {
		if len(p.Command) == 0 {
			continue
		}
		argv := append([]string{"docker", "exec", name}, p.Command...)
		out, err := s.Run(ctx, argv)
		version := ExtractVersion(out, p.VersionRegex)
		if err != nil && version == "" {
			continue
		}
		return Detection{Installed: true, Version: version, Via: "docker", OnPath: true, BinaryOnPath: true, Env: "docker", Container: true}
	}
	return Detection{Container: true, Env: "docker"}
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

// Detect runs each probe in order and returns the first that works. A probe
// binary that exists but fails is remembered (BinaryOnPath + ProbeFailed)
// and the remaining probes still run, but it does not count as installed:
// a broken stub must not stop ia from installing the real tool.
func (s *Scanner) Detect(ctx context.Context, probes []preset.Probe) Detection {
	var failed Detection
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
			failed = Detection{BinaryOnPath: true, ProbeFailed: true}
			continue // e.g. a Windows Store python stub that just errors
		}
		return Detection{Installed: true, Version: version, Via: "path", OnPath: true, BinaryOnPath: true}
	}
	return failed
}

// ManagerDetection asks the package managers named in methods whether they
// have any of the method packages installed. It catches the case where a
// tool is installed but its folder is not on this terminal's PATH yet (the
// terminal must be reopened), so ia does not install it a second time.
func (s *Scanner) ManagerDetection(_ context.Context, info Info, methods []preset.Method) Detection {
	for _, m := range methods {
		if !contains(info.Managers, m.Manager) {
			continue
		}
		if len(m.OS) > 0 && !contains(m.OS, s.GOOS) {
			continue
		}
		for _, pkg := range m.Packages {
			if ver, ok := info.ManagerInstalled[m.Manager+":"+strings.ToLower(pkg)]; ok {
				return Detection{Installed: true, Via: m.Manager, Manager: m.Manager, Package: pkg, ManagerVersion: ver}
			}
		}
	}
	return Detection{}
}

// scanManagerInstalled lists what each available manager thinks is installed.
// Failures are silent on purpose: detection must never break a command.
// The list is capped in size so a slow machine stays responsive.
func (s *Scanner) scanManagerInstalled(ctx context.Context, info Info) map[string]string {
	out := map[string]string{}
	for _, m := range info.Managers {
		var argv []string
		switch m {
		case "winget":
			argv = []string{"winget", "list", "--accept-source-agreements", "--disable-interactivity"}
		case "choco":
			argv = []string{"choco", "list", "--limit-output"}
		case "scoop":
			argv = []string{"scoop", "list"}
		case "brew":
			argv = []string{"brew", "list", "--versions"}
		case "apt":
			argv = []string{"dpkg", "-l"}
		case "dnf":
			argv = []string{"rpm", "-qa", "--queryformat", "%{NAME} %{VERSION}\n"}
		case "pacman":
			argv = []string{"pacman", "-Q"}
		case "zypper":
			argv = []string{"rpm", "-qa", "--queryformat", "%{NAME} %{VERSION}\n"}
		case "apk":
			argv = []string{"apk", "info"}
		case "npm":
			argv = []string{"npm", "list", "--global", "--depth=0"}
		default:
			continue
		}
		raw, err := s.Run(ctx, argv)
		if err != nil && raw == "" {
			continue
		}
		for k, v := range parseManagerList(m, raw) {
			out[k] = v
		}
		if len(out) > 2000 {
			break
		}
	}
	return out
}

// parseManagerList turns one manager's list output into the shared
// "manager:package" -> version map. Parsing is exact-match only: a package
// counts as installed only when its full name matches.
func parseManagerList(manager, raw string) map[string]string {
	out := map[string]string{}
	lines := strings.Split(raw, "\n")
	switch manager {
	case "npm":
		// npm list --global --depth=0 prints lines like "├── sculta-3d@0.4.7".
		for _, ln := range lines {
			ln = strings.TrimSpace(ln)
			if i := strings.Index(ln, "── "); i >= 0 {
				ln = strings.TrimSpace(ln[i+4:])
			}
			at := strings.LastIndex(ln, "@")
			if at <= 0 || at == len(ln)-1 {
				continue
			}
			out[manager+":"+strings.ToLower(ln[:at])] = ln[at+1:]
		}
	case "choco":
		for _, ln := range lines {
			ln = strings.TrimSpace(ln)
			if i := strings.Index(ln, "|"); i > 0 {
				out[manager+":"+strings.ToLower(strings.TrimSpace(ln[:i]))] = strings.TrimSpace(ln[i+1:])
			}
		}
	case "scoop":
		sawHeader := false
		for _, ln := range lines {
			ln = strings.TrimSpace(ln)
			if strings.HasPrefix(ln, "Name") {
				sawHeader = true
				continue
			}
			if !sawHeader || ln == "" {
				continue
			}
			f := strings.Fields(ln)
			if len(f) >= 2 {
				out[manager+":"+strings.ToLower(f[0])] = f[1]
			}
		}
	case "brew":
		for _, ln := range lines {
			f := strings.Fields(ln)
			if len(f) >= 2 {
				out[manager+":"+strings.ToLower(f[0])] = f[1]
			}
		}
	case "pacman":
		for _, ln := range lines {
			f := strings.Fields(ln)
			if len(f) >= 2 {
				out[manager+":"+strings.ToLower(f[0])] = f[1]
			}
		}
	case "apk":
		for _, ln := range lines {
			ln = strings.TrimSpace(ln)
			if ln == "" {
				continue
			}
			if i := strings.LastIndex(ln, "-"); i > 0 {
				out[manager+":"+strings.ToLower(ln[:i])] = ln[i+1:]
			}
		}
	case "apt":
		for _, ln := range lines {
			f := strings.Fields(ln)
			if len(f) >= 3 && f[0] == "ii" {
				out[manager+":"+strings.ToLower(f[1])] = f[2]
			}
		}
	case "dnf", "zypper":
		for _, ln := range lines {
			f := strings.Fields(ln)
			if len(f) >= 2 {
				out[manager+":"+strings.ToLower(f[0])] = f[1]
			}
		}
	case "winget":
		// Rows look like: Name  Id  Version  [Available]  [Source].
		// The Id is a dotted token; the version follows it. Names with
		// spaces are fine because we search for the dotted token.
		for _, ln := range lines {
			f := strings.Fields(ln)
			for i, tok := range f {
				if strings.Contains(tok, ".") && i+1 < len(f) {
					out[manager+":"+strings.ToLower(tok)] = f[i+1]
					break
				}
			}
		}
	}
	return out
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
