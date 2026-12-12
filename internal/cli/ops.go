package cli

import (
	"context"
	"fmt"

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
