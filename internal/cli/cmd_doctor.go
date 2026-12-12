package cli

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func init() {
	register("doctor", "Check this machine and ia's own health", cmdDoctor)
}

func cmdDoctor(ctx context.Context, a *App, args []string) error {
	if _, err := parse(newFlagSet("doctor"), args, "ia doctor"); err != nil {
		return err
	}
	fails := 0
	report := func(level, msg string) {
		if level == "fail" {
			fails++
		}
		fmt.Fprintf(a.Out, "[%s] %s\n", level, msg)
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
	if fails > 0 {
		return exitCode(1)
	}
	return nil
}
