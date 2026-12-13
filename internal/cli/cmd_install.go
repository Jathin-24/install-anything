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

const usageInstall = "ia install <preset>[@version]... [--yes] [--dry-run] [--via <manager>] [--preset-file <file>]"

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
	reg, err := a.registry(f.files)
	if err != nil {
		return err
	}
	info := a.Scanner.Scan(ctx)
	for _, arg := range pos {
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
			return err
		}
		if outcome == executor.OutcomeSkipped {
			// The tool is already on the machine and the user asked to install
			// it: take it under ia's management, so that `ia list`,
			// `ia upgrade` and `ia uninstall` work on it. A dry run changes
			// nothing, so it never writes state.
			if !f.dry {
				a.record(p, a.detect(ctx, p).Version, plan.Manager)
			}
			continue
		}
		if outcome != executor.OutcomeDone {
			continue
		}
		a.reportSuccessfulInstall(ctx)
		det := a.detect(ctx, p)
		if det.Installed {
			fmt.Fprintf(a.Out, "\n[ok] %s %s installed\n", p.Name, det.Version)
		} else {
			fmt.Fprintf(a.Out, "\n[ok] %s installed, but it is not on PATH yet - open a new terminal and run it again\n", p.Name)
		}
		v := det.Version
		if v == "" {
			v = ver
		}
		a.record(p, v, plan.Manager)
	}
	return nil
}

// record adds a tool to the state file. A failed write only warns: the tool is
// installed either way.
func (a *App) record(p *preset.Preset, version, manager string) {
	if err := a.store().Record(state.Entry{Name: p.Name, Version: version, Manager: manager}); err != nil {
		fmt.Fprintf(a.Err, "warning: could not record %s in the state file: %v\n", p.Name, err)
	}
}
