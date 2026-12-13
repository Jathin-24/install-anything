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
	plan := &Plan{Preset: p.Name, Op: req.Op, Version: req.Version}

	switch req.Op {
	case pkgmgr.Install:
		if det.Installed && (req.Version == "" || VersionMatches(det.Version, req.Version)) {
			plan.Skip = true
			plan.Reason = "already installed" + versionSuffix(det.Version)
			// No command runs, but ia still records the tool. Name the method
			// that would have installed it, so `ia list` shows a manager.
			if method, err := selectMethod(p, info, req.Via); err == nil {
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
		if !det.Installed {
			plan.Skip = true
			plan.Reason = "not installed, nothing to do"
			return plan, nil
		}
	default:
		return nil, fmt.Errorf("planner: unknown operation %q", req.Op)
	}

	m, err := selectMethod(p, info, req.Via)
	if err != nil {
		return nil, err
	}
	plan.Manager = m.Manager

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
	mgr, _ := pkgmgr.Get(m.Manager)
	sudo := mgr.Root && info.OS != "windows" && !info.IsRoot
	if sudo && !info.HasSudo {
		return nil, fmt.Errorf("%s needs administrator rights: run ia as root or install sudo", m.Manager)
	}
	for _, argv := range cmds {
		st := Step{Argv: argv, Env: append([]string(nil), mgr.Env...)}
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
	return plan, nil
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
