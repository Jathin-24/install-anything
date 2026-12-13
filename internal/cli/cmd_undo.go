package cli

import (
	"context"
	"fmt"

	"github.com/Jathin-24/install-anything/internal/executor"
	"github.com/Jathin-24/install-anything/internal/pkgmgr"
)

const usageUndo = "ia undo [--yes] [--dry-run] [--in host|wsl|docker]"

func init() {
	register("undo", "Remove the last tool ia installed (ia undo)", cmdUndo)
}

// cmdUndo pops the newest entry from the install history and uninstalls
// that one tool in that one place. It never touches other places or
// other tools, so a wrong undo is easy to undo with ia install again.
func cmdUndo(ctx context.Context, a *App, args []string) error {
	fs := newFlagSet("undo")
	var f opFlags
	f.bind(fs)
	pos, err := parse(fs, args, usageUndo)
	if err != nil {
		return err
	}
	if len(pos) != 0 {
		return usagef("usage: %s", usageUndo)
	}
	f.finalize()
	if !f.dry {
		release, err := a.acquireLock()
		if err != nil {
			return err
		}
		defer release()
	}
	hist := a.store().ReadHistory()
	if len(hist) == 0 {
		fmt.Fprintln(a.Out, "Nothing to undo. ia has no record of a recent install.")
		return nil
	}
	last := hist[len(hist)-1]
	env := f.in
	if env == "" {
		env = last.Env
	}
	if env == "host" {
		env = ""
	}
	reg, err := a.registry(f.files)
	if err != nil {
		return err
	}
	p, err := a.lookup(reg, last.Name)
	if err != nil {
		return err
	}
	info := a.Scanner.Scan(ctx)
	if err := a.applyDistroToInfo(ctx, &info, &f); err != nil {
		return err
	}
	fmt.Fprintf(a.Out, "Undo: remove %s (last installed via %s)%s\n", p.Name, last.Manager, envSuffix(env))
	currentRefresh = f.refresh
	defer func() { currentRefresh = false }()
	outcome, plan, err := a.runOpForEnv(ctx, pkgmgr.Uninstall, p, "", last.Manager, env, &f, info)
	if err != nil {
		_ = plan
		return err
	}
	switch outcome {
	case executor.OutcomeDone:
		st := a.store()
		if _, ok := st.PopHistory(); !ok {
			fmt.Fprintf(a.Err, "warning: history changed while undo ran; run `ia list` to check.\n")
		}
		if err := st.Remove(p.Name, undoEnvKey(env)); err != nil {
			fmt.Fprintf(a.Err, "warning: could not update the state file: %v\n", err)
		}
		fmt.Fprintf(a.Out, "\n[ok] %s removed. Run `ia install %s` to bring it back.\n", p.Name, p.Name)
	case executor.OutcomeSkipped:
		// Already gone: still drop the history entry and the record.
		st := a.store()
		st.PopHistory()
		st.Remove(p.Name, undoEnvKey(env))
		fmt.Fprintf(a.Out, "%s was already gone. History entry and list record removed.\n", p.Name)
	case executor.OutcomeDryRun:
		fmt.Fprintf(a.Out, "Dry run: history was not changed. Run without --dry-run to undo.\n")
	case executor.OutcomeAborted:
		fmt.Fprintf(a.Out, "Undo cancelled. History was not changed.\n")
		return exitCode(1)
	}
	return nil
}

func undoEnvKey(env string) string {
	if env == "" {
		return "host"
	}
	return env
}

func envSuffix(env string) string {
	if env == "" {
		return ""
	}
	return " in " + env
}
