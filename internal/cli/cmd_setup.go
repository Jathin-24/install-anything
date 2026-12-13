package cli

import (
	"context"
	"fmt"
	"runtime"
	"strings"

	"github.com/Jathin-24/install-anything/internal/scanner"
	"github.com/Jathin-24/install-anything/internal/version"
)

func dockerStateWord(info scanner.Info) string {
	if !info.DockerAvailable {
		return "not found"
	}
	if info.DockerRunning {
		return "running, version " + info.DockerVersion
	}
	return "found but not running"
}

func init() {
	register("setup", "Check the first-run requirements for this machine", cmdSetup)
}

const installCommandUnix = "curl -fsSL https://raw.githubusercontent.com/Jathin-24/install-anything/main/scripts/install.sh | sh"
const installCommandWindows = "irm https://raw.githubusercontent.com/Jathin-24/install-anything/main/scripts/install.ps1 | iex"

// cmdSetup is the small first-run check: it says what this machine needs before
// any tool can be installed, and what to run next. It changes nothing.
func cmdSetup(ctx context.Context, a *App, args []string) error {
	fs := newFlagSet("setup")
	if _, err := parse(fs, args, "ia setup"); err != nil {
		return err
	}
	info := a.Scanner.Scan(ctx)
	fails := 0
	line := func(level, format string, values ...any) {
		if level == "fail" {
			fails++
		}
		fmt.Fprintf(a.Out, "[%s] %s\n", level, fmt.Sprintf(format, values...))
	}

	line("ok", "ia %s on %s/%s", version.Version, info.OS, info.Arch)
	if info.WSL {
		line("info", "WSL detected: tools install inside this Linux distribution")
	}

	if len(info.Managers) == 0 {
		switch info.OS {
		case "windows":
			line("fail", "no package manager found. Install winget (App Installer) or Scoop, then run ia setup again")
		case "darwin":
			line("fail", "Homebrew is missing. Install it from https://brew.sh, then run ia setup again")
		default:
			line("fail", "no package manager found. Install apt, dnf, pacman, zypper or apk on this system")
		}
	} else {
		line("ok", "package managers: %s", strings.Join(info.Managers, ", "))
	}

	if info.OS != "windows" {
		switch {
		case info.IsRoot:
			line("ok", "running as root, so no password prompt is needed")
		case info.HasSudo:
			line("ok", "sudo is ready for system installs")
		default:
			line("warn", "sudo was not found. System package installs will need another way to gain admin rights")
		}
	} else if info.HasSudo {
		line("info", "Chocolatey installs need an Administrator terminal")
	}

	if reg, err := a.registry(nil); err != nil {
		line("fail", "presets could not be loaded: %v", err)
	} else {
		line("ok", "%d presets ready", len(reg.All()))
	}

	fmt.Fprintf(a.Out, "\nNext steps:\n")
	fmt.Fprintf(a.Out, "  ia search <word>              find a reviewed tool\n")
	fmt.Fprintf(a.Out, "  ia info git                   see the plan for each platform\n")
	fmt.Fprintf(a.Out, "  ia install git --dry-run      show the commands without running them\n")
	fmt.Fprintf(a.Out, "  ia install git                install after you approve the plan\n")
	fmt.Fprintf(a.Out, "  ia undo                       remove the last tool ia installed\n")
	fmt.Fprintf(a.Out, "\nWhat the package managers are:\n")
	fmt.Fprintf(a.Out, "  winget / choco / scoop        Windows app installers (ia picks one that works)\n")
	fmt.Fprintf(a.Out, "  apt / dnf / pacman / zypper / apk  Linux app installers (one is built into your system)\n")
	fmt.Fprintf(a.Out, "  brew                          macOS app installer (install it from https://brew.sh if missing)\n")
	if info.OS == "windows" {
		fmt.Fprintf(a.Out, "\nOptional extras:\n")
		fmt.Fprintf(a.Out, "  WSL (Linux inside Windows): %s\n", orNone(info.WSLDistros))
		fmt.Fprintf(a.Out, "  Docker: %s (ia install --in docker needs the engine running)\n", dockerStateWord(info))
		fmt.Fprintf(a.Out, "  If ia is not found in a new terminal, run: ia doctor --fix-path\n")
	}
	if _, err := a.store().List(); err != nil {
		fmt.Fprintf(a.Out, "\nThe state file cannot be read yet: %v\n", err)
	}
	fmt.Fprintf(a.Out, "\nNo changes were made by ia setup.\n")

	if fails > 0 {
		if runtime.GOOS == "windows" {
			fmt.Fprintf(a.Out, "\nNeed Windows? Reinstall with:\n  %s\n", installCommandWindows)
		} else {
			fmt.Fprintf(a.Out, "\nNeed ia again? Install with:\n  %s\n", installCommandUnix)
		}
		return exitCode(1)
	}
	return nil
}
