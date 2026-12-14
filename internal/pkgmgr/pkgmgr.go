// Package pkgmgr knows how to drive each supported system package manager.
//
// Commands are always returned as argument vectors (never shell strings), so
// package names can never be interpreted by a shell.
package pkgmgr

import (
	"errors"
	"fmt"
	"sort"
	"strings"
)

// Op is an operation ia can perform on a preset.
type Op string

const (
	Install   Op = "install"
	Upgrade   Op = "upgrade"
	Uninstall Op = "uninstall"
)

// Manager describes one package manager.
type Manager struct {
	Name   string   // name used in presets, e.g. "apt"
	Binary string   // executable to look for, e.g. "apt-get"
	OS     []string // GOOS values it works on
	Root   bool     // needs root privileges on Unix
	Env    []string // environment for non-interactive operation
	Hint   string   // extra note shown in plans
}

var managers = []Manager{
	{Name: "apt", Binary: "apt-get", OS: []string{"linux"}, Root: true, Env: []string{"DEBIAN_FRONTEND=noninteractive"}},
	{Name: "dnf", Binary: "dnf", OS: []string{"linux"}, Root: true},
	{Name: "pacman", Binary: "pacman", OS: []string{"linux"}, Root: true},
	{Name: "zypper", Binary: "zypper", OS: []string{"linux"}, Root: true},
	{Name: "apk", Binary: "apk", OS: []string{"linux"}, Root: true},
	{Name: "brew", Binary: "brew", OS: []string{"darwin", "linux"}},
	{Name: "winget", Binary: "winget", OS: []string{"windows"}},
	{Name: "choco", Binary: "choco", OS: []string{"windows"}, Hint: "Chocolatey needs an Administrator terminal."},
	{Name: "scoop", Binary: "scoop", OS: []string{"windows"}},
	{Name: "npm", Binary: "npm", OS: []string{"linux", "darwin", "windows"}, Hint: "npm installs into your own user folder. On Linux, a Node.js from nvm needs no administrator rights."},
}

// All returns every known manager.
func All() []Manager { return append([]Manager(nil), managers...) }

// Get looks a manager up by name.
func Get(name string) (Manager, bool) {
	for _, m := range managers {
		if m.Name == name {
			return m, true
		}
	}
	return Manager{}, false
}

// Names returns the sorted names of all known managers.
func Names() []string {
	var n []string
	for _, m := range managers {
		n = append(n, m.Name)
	}
	sort.Strings(n)
	return n
}

// SupportsVersionFlag reports whether the manager can pin a version with a
// command-line flag (as opposed to a differently named package).
func SupportsVersionFlag(name string) bool { return name == "winget" || name == "choco" }

// npmLatest names the newest published version of a package. A scoped name
// such as @scope/tool keeps its scope and only gains the tag.
func npmLatest(pkg string) string {
	if strings.HasSuffix(pkg, "@latest") {
		return pkg
	}
	return pkg + "@latest"
}

func cat(prefix []string, rest ...string) []string {
	out := make([]string, 0, len(prefix)+len(rest))
	out = append(out, prefix...)
	return append(out, rest...)
}

// Commands returns the ordered argument vectors that perform op for pkgs.
// version is only honoured by managers where SupportsVersionFlag is true.
func Commands(name string, op Op, pkgs []string, cask bool, version string) ([][]string, error) {
	if len(pkgs) == 0 {
		return nil, errors.New("pkgmgr: no packages given")
	}
	if version != "" {
		if !SupportsVersionFlag(name) {
			return nil, fmt.Errorf("pkgmgr: %s cannot pin a version with a flag", name)
		}
		if len(pkgs) != 1 {
			return nil, errors.New("pkgmgr: version pinning needs exactly one package")
		}
	}
	bad := func() ([][]string, error) {
		return nil, fmt.Errorf("pkgmgr: %s does not support %q", name, op)
	}
	switch name {
	case "apt":
		switch op {
		case Install:
			return [][]string{{"apt-get", "update"}, cat([]string{"apt-get", "install", "-y"}, pkgs...)}, nil
		case Upgrade:
			return [][]string{{"apt-get", "update"}, cat([]string{"apt-get", "install", "--only-upgrade", "-y"}, pkgs...)}, nil
		case Uninstall:
			return [][]string{cat([]string{"apt-get", "remove", "-y"}, pkgs...)}, nil
		}
	case "dnf":
		switch op {
		case Install:
			return [][]string{cat([]string{"dnf", "install", "-y"}, pkgs...)}, nil
		case Upgrade:
			return [][]string{cat([]string{"dnf", "upgrade", "-y"}, pkgs...)}, nil
		case Uninstall:
			return [][]string{cat([]string{"dnf", "remove", "-y"}, pkgs...)}, nil
		}
	case "pacman":
		switch op {
		case Install:
			return [][]string{cat([]string{"pacman", "-S", "--noconfirm", "--needed"}, pkgs...)}, nil
		case Upgrade:
			return [][]string{cat([]string{"pacman", "-S", "--noconfirm"}, pkgs...)}, nil
		case Uninstall:
			return [][]string{cat([]string{"pacman", "-Rs", "--noconfirm"}, pkgs...)}, nil
		}
	case "zypper":
		switch op {
		case Install:
			return [][]string{cat([]string{"zypper", "--non-interactive", "install"}, pkgs...)}, nil
		case Upgrade:
			return [][]string{cat([]string{"zypper", "--non-interactive", "update"}, pkgs...)}, nil
		case Uninstall:
			return [][]string{cat([]string{"zypper", "--non-interactive", "remove"}, pkgs...)}, nil
		}
	case "apk":
		switch op {
		case Install:
			return [][]string{{"apk", "update"}, cat([]string{"apk", "add"}, pkgs...)}, nil
		case Upgrade:
			return [][]string{{"apk", "update"}, cat([]string{"apk", "add", "-u"}, pkgs...)}, nil
		case Uninstall:
			return [][]string{cat([]string{"apk", "del"}, pkgs...)}, nil
		}
	case "brew":
		verb := map[Op]string{Install: "install", Upgrade: "upgrade", Uninstall: "uninstall"}[op]
		if verb == "" {
			return bad()
		}
		args := []string{"brew", verb}
		if cask {
			args = append(args, "--cask")
		}
		return [][]string{cat(args, pkgs...)}, nil
	case "winget":
		var out [][]string
		for _, p := range pkgs {
			switch op {
			case Install:
				c := []string{"winget", "install", "--id", p, "-e", "--accept-package-agreements", "--accept-source-agreements", "--disable-interactivity"}
				if version != "" {
					c = append(c, "--version", version)
				}
				out = append(out, c)
			case Upgrade:
				out = append(out, []string{"winget", "upgrade", "--id", p, "-e", "--accept-package-agreements", "--accept-source-agreements", "--disable-interactivity"})
			case Uninstall:
				out = append(out, []string{"winget", "uninstall", "--id", p, "-e"})
			default:
				return bad()
			}
		}
		return out, nil
	case "choco":
		verb := map[Op]string{Install: "install", Upgrade: "upgrade", Uninstall: "uninstall"}[op]
		if verb == "" {
			return bad()
		}
		c := cat([]string{"choco", verb, "-y"}, pkgs...)
		if version != "" && op == Install {
			c = append(c, "--version", version)
		}
		return [][]string{c}, nil
	case "scoop":
		verb := map[Op]string{Install: "install", Upgrade: "update", Uninstall: "uninstall"}[op]
		if verb == "" {
			return bad()
		}
		return [][]string{cat([]string{"scoop", verb}, pkgs...)}, nil
	case "npm":
		switch op {
		case Install:
			return [][]string{cat([]string{"npm", "install", "--global"}, pkgs...)}, nil
		case Upgrade:
			// npm has no separate upgrade; installing the package again with
			// the latest tag moves it to the newest version.
			var out [][]string
			for _, p := range pkgs {
				out = append(out, []string{"npm", "install", "--global", npmLatest(p)})
			}
			return out, nil
		case Uninstall:
			return [][]string{cat([]string{"npm", "uninstall", "--global"}, pkgs...)}, nil
		}
		return bad()
	default:
		return nil, fmt.Errorf("pkgmgr: unknown manager %q", name)
	}
	return bad()
}
