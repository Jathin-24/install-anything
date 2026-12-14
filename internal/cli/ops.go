package cli

import (
	"context"
	"errors"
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

// detectFull probes PATH first, then asks the package managers that have an
// installed copy. info must come from one Scan call so the manager list and
// the probe agree. The two facts are merged, never overwritten: a broken
// binary on PATH stays visible (with no fake version), and a working probe
// keeps its own tool version even when a manager also lists the package.
func (a *App) detectFull(ctx context.Context, p *preset.Preset, info scanner.Info) scanner.Detection {
	return a.detectForEnv(ctx, p, info, "")
}

func (a *App) detectForEnv(ctx context.Context, p *preset.Preset, info scanner.Info, env string) scanner.Detection {
	if env == "wsl" {
		return a.Scanner.WSLDetect(ctx, info, p.Detect)
	}
	if env == "docker" {
		return a.Scanner.DockerDetect(ctx, info, p.Name, p.Detect)
	}
	d := a.Scanner.Detect(ctx, p.Detect)
	m := a.Scanner.ManagerDetection(ctx, info, p.Methods)
	if m.Installed {
		d.Installed = true
		d.Manager = m.Manager
		d.Package = m.Package
		d.ManagerVersion = m.ManagerVersion
		if !d.OnPath {
			d.Via = m.Via
		}
	}
	if d.Env == "" {
		d.Env = "host"
	}
	return d
}

// managerFor returns the first manager in the preset's methods that reports
// the tool's package as installed, or "" when none does.
func managerFor(p *preset.Preset, info scanner.Info) string {
	for _, m := range p.Methods {
		if !containsStr(info.Managers, m.Manager) {
			continue
		}
		for _, pkg := range m.Packages {
			if _, ok := info.ManagerInstalled[strings.ToLower(m.Manager)+":"+strings.ToLower(pkg)]; ok {
				return m.Manager
			}
		}
	}
	return ""
}

func containsStr(list []string, v string) bool {
	for _, s := range list {
		if s == v {
			return true
		}
	}
	return false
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

// planForEnv builds a plan for one preset in one environment.
func (a *App) planForEnv(ctx context.Context, op pkgmgr.Op, p *preset.Preset, version, via, env string, refresh bool, info scanner.Info) (*planner.Plan, error) {
	return planner.Build(planner.Request{Preset: p, Op: op, Version: version, Via: via, Env: env, Refresh: refresh}, info, a.detectForEnv(ctx, p, info, env))
}

// runOpForEnv plans and executes one operation on one preset in one environment.
func (a *App) runOpForEnv(ctx context.Context, op pkgmgr.Op, p *preset.Preset, version, via, env string, f *opFlags, info scanner.Info) (executor.Outcome, *planner.Plan, error) {
	plan, err := a.planForEnv(ctx, op, p, version, via, env, f.refresh, info)
	if err != nil {
		return executor.OutcomeFailed, nil, err
	}
	f.finalize()
	outcome, err := executor.Execute(ctx, plan, a.Runner, executor.Options{DryRun: f.dry, Yes: f.yes, In: a.In, Out: a.Out, Err: a.Err, Log: a.logger(), Advisor: a.Advisor})
	if err != nil {
		// Some managers fail when there is nothing newer to install. winget
		// returns 0x8a15002b for that. It is not a failure: the tool is
		// already at the newest version, so say so and stop quietly.
		if plan.Op == pkgmgr.Upgrade && alreadyCurrent(err) {
			fmt.Fprintf(a.Out, "\n[ok] %s is already up to date (%s has no newer version).\n", plan.Preset, plan.Manager)
			return executor.OutcomeSkipped, plan, nil
		}
		// One automatic resume: a busy mirror or a dropped connection often
		// passes on a second try. Only steps that look like a network
		// problem are retried; a wrong package name stays wrong.
		if f.retry && isRetryable(plan, err) {
			fmt.Fprintf(a.Out, "That failed once. I will try one more time...\n")
			outcome2, err2 := executor.Execute(ctx, plan, a.Runner, executor.Options{DryRun: f.dry, Yes: true, In: a.In, Out: a.Out, Err: a.Err, Log: a.logger(), Advisor: a.Advisor})
			if err2 == nil {
				fmt.Fprintf(a.Out, "Second try worked.\n")
				return outcome2, plan, nil
			}
			fmt.Fprintf(a.Err, "Second try also failed.\n")
			err = err2
		}
		a.printFixHint(plan, err)
	}
	return outcome, plan, err
}

// alreadyCurrent reports whether an upgrade failed only because the tool
// is already at the newest version the package manager has.
func alreadyCurrent(err error) bool {
	var se *executor.StepError
	if !errors.As(err, &se) {
		return false
	}
	out := strings.ToLower(se.Output)
	for _, s := range []string{
		"no available upgrade found",
		"no newer package versions are available",
		"no applicable update",
		"update not applicable",
		"already the newest version",
		"already installed and up-to-date",
	} {
		if strings.Contains(out, s) {
			return true
		}
	}
	return false
}

// isRetryable reports whether a failed step looks like a network
// problem (dropped connection, timeout, busy mirror) rather than a
// real mistake such as a wrong package name.
func isRetryable(plan *planner.Plan, err error) bool {
	var se *executor.StepError
	if !errors.As(err, &se) {
		return false
	}
	out := strings.ToLower(se.Output)
	for _, bad := range []string{"lock", "temporarily unavailable", "timed out", "timeout", "connection reset", "connection refused", "temporary failure", "try again", "eof"} {
		if strings.Contains(out, bad) {
			return true
		}
	}
	return false
}

// runOp plans and executes one operation on one preset.
func (a *App) runOp(ctx context.Context, op pkgmgr.Op, p *preset.Preset, version, via string, f *opFlags, info scanner.Info) (executor.Outcome, *planner.Plan, error) {
	return a.runOpForEnv(ctx, op, p, version, via, f.in, f, info)
}
