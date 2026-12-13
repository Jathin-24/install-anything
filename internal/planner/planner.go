// Package planner turns (preset, machine scan, what is already installed) into
// an ordered, explicit command plan. It never runs anything.
package planner

import (
	"errors"
	"fmt"
	"strings"

	"github.com/Jathin-24/install-anything/internal/pkgmgr"
	"github.com/Jathin-24/install-anything/internal/preset"
	"github.com/Jathin-24/install-anything/internal/scanner"
)

// Request describes what the user asked for.
type Request struct {
	Preset  *preset.Preset
	Op      pkgmgr.Op
	Version string // optional, install only
	Via     string // optional package manager override
	// Env optionally targets another environment even on a Windows host:
	// "wsl" installs inside the default WSL distro, "docker" installs
	// inside the ia-<tool> Docker container. Empty means the host system.
	Env string
	// Refresh removes the old Docker container first, so the tool lands
	// on a clean, current image. It only affects Docker installs.
	Refresh bool
}

// Step is one command to run.
type Step struct {
	Argv []string `json:"argv"`
	Env  []string `json:"env,omitempty"`
}

// String renders the step the way a user would type it.
func (s Step) String() string {
	parts := append(append([]string(nil), s.Env...), s.Argv...)
	return Quote(parts)
}

// Plan is the full result.
type Plan struct {
	Preset  string
	Op      pkgmgr.Op
	Manager string
	Version string
	Env     string // host | wsl | docker
	Steps   []Step
	Skip    bool
	Reason  string
	Notes   []string
}

// Build creates a plan. A Plan with Skip=true means there is nothing to do.
func Build(req Request, info scanner.Info, det scanner.Detection) (*Plan, error) {
	p := req.Preset
	if p == nil {
		return nil, errors.New("planner: nil preset")
	}
	plan := &Plan{Preset: p.Name, Op: req.Op, Version: req.Version, Env: envOrHost(req.Env)}

	if err := validateEnv(req, info); err != nil {
		return nil, err
	}

	switch req.Op {
	case pkgmgr.Install:
		if det.Installed && (req.Version == "" || VersionMatches(det.Version, req.Version)) {
			plan.Skip = true
			plan.Reason = "already installed" + versionSuffix(det.Version)
			// No command runs, but ia still records the tool. Name the method
			// that would have installed it, so `ia list` shows a manager.
			if req.Env == "wsl" {
				plan.Manager = det.Manager
			} else if req.Env == "docker" {
				plan.Manager = "docker"
			} else if method, err := selectMethod(p, info, req.Via); err == nil {
				plan.Manager = method.Manager
			}
			return plan, nil
		}
	case pkgmgr.Upgrade:
		if req.Version != "" {
			return nil, errors.New("upgrade does not take a version; it moves to the newest available")
		}
		if !det.Installed {
			return nil, fmt.Errorf("%s is not installed (run: ia install %s)", p.Name, p.Name)
		}
	case pkgmgr.Uninstall:
		if req.Version != "" {
			return nil, errors.New("uninstall does not take a version")
		}
		if !det.Installed && !(req.Env == "docker" && det.Container) {
			plan.Skip = true
			plan.Reason = "not installed, nothing to do"
			return plan, nil
		}
	default:
		return nil, fmt.Errorf("planner: unknown operation %q", req.Op)
	}

	m, err := selectEnvMethod(p, info, req)
	if err != nil {
		return nil, err
	}
	if req.Env == "docker" {
		plan.Manager = "docker"
	} else {
		plan.Manager = m.Manager
	}

	pkgs := append([]string(nil), m.Packages...)
	flagVersion := ""
	if req.Version != "" {
		switch {
		case len(m.VersionPackages) > 0:
			pkgs = pkgs[:0]
			for _, vp := range m.VersionPackages {
				pkgs = append(pkgs, expandVersion(vp, req.Version))
			}
		case pkgmgr.SupportsVersionFlag(m.Manager):
			flagVersion = req.Version
		default:
			return nil, fmt.Errorf("%s via %s cannot install a specific version; install without @%s or choose another method with --via", p.Name, m.Manager, req.Version)
		}
	}

	cmds, err := pkgmgr.Commands(m.Manager, req.Op, pkgs, m.Cask, flagVersion)
	if err != nil {
		return nil, err
	}
	if req.Env == "docker" {
		cmds, err = dockerCommands(p.Name, req.Op, cmds, mgrEnvFor(m.Manager), det.Container, req.Refresh)
		if err != nil {
			return nil, err
		}
	}
	mgr, _ := pkgmgr.Get(m.Manager)
	sudo := mgr.Root && info.OS != "windows" && !info.IsRoot && req.Env == ""
	if sudo && !info.HasSudo {
		return nil, fmt.Errorf("%s needs administrator rights: run ia as root or install sudo", m.Manager)
	}
	for _, argv := range cmds {
		st := Step{Argv: argv, Env: append([]string(nil), mgr.Env...)}
		if req.Env == "wsl" {
			st.Argv = wslWrap(argv, mgr.Env, info.WSLDistro)
			st.Env = nil
		}
		if sudo {
			wrapped := []string{"sudo"}
			if len(st.Env) > 0 {
				wrapped = append(wrapped, "env")
				wrapped = append(wrapped, st.Env...)
			}
			st.Argv = append(wrapped, argv...)
			st.Env = nil
		}
		plan.Steps = append(plan.Steps, st)
	}
	if sudo {
		plan.Notes = append(plan.Notes, "Administrator rights are needed; you may be asked for your password.")
	}
	if mgr.Hint != "" {
		plan.Notes = append(plan.Notes, mgr.Hint)
	}
	if m.Notes != "" {
		plan.Notes = append(plan.Notes, m.Notes)
	}
	if req.Env == "wsl" {
		plan.Notes = append(plan.Notes, "Installs inside the WSL distro "+info.WSLDistro+"; run the tool there with: wsl.exe -d "+info.WSLDistro+" --exec "+p.Name+", not in this Windows terminal.")
	}
	if req.Env == "docker" {
		plan.Notes = append(plan.Notes, "Installs inside the ia-"+p.Name+" Docker container; run the tool with: docker exec ia-"+p.Name+" "+p.Name)
	}
	return plan, nil
}

func envOrHost(env string) string {
	if env == "" {
		return "host"
	}
	return env
}

// validateEnv rejects targets the machine cannot serve, with a plain reason.
func validateEnv(req Request, info scanner.Info) error {
	switch req.Env {
	case "":
		return nil
	case "wsl":
		if info.OS != "windows" {
			return fmt.Errorf("WSL targets need a Windows host (this host is %s)", info.OS)
		}
		if len(info.WSLDistros) == 0 {
			return fmt.Errorf("no WSL distro installed: run `wsl.exe --install -d Ubuntu` first, open Ubuntu once, then run ia again")
		}
		if info.WSLDistro == "" {
			return fmt.Errorf("no usable WSL distro found: only Docker Desktop's internal Linux is present. Install Ubuntu with `wsl.exe --install -d Ubuntu`, open Ubuntu once, then run ia again")
		}
		return nil
	case "docker":
		if !info.DockerAvailable {
			return fmt.Errorf("Docker program not found on this machine")
		}
		if !info.DockerRunning {
			return fmt.Errorf("Docker is installed but not running: start Docker Desktop (or your Docker engine), then run ia again")
		}
		return nil
	default:
		return fmt.Errorf("unknown environment %q (use host, wsl or docker)", req.Env)
	}
}

// selectEnvMethod picks the method for the requested environment. On the
// host it is the old behaviour. For WSL it picks a Linux method whose
// manager exists inside the distro. For Docker it picks a Linux method for
// the container image.
func selectEnvMethod(p *preset.Preset, info scanner.Info, req Request) (preset.Method, error) {
	switch req.Env {
	case "wsl":
		avail := map[string]bool{}
		for _, m := range info.WSLManagers {
			avail[m] = true
		}
		for _, m := range p.Methods {
			if len(m.OS) > 0 && !containsStr(m.OS, "linux") {
				continue
			}
			if req.Via != "" && m.Manager != req.Via {
				continue
			}
			if avail[m.Manager] {
				return m, nil
			}
		}
		found := "none"
		if len(info.WSLManagers) > 0 {
			found = strings.Join(info.WSLManagers, ", ")
		}
		via := req.Via
		if via == "" {
			via = "any Linux manager"
		}
		return preset.Method{}, fmt.Errorf("no supported package manager for %s inside WSL (preset supports: %s via %s; found inside WSL: %s)", p.Name, managersOf(p), via, found)
	case "docker":
		// The container image is Debian-based, so apt + sudo inside the
		// container is the single supported path in v1.
		want := map[string]string{"docker": "docker.io"}
		pkg := ""
		for _, m := range p.Methods {
			if m.Manager != "apt" {
				continue
			}
			if len(m.OS) > 0 && !containsStr(m.OS, "linux") {
				continue
			}
			if req.Via != "" && req.Via != "docker" && m.Manager != req.Via {
				continue
			}
			if len(m.Packages) == 0 {
				continue
			}
			pkg = m.Packages[0]
			if repl, ok := want[p.Name]; ok {
				pkg = repl
			}
			return preset.Method{Manager: "apt", Packages: []string{pkg}, Notes: m.Notes}, nil
		}
		return preset.Method{}, fmt.Errorf("no Linux method to install %s inside Docker", p.Name)
	default:
		if req.Env != "" {
			return preset.Method{}, fmt.Errorf("unknown environment %q (use host, wsl or docker)", req.Env)
		}
		return selectMethod(p, info, req.Via)
	}
}

func selectMethod(p *preset.Preset, info scanner.Info, via string) (preset.Method, error) {
	avail := map[string]bool{}
	for _, m := range info.Managers {
		avail[m] = true
	}
	osOK := func(m preset.Method) bool {
		if len(m.OS) == 0 {
			return true
		}
		for _, o := range m.OS {
			if o == info.OS {
				return true
			}
		}
		return false
	}
	if via != "" {
		for _, m := range p.Methods {
			if m.Manager != via || !osOK(m) {
				continue
			}
			if !avail[via] {
				return preset.Method{}, fmt.Errorf("package manager %q was not found on this machine", via)
			}
			return m, nil
		}
		return preset.Method{}, fmt.Errorf("preset %s has no method for %q on %s (it has: %s)", p.Name, via, info.OS, managersOf(p))
	}
	for _, m := range p.Methods {
		if avail[m.Manager] && osOK(m) {
			return m, nil
		}
	}
	found := "none"
	if len(info.Managers) > 0 {
		found = strings.Join(info.Managers, ", ")
	}
	return preset.Method{}, fmt.Errorf("no supported package manager for %s on this machine (preset supports: %s; found: %s)", p.Name, managersOf(p), found)
}

func managersOf(p *preset.Preset) string {
	var n []string
	for _, m := range p.Methods {
		n = append(n, m.Manager)
	}
	return strings.Join(n, ", ")
}

func expandVersion(tmpl, version string) string {
	major, _, _ := strings.Cut(version, ".")
	return strings.NewReplacer("{version}", version, "{major}", major).Replace(tmpl)
}

// VersionMatches reports whether the installed version satisfies the wanted one
// on dotted boundaries: "20" matches "20.11.1" but "2" does not match "20.1".
func VersionMatches(have, want string) bool {
	have, want = strings.TrimPrefix(have, "v"), strings.TrimPrefix(want, "v")
	return have == want || strings.HasPrefix(have, want+".")
}

func versionSuffix(v string) string {
	if v == "" {
		return ""
	}
	return " (" + v + ")"
}

func containsStr(list []string, v string) bool {
	for _, s := range list {
		if s == v {
			return true
		}
	}
	return false
}

// wslWrap turns one host command into a command that runs inside the
// chosen WSL distro. Manager environment is passed through `env`.
// distro is required when known; callers pass info.WSLDistro. When empty,
// wsl.exe uses its default distro (old behaviour, for tests).
func wslWrap(argv []string, env []string, distro string) []string {
	inner := append([]string(nil), argv...)
	if len(env) > 0 {
		wrapped := []string{"env"}
		wrapped = append(wrapped, env...)
		wrapped = append(wrapped, argv...)
		inner = wrapped
	}
	out := []string{"wsl.exe", "--exec", "bash", "-lc", strings.Join(inner, " ")}
	if distro != "" {
		out = []string{"wsl.exe", "-d", distro, "--exec", "bash", "-lc", strings.Join(inner, " ")}
	}
	return out
}

func mgrEnvFor(manager string) []string {
	mgr, ok := pkgmgr.Get(manager)
	if !ok {
		return nil
	}
	return mgr.Env
}

func dockerInnerCmd(env []string, argv []string) string {
	inner := append([]string(nil), argv...)
	if len(env) > 0 {
		inner = append([]string{"env"}, append(append([]string(nil), env...), argv...)...)
	}
	return Quote(inner)
}

// dockerCommands wraps host apt commands so they run inside the ia-<tool>
// container. The first install creates the container image with the tool
// already installed; later operations run inside the existing container.
func dockerCommands(tool string, op pkgmgr.Op, cmds [][]string, env []string, containerExists bool, refresh ...bool) ([][]string, error) {
	name := "ia-" + tool
	switch op {
	case pkgmgr.Install, pkgmgr.Upgrade:
		if !toolIsContainerSafe(tool) {
			return nil, fmt.Errorf("%s cannot run as a long-lived Docker tool container", tool)
		}
		var out [][]string
		wantRefresh := len(refresh) > 0 && refresh[0]
		if wantRefresh && containerExists {
			out = append(out, []string{"docker", "rm", "-f", name})
			containerExists = false
		}
		if !containerExists {
			out = append(out, []string{"docker", "run", "--name", name, "-d", "--entrypoint", "sleep", "debian:bookworm-slim", "infinity"})
		}
		if wantRefresh && len(out) > 0 {
			// Note for the plan; the rm step above already recreates fresh.
		}
		for _, c := range cmds {
			wrapped := []string{"docker", "exec", name, "bash", "-lc", dockerInnerCmd(env, c)}
			out = append(out, wrapped)
		}
		return out, nil
	case pkgmgr.Uninstall:
		return [][]string{{"docker", "rm", "-f", name}}, nil
	default:
		return nil, fmt.Errorf("planner: unknown operation %q", op)
	}
}

func toolIsContainerSafe(tool string) bool {
	// GUI-only or host-bound tools do not belong in a headless container.
	switch tool {
	case "docker", "vscode":
		return false
	}
	return true
}

// Quote renders argv for display, quoting arguments that need it.
func Quote(argv []string) string {
	out := make([]string, len(argv))
	for i, a := range argv {
		if a == "" || strings.ContainsAny(a, " \t\"'$&|;<>()*?[]{}\\") {
			out[i] = "'" + strings.ReplaceAll(a, "'", `'\''`) + "'"
		} else {
			out[i] = a
		}
	}
	return strings.Join(out, " ")
}
