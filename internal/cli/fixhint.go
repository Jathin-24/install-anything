package cli

import (
	"errors"
	"fmt"
	"strings"

	"github.com/Jathin-24/install-anything/internal/executor"
	"github.com/Jathin-24/install-anything/internal/planner"
)

// fixHint returns a short, exact next step for a failed plan or error.
// It never runs anything; it only tells the user what to do next.
func fixHint(plan *planner.Plan, err error) string {
	if err == nil {
		return ""
	}
	var se *executor.StepError
	if errors.As(err, &se) {
		out := strings.ToLower(se.Output)
		step := se.Step.String()
		switch {
		case strings.Contains(out, "no such host") || strings.Contains(out, "network is unreachable") || strings.Contains(out, "temporary failure in name resolution"):
			return "Fix hint: no internet or the network name lookup failed. Check your internet, then run the same command again. If you use a proxy, set HTTPS_PROXY and try again."
		case strings.Contains(out, "proxy") && (strings.Contains(out, "407") || strings.Contains(out, "connect") || strings.Contains(out, "tunnel")):
			return "Fix hint: your proxy blocked the download. Check HTTPS_PROXY, or try without the proxy, then run the same command again."
		case strings.Contains(out, "i/o timeout") || strings.Contains(out, "tls handshake") || strings.Contains(out, "connection reset"):
			return "Fix hint: the download was cut off or timed out. Check your internet, then run the same command again. ia retries network failures once."
		case strings.Contains(out, "0x80072f8f") || strings.Contains(out, "ssl") || strings.Contains(out, "certificate"):
			return "Fix hint: this looks like a network or certificate problem. Check your internet connection, then run the same command again."
		case strings.Contains(out, "access is denied") || strings.Contains(out, "requires elevation") || strings.Contains(out, "administrator"):
			return "Fix hint: Windows blocked the install. Close this terminal, open it with \"Run as administrator\", then run the same command again."
		case strings.Contains(out, "another instance") || strings.Contains(out, "already running"):
			return "Fix hint: another install is running. Wait for it to finish, then run the same command again."
		case strings.Contains(out, "no installed package found") || strings.Contains(out, "no installed package"):
			return "Fix hint: " + plan.Manager + " does not list this package as installed, so something else put it on this machine. Run `ia status` to see where it came from, then remove it with that tool. `ia status --adopt` tracks it in ia again."
		case strings.Contains(out, "no matching package") || strings.Contains(out, "no package found") || strings.Contains(out, "package not found"):
			return "Fix hint: the package source has no match. Run `ia doctor`, then try `ia install " + plan.Preset + " --via scoop` (or another manager from `ia info " + plan.Preset + "`)."
		case strings.Contains(out, "e: dpkg was interrupted") || strings.Contains(out, "dpkg --configure"):
			return "Fix hint: the package tool was stopped mid-way. Run `sudo dpkg --configure -a`, then run the same command again."
		case strings.Contains(out, "lock timeout") || strings.Contains(out, "/var/lib/dpkg/lock"):
			return "Fix hint: the package tool is busy. Wait a few seconds, then run the same command again."
		case strings.Contains(out, "no space left") || strings.Contains(out, "insufficient free"):
			return "Fix hint: not enough free disk space. Free some space, then run the same command again."
		case strings.Contains(out, "404") && strings.Contains(out, "http"):
			return "Fix hint: a download link is not working (404). Check your internet, then run `ia doctor` and try the same command again."
		case strings.Contains(step, "wsl.exe"):
			return "Fix hint: WSL cannot run. Install Ubuntu with `wsl.exe --install -d Ubuntu`, open Ubuntu once, then run the same command again."
		case strings.Contains(step, "docker"):
			return "Fix hint: Docker cannot run. Start Docker Desktop, wait until the whale icon is ready, then run the same command again."
		default:
			return fmt.Sprintf("Fix hint: step %d failed (%s). Read the error above, then run `ia doctor`. To try once more, run the same command again.", se.Index, step)
		}
	}
	msg := err.Error()
	switch {
	case strings.Contains(msg, "another ia") || strings.Contains(msg, "lock") && strings.Contains(msg, "ia"):
		return "Fix hint: another ia is still running. Wait for it to finish, then run the same command again. If no ia is running, remove the lock file shown in the error and try again."
	case strings.Contains(msg, "state file is corrupt"):
		return "Fix hint: your ia list file is damaged. Run `ia doctor --fix-state` to save a copy and start clean, then run `ia status --adopt` to track tools again."
	case strings.Contains(msg, "no WSL distro"):
		return "Fix hint: install Ubuntu with `wsl.exe --install -d Ubuntu`, open Ubuntu once to finish setup, then run the same command again."
	case strings.Contains(msg, "Docker is installed but not running") || strings.Contains(msg, "Docker Desktop"):
		return "Fix hint: start Docker Desktop, wait until the whale icon is ready, then run the same command again."
	case strings.Contains(msg, "preset supports: npm"):
		return "Fix hint: npm was not found on this machine. Install Node.js first with `ia install node`, then run the same command again."
	case strings.Contains(msg, "no supported package manager"):
		return "Fix hint: install a package manager first (for example winget, or run `ia setup`), then run the same command again."
	case strings.Contains(msg, "unknown preset"):
		return "Fix hint: run `ia search` to find the correct name, then run the same command again."
	default:
		return ""
	}
}

// printFixHint prints the fix hint for an error to the error writer, if one applies.
func (a *App) printFixHint(plan *planner.Plan, err error) {
	if h := fixHint(plan, err); h != "" {
		fmt.Fprintln(a.Err, h)
	}
}
