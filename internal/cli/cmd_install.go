package cli

import (
	"context"
	"fmt"
	"strings"

	"github.com/Jathin-24/install-anything/internal/executor"
	"github.com/Jathin-24/install-anything/internal/pkgmgr"
	"github.com/Jathin-24/install-anything/internal/preset"
	"github.com/Jathin-24/install-anything/internal/state"
)

const usageInstall = "ia install <preset>[@version]... [--yes] [--dry-run] [--via <manager>] [--in host|wsl|docker] [--distro NAME] [--refresh] [--no-retry] [--preset-file <file>]"

func init() {
	register("install", "Install one or more tools (ia install git node@20)", cmdInstall)
}

func cmdInstall(ctx context.Context, a *App, args []string) error {
	fs := newFlagSet("install")
	var f opFlags
	f.bind(fs)
	pos, err := parse(fs, args, usageInstall)
	if err != nil {
		return err
	}
	if len(pos) == 0 {
		return usagef("usage: %s", usageInstall)
	}
	pos, err = expandBundleArgs(a, "install", pos)
	if err != nil {
		return err
	}
	reg, err := a.registry(f.files)
	if err != nil {
		return err
	}
	// One job at a time for real installs; a dry run never locks.
	if !f.dry {
		release, err := a.acquireLock()
		if err != nil {
			return err
		}
		defer release()
	}
	f.finalize()
	currentRefresh = f.refresh
	if f.in == "wsl" {
		if d := strings.TrimSpace(f.distroName()); d != "" {
			// validated below after Scan
			_ = d
		}
	}
	info := a.Scanner.Scan(ctx)
	if f.in == "wsl" {
		if err := a.applyDistroToInfo(ctx, &info, &f); err != nil {
			return err
		}
	}
	// Resume: tools before a failure are already recorded (done ones stay
	// done), so re-running the same command skips them fast instead of
	// starting from zero. We tell the user that plainly.
	defer func() { currentRefresh = false }()
	for i, arg := range pos {
		if i > 0 {
			fmt.Fprintf(a.Out, "\n--- %d/%d ---\n", i+1, len(pos))
		}

		name, ver := splitNameVersion(arg)
		if strings.HasPrefix(name, "gh:") && ver != "" {
			return usagef("version pins for GitHub project aliases are not supported yet; install the mapped preset with its supported package-manager version")
		}
		p, err := a.lookup(reg, name)
		if err != nil {
			return err
		}
		outcome, plan, err := a.runOp(ctx, pkgmgr.Install, p, ver, f.via, &f, info)
		if err != nil {
			// Resume: tools before this one are already recorded, so running
			// the same command again skips them fast. Say that plainly.
			fmt.Fprintf(a.Err, "Stopped at %s. Tools already done stay done. Fix the error above, then run this again to resume: ia install %s\n", p.Name, strings.Join(pos, " "))
			return err
		}
		if outcome == executor.OutcomeSkipped {
			// The tool is already on the machine and the user asked to install
			// it: take it under ia's management, so that `ia list`,
			// `ia upgrade` and `ia uninstall` work on it. A dry run changes
			// nothing, so it never writes state.
			if !f.dry {
				d := a.detectForEnv(ctx, p, info, f.in)
				if d.ProbeFailed && !d.OnPath && f.in == "" {
					fmt.Fprintf(a.Out, "%s: a version of %s is on PATH but its version command fails (via %s, package %s); open a new terminal or repair it with `%s --help`\n", p.Name, p.Name, d.Manager, d.Package, p.Name)
				} else if !d.OnPath && d.Installed && f.in == "" {
					fmt.Fprintf(a.Out, "%s: %s reports it installed (%s), but it is not on PATH in this terminal yet - open a new terminal to use it\n", p.Name, d.Manager, d.Package)
				}
				mgr := plan.Manager
				if mgr == "" {
					mgr = d.Manager
				}
				a.recordEnv(p, d.Version, mgr, plan.Env)
			}
			continue
		}
		if outcome != executor.OutcomeDone {
			continue
		}
		a.reportSuccessfulInstall(ctx)
		det := a.detectForEnv(ctx, p, info, f.in)
		switch {
		case f.in == "wsl":
			if det.Installed {
				fmt.Fprintf(a.Out, "\n[ok] %s %s installed inside WSL\n", p.Name, det.Version)
			} else {
				fmt.Fprintf(a.Out, "\n[ok] %s installed inside WSL, but ia cannot see it yet - run `wsl.exe --exec %s --version`\n", p.Name, p.Name)
			}
		case f.in == "docker":
			if det.Installed {
				fmt.Fprintf(a.Out, "\n[ok] %s %s installed in Docker container ia-%s\n", p.Name, det.Version, p.Name)
			} else if det.Container {
				fmt.Fprintf(a.Out, "\n[ok] %s container ia-%s is ready, but the tool version command fails inside it - run `docker exec ia-%s %s --version`\n", p.Name, p.Name, p.Name, p.Name)
			} else {
				fmt.Fprintf(a.Out, "\n[ok] %s installed, but ia cannot see it in Docker yet - run `docker exec ia-%s %s --version`\n", p.Name, p.Name, p.Name)
			}
		case det.ProbeFailed && !det.OnPath:
			fmt.Fprintf(a.Out, "\n[ok] %s installed via %s (%s), but its version command fails in this terminal - open a new terminal and run `%s --version`\n", p.Name, plan.Manager, det.Package, p.Name)
		case det.OnPath:
			fmt.Fprintf(a.Out, "\n[ok] %s %s installed\n", p.Name, det.Version)
		case det.Installed:
			fmt.Fprintf(a.Out, "\n[ok] %s installed via %s (%s), but it is not on PATH yet - open a new terminal and run `%s --version`\n", p.Name, plan.Manager, det.Package, p.Name)
		default:
			fmt.Fprintf(a.Out, "\n[ok] %s installed, but ia cannot see it yet - open a new terminal and run it again\n", p.Name)
		}
		v := det.Version
		if v == "" {
			v = ver
		}
		a.recordEnv(p, v, plan.Manager, plan.Env)
	}
	return nil
}

// record adds a tool to the state file. A failed write only warns: the tool is
// installed either way.
func (a *App) record(p *preset.Preset, version, manager string) {
	a.recordEnv(p, version, manager, "")
}

func (a *App) recordEnv(p *preset.Preset, version, manager, env string) {
	if err := a.store().Record(state.Entry{Name: p.Name, Version: version, Manager: manager, Env: env}); err != nil {
		fmt.Fprintf(a.Err, "warning: could not record %s in the state file: %v\n", p.Name, err)
		return
	}
	// History powers `ia undo`. A failure here only warns; the tool
	// is installed either way.
	if err := a.store().AppendHistory(state.HistoryEntry{Name: p.Name, Version: version, Manager: manager, Env: env}); err != nil {
		fmt.Fprintf(a.Err, "warning: could not save undo history for %s: %v\n", p.Name, err)
	}
}
