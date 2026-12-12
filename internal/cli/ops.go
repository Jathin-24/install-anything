package cli

import (
	"context"
	"fmt"
	"strings"

	"github.com/Jathin-24/install-anything/internal/catalog"
	"github.com/Jathin-24/install-anything/internal/executor"
	"github.com/Jathin-24/install-anything/internal/pkgmgr"
	"github.com/Jathin-24/install-anything/internal/planner"
	"github.com/Jathin-24/install-anything/internal/preset"
	"github.com/Jathin-24/install-anything/internal/scanner"
)

func (a *App) detect(ctx context.Context, p *preset.Preset) scanner.Detection {
	return a.Scanner.Detect(ctx, p.Detect)
}

func (a *App) lookup(reg *preset.Registry, name string) (*preset.Preset, error) {
	if strings.HasPrefix(strings.ToLower(name), "gh:") {
		index, err := catalog.Load()
		if err != nil {
			return nil, err
		}
		resolved, ok := index.Resolve(name)
		if !ok {
			return nil, fmt.Errorf("GitHub project %q is not in the reviewed catalog; run `ia catalog search` or propose it on GitHub", strings.TrimPrefix(name, "gh:"))
		}
		p, ok := reg.GetBuiltin(resolved)
		if !ok {
			return nil, fmt.Errorf("community catalog entry is invalid: preset %q is not built into this ia release", resolved)
		}
		return p, nil
	}
	p, ok := reg.Get(name)
	if !ok {
		return nil, fmt.Errorf("unknown preset %q (try: ia search %s)", name, name)
	}
	return p, nil
}

// runOp plans and executes one operation on one preset.
func (a *App) runOp(ctx context.Context, op pkgmgr.Op, p *preset.Preset, version, via string, f *opFlags, info scanner.Info) (executor.Outcome, *planner.Plan, error) {
	plan, err := planner.Build(planner.Request{Preset: p, Op: op, Version: version, Via: via}, info, a.detect(ctx, p))
	if err != nil {
		return executor.OutcomeFailed, nil, err
	}
	outcome, err := executor.Execute(ctx, plan, a.Runner, executor.Options{
		DryRun: f.dry, Yes: f.yes, In: a.In, Out: a.Out, Err: a.Err, Log: a.logger(), Advisor: a.Advisor,
	})
	return outcome, plan, err
}
