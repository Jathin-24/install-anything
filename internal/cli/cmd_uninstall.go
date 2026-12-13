package cli

import (
	"context"
	"fmt"

	"github.com/Jathin-24/install-anything/internal/executor"
	"github.com/Jathin-24/install-anything/internal/pkgmgr"
)

const usageUninstall = "ia uninstall <preset>... [--yes] [--dry-run] [--via <manager>] [--in host|wsl|docker] [--distro NAME] [--no-retry]"

func init() {
	register("uninstall", "Remove tools (ia uninstall git)", cmdUninstall)
}

func cmdUninstall(ctx context.Context, a *App, args []string) error {
	fs := newFlagSet("uninstall")
	var f opFlags
	f.bind(fs)
	pos, err := parse(fs, args, usageUninstall)
	if err != nil {
		return err
	}
	if len(pos) == 0 {
		return usagef("usage: %s", usageUninstall)
	}
	reg, err := a.registry(f.files)
	if err != nil {
		return err
	}
	if !f.dry {
		release, err := a.acquireLock()
		if err != nil {
			return err
		}
		defer release()
	}
	f.finalize()
	info := a.Scanner.Scan(ctx)
	if f.in == "wsl" {
		if err := a.applyDistroToInfo(ctx, &info, &f); err != nil {
			return err
		}
	}
	st := a.store()
	for _, n := range pos {
		name, _ := splitNameVersion(n)
		p, err := a.lookup(reg, name)
		if err != nil {
			return err
		}
		via := f.via
		env := f.in
		entry, tracked := st.Get(p.Name, env)
		if entry.Env != "" && entry.Env != "host" && env == "" {
			env = entry.Env
			entry, tracked = st.GetEnv(p.Name, env)
		}
		if tracked && via == "" && env == "" {
			via = entry.Manager
		}
		outcome, _, err := a.runOpForEnv(ctx, pkgmgr.Uninstall, p, "", via, env, &f, info)
		if err != nil {
			return err
		}
		switch outcome {
		case executor.OutcomeDone:
			fmt.Fprintf(a.Out, "\n[ok] %s removed\n", p.Name)
			if err := st.Remove(p.Name, env); err != nil {
				fmt.Fprintf(a.Err, "warning: could not update the state file: %v\n", err)
			}
		case executor.OutcomeSkipped:
			of := env
			if of == "" {
				of = "host"
			}
			// Only that place record goes. Other places keep theirs.
			if err := st.Remove(p.Name, of); err != nil {
				fmt.Fprintf(a.Err, "warning: could not update the state file: %v\n", err)
			} // gone already: keep the state file honest
		}
	}
	return nil
}
