package cli

import (
	"context"
	"fmt"
	"runtime"
	"strings"

	"github.com/Jathin-24/install-anything/internal/version"
)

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
