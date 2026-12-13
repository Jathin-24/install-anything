package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/Jathin-24/install-anything/internal/state"
)

func init() {
	register("doctor", "Check this machine and ia's own health", cmdDoctor)
}

// doctorCheck is one line of the doctor report, also usable as JSON.
type doctorCheck struct {
	Level   string `json:"level"`
	Message string `json:"message"`
}

// doctorReport is the machine-readable form printed by `ia doctor --json`.
type doctorReport struct {
	OS              string        `json:"os"`
	Arch            string        `json:"arch"`
	Distro          string        `json:"distro,omitempty"`
	DistroVersion   string        `json:"distro_version,omitempty"`
	WSL             bool          `json:"wsl"`
	WSLDistros      []string      `json:"wsl_distros,omitempty"`
	WSLManagers     []string      `json:"wsl_managers,omitempty"`
	DockerAvailable bool          `json:"docker_available"`
	DockerRunning   bool          `json:"docker_running"`
	DockerVersion   string        `json:"docker_version,omitempty"`
	Managers        []string      `json:"package_managers"`
	Checks          []doctorCheck `json:"checks"`
	OK              bool          `json:"ok"`
}

func orNone(list []string) string {
	if len(list) == 0 {
		return "none"
	}
	return strings.Join(list, ", ")
}

func cmdDoctor(ctx context.Context, a *App, args []string) error {
	fs := newFlagSet("doctor")
	asJSON := fs.Bool("json", false, "")
	fixState := fs.Bool("fix-state", false, "")
	fixPATH := fs.Bool("fix-path", false, "")
	if _, err := parse(fs, args, "ia doctor [--json] [--fix-state] [--fix-path]"); err != nil {
		return err
	}
	if *fixPATH {
		return fixPath(a.Out)
	}
	if *fixState {
		st := a.store()
		if _, err := st.List(); err != nil {
			var corrupt *state.CorruptError
			if errors.As(err, &corrupt) {
				backup, ferr := st.BackupCorrupt()
				if ferr != nil {
					return ferr
				}
				fmt.Fprintf(a.Out, "State file was corrupt. Moved it to %s and started a clean list. Run `ia status --adopt` to track tools already on this PC.\n", backup)
				return nil
			}
			return err
		}
		fmt.Fprintln(a.Out, "State file is fine. Nothing to fix.")
		return nil
	}
	fails := 0
	checks := []doctorCheck{}
	report := func(level, msg string) {
		if level == "fail" {
			fails++
		}
		checks = append(checks, doctorCheck{Level: level, Message: msg})
		if !*asJSON {
			fmt.Fprintf(a.Out, "[%s] %s\n", level, msg)
		}
	}
	info := a.Scanner.Scan(ctx)
	desc := info.OS + "/" + info.Arch
	if info.Distro != "" {
		desc += " (" + info.Distro + " " + info.DistroVersion + ")"
	}
	if info.WSL {
		desc += " running under WSL"
	}
	report("ok", "system: "+desc)

	if len(info.Managers) == 0 {
		report("fail", "no supported package manager found (apt, dnf, pacman, zypper, apk, brew, winget, choco, scoop)")
	} else {
		report("ok", "package managers: "+strings.Join(info.Managers, ", "))
	}
	if info.OS != "windows" {
		switch {
		case info.IsRoot:
			report("ok", "running as root (no sudo needed)")
		case info.HasSudo:
			report("ok", "sudo is available for system package managers")
		default:
			report("warn", "not root and sudo not found: apt/dnf/pacman/zypper/apk installs will not work")
		}
	}
	if info.WSL {
		report("ok", "WSL detected: tools install inside this Linux distro, not on Windows")
	}
	if info.OS == "windows" {
		if len(info.WSLDistros) == 0 {
			report("warn", "WSL: no distro installed (install one with: wsl.exe --install -d Ubuntu) - ia install --in wsl is not available until then")
		} else {
			report("ok", fmt.Sprintf("WSL: distro(s) %s; inside WSL found package managers: %s", strings.Join(info.WSLDistros, ", "), orNone(info.WSLManagers)))
		}
	}
	if info.DockerAvailable {
		if info.DockerRunning {
			report("ok", fmt.Sprintf("Docker: engine is running (version %s) - ia install --in docker can use it", info.DockerVersion))
		} else {
			report("warn", "Docker: program is installed but the engine is not running - start Docker Desktop for ia install --in docker")
		}
	} else if info.OS == "windows" {
		report("warn", "Docker: program not found on this machine - ia install --in docker needs Docker Desktop or a Docker engine")
	}

	if err := os.MkdirAll(a.Home, 0o700); err != nil {
		report("fail", fmt.Sprintf("cannot create ia home %s: %v", a.Home, err))
	} else if f, err := os.CreateTemp(a.Home, ".doctor-*"); err != nil {
		report("fail", fmt.Sprintf("ia home %s is not writable: %v", a.Home, err))
	} else {
		f.Close()
		os.Remove(f.Name())
		report("ok", "ia home is writable: "+a.Home)
	}

	if reg, err := a.registry(nil); err != nil {
		report("fail", "presets: "+err.Error())
	} else {
		report("ok", fmt.Sprintf("presets: %d loaded (user presets go in %s)", len(reg.All()), filepath.Join(a.Home, "presets")))
	}
	if _, err := a.store().List(); err != nil {
		report("fail", "state: "+err.Error())
	} else {
		report("ok", "state file is readable")
	}
	for _, p := range pathProblems() {
		report("warn", "path: "+p)
	}

	if *asJSON {
		out := doctorReport{
			OS:              info.OS,
			Arch:            info.Arch,
			Distro:          info.Distro,
			DistroVersion:   info.DistroVersion,
			WSL:             info.WSL,
			WSLDistros:      info.WSLDistros,
			WSLManagers:     info.WSLManagers,
			DockerAvailable: info.DockerAvailable,
			DockerRunning:   info.DockerRunning,
			DockerVersion:   info.DockerVersion,
			Managers:        info.Managers,
			Checks:          checks,
			OK:              fails == 0,
		}
		enc := json.NewEncoder(a.Out)
		enc.SetIndent("", "  ")
		if err := enc.Encode(out); err != nil {
			return err
		}
		if fails > 0 {
			return exitCode(1)
		}
		return nil
	}
	if fails > 0 {
		return exitCode(1)
	}
	return nil
}
