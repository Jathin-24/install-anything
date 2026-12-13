package cli

import (
	"context"
	"fmt"
	"strings"

	"github.com/Jathin-24/install-anything/internal/executor"
	"github.com/Jathin-24/install-anything/internal/pkgmgr"
	"github.com/Jathin-24/install-anything/internal/state"
)

const usageUpgrade = "ia upgrade <preset>... | --all | --self [--check] [--force] [--yes] [--dry-run] [--in host|wsl|docker] [--distro NAME] [--no-retry]"

// selfUpgrade is set by cmd_self.go (phase 7).
var selfUpgrade func(ctx context.Context, a *App, check, force bool) error

func init() {
	register("upgrade", "Upgrade tools (ia upgrade git, ia upgrade --all, ia upgrade --self)", cmdUpgrade)
}

func cmdUpgrade(ctx context.Context, a *App, args []string) error {
	fs := newFlagSet("upgrade")
	var f opFlags
	f.bind(fs)
	var all, self, check, force bool
	fs.BoolVar(&all, "all", false, "")
	fs.BoolVar(&self, "self", false, "")
	fs.BoolVar(&check, "check", false, "")
	fs.BoolVar(&force, "force", false, "")
	pos, err := parse(fs, args, usageUpgrade)
	if err != nil {
		return err
	}
	if self {
		if all || len(pos) > 0 {
			return usagef("--self cannot be combined with other targets\nusage: %s", usageUpgrade)
		}
		if selfUpgrade == nil {
			return fmt.Errorf("self-upgrade is not available in this build")
		}
		return selfUpgrade(ctx, a, check, force)
	}
	// Real upgrades take the one-run lock; a dry run or --check never does.
	if !f.dry && !check {
		release, err := a.acquireLock()
		if err != nil {
			return err
		}
		defer release()
	}
	f.finalize()
	st := a.store()
	names := pos
	if all {
		if len(pos) > 0 {
			return usagef("--all cannot be combined with preset names\nusage: %s", usageUpgrade)
		}
		entries, err := st.List()
		if err != nil {
			return err
		}
		// One row per place, so upgrade --all touches host, WSL, Docker.
		for _, e := range entries {
			place := e.Env
			if place == "host" {
				place = ""
			}
			names = append(names, e.Name+"\x00"+place)
		}
		if len(names) == 0 {
			fmt.Fprintln(a.Out, "Nothing installed by ia yet. Try: ia install git")
			return nil
		}
	}
	if len(names) == 0 {
		return usagef("usage: %s", usageUpgrade)
	}
	reg, err := a.registry(f.files)
	if err != nil {
		return err
	}
	info := a.Scanner.Scan(ctx)
	if f.in == "wsl" {
		if err := a.applyDistroToInfo(ctx, &info, &f); err != nil {
			return err
		}
	}
	failures := 0
	for _, n := range names {
		argName, argEnv, _ := strings.Cut(n, "\x00")
		name, _ := splitNameVersion(argName)
		p, err := a.lookup(reg, name)
		if err != nil {
			return err
		}
		via := f.via
		env := f.in
		if argEnv != "" && env == "" {
			env = argEnv
		}
		// No place given: upgrade the tracked place. --all already lists
		// one row per place, so this only picks a default for one name.
		entry, known := st.Get(p.Name, env)
		if entry.Env != "" && entry.Env != "host" && env == "" {
			env = entry.Env
			entry, known = st.GetEnv(p.Name, env)
		}
		if via == "" && known && env == "" {
			via = entry.Manager
		}
		outcome, plan, err := a.runOpForEnv(ctx, pkgmgr.Upgrade, p, "", via, env, &f, info)
		if err != nil {
			if !all {
				return err
			}
			fmt.Fprintf(a.Err, "ia: %s: %v\n", p.Name, err) // keep going with the others
			failures++
			continue
		}
		if outcome == executor.OutcomeDone {
			det := a.detectForEnv(ctx, p, info, env)
			if env != "" {
				if det.Version != "" {
					fmt.Fprintf(a.Out, "\n[ok] %s upgraded to %s in %s\n", p.Name, det.Version, env)
				} else {
					fmt.Fprintf(a.Out, "\n[ok] %s upgraded in %s\n", p.Name, env)
				}
			} else if det.ProbeFailed && !det.OnPath {
				fmt.Fprintf(a.Out, "\n[ok] %s upgraded via %s, but its version command fails in this terminal - open a new terminal and run `%s --version`\n", p.Name, plan.Manager, p.Name)
			} else if det.Version != "" {
				fmt.Fprintf(a.Out, "\n[ok] %s upgraded to %s\n", p.Name, det.Version)
			} else {
				fmt.Fprintf(a.Out, "\n[ok] %s upgraded\n", p.Name)
			}
			if known {
				v := det.Version
				if v == "" {
					v = entry.Version
				}
				st.Record(state.Entry{Name: p.Name, Version: v, Manager: plan.Manager, Env: plan.Env})
			}
		}
	}
	if failures > 0 {
		return exitCode(1)
	}
	return nil
}
