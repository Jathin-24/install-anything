package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/Jathin-24/install-anything/internal/executor"
	"github.com/Jathin-24/install-anything/internal/pkgmgr"
	"github.com/Jathin-24/install-anything/internal/planner"
)

// Export and import move ia's tool list between PCs.
// `ia export` writes a small JSON file with every tracked tool.
// `ia import tools.json [--dry-run]` installs every tool in that file.
// The file holds tool names only. It holds no passwords and no paths.

type portableFile struct {
	Schema   int            `json:"schema"`
	Exported string         `json:"exported_at,omitempty"`
	Tools    []portableTool `json:"tools"`
}

type portableTool struct {
	Name    string `json:"name"`
	Version string `json:"version,omitempty"`
	Env     string `json:"env,omitempty"` // host | wsl | docker
}

const usageExport = "ia export [--output <file>]"
const usageImport = "ia import <file> [--yes] [--dry-run] [--in host|wsl|docker] [--distro NAME] [--no-retry]"

func init() {
	register("export", "Save your tool list to a file (ia export)", cmdExport)
	register("import", "Install every tool from an exported file (ia import tools.json)", cmdImport)
}

func cmdExport(ctx context.Context, a *App, args []string) error {
	fs := newFlagSet("export")
	var outPath string
	fs.StringVar(&outPath, "output", "", "")
	fs.StringVar(&outPath, "o", "", "")
	if _, err := parse(fs, args, usageExport); err != nil {
		return err
	}
	entries, err := a.store().List()
	if err != nil {
		return err
	}
	doc := portableFile{Schema: 1}
	for _, e := range entries {
		env := e.Env
		if env == "" {
			env = "host"
		}
		doc.Tools = append(doc.Tools, portableTool{Name: e.Name, Version: e.Version, Env: env})
	}
	sort.Slice(doc.Tools, func(i, j int) bool { return doc.Tools[i].Name < doc.Tools[j].Name })
	data, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if outPath == "" {
		fmt.Fprint(a.Out, string(data))
		return nil
	}
	if err := os.WriteFile(outPath, data, 0o600); err != nil {
		return err
	}
	fmt.Fprintf(a.Out, "Exported %d tool(s) to %s\n", len(doc.Tools), outPath)
	fmt.Fprintf(a.Out, "On the new PC, copy this file and run: ia import %s\n", outPath)
	return nil
}

func cmdImport(ctx context.Context, a *App, args []string) error {
	fs := newFlagSet("import")
	var f opFlags
	f.bind(fs)
	pos, err := parse(fs, args, usageImport)
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		return usagef("usage: %s", usageImport)
	}
	data, err := os.ReadFile(pos[0])
	if err != nil {
		return err
	}
	var doc portableFile
	if err := json.Unmarshal(data, &doc); err != nil {
		return fmt.Errorf("import file %s is corrupt: %w", pos[0], err)
	}
	if doc.Schema != 1 {
		return fmt.Errorf("import file %s has unsupported schema %d (this ia understands 1)", pos[0], doc.Schema)
	}
	if len(doc.Tools) == 0 {
		fmt.Fprintln(a.Out, "This file has no tools. Nothing to install.")
		return nil
	}
	reg, err := a.registry(f.files)
	if err != nil {
		return err
	}
	// Validate every name first, so one bad name stops the whole import
	// before anything is installed.
	for _, t := range doc.Tools {
		name, _ := splitNameVersion(t.Name)
		if strings.HasPrefix(name, "bundle:") {
			return usagef("import file contains a bundle entry %q; bundles are not portable", t.Name)
		}
		if _, err := a.lookup(reg, name); err != nil {
			return err
		}
	}
	info := a.Scanner.Scan(ctx)
	if !f.dry {
		release, err := a.acquireLock()
		if err != nil {
			return err
		}
		defer release()
	}
	f.finalize()
	if f.in == "wsl" {
		if err := a.applyDistroToInfo(ctx, &info, &f); err != nil {
			return err
		}
	}
	fmt.Fprintf(a.Out, "Importing %d tool(s) from %s\n\n", len(doc.Tools), pos[0])
	for _, t := range doc.Tools {
		name, ver := splitNameVersion(t.Name)
		env := f.in
		if env == "" {
			env = t.Env
		}
		if env == "host" {
			env = ""
		}
		p, err := a.lookup(reg, name)
		if err != nil {
			return err
		}
		// Reuse the install path so import records state the same way.
		one := f
		one.in = env
		outcome, plan, err := a.runOpForEnv(ctx, pkgmgr.Install, p, ver, f.via, env, &one, info)
		if err != nil {
			a.printFixHint(plan, err)
			fmt.Fprintf(a.Err, "Import stopped here. Tools already done are recorded. Fix the error, then run the same import again to resume from %s.\n", p.Name)
			return err
		}
		if outcome == executor.OutcomeSkipped && !f.dry {
			d := a.detectForEnv(ctx, p, info, env)
			mgr := ""
			if plan != nil {
				mgr = plan.Manager
			}
			if mgr == "" {
				mgr = d.Manager
			}
			a.recordEnv(p, d.Version, mgr, planEnv(plan, env))
		}
		if outcome == executor.OutcomeDone {
			a.reportSuccessfulInstall(ctx)
			d := a.detectForEnv(ctx, p, info, env)
			v := d.Version
			if v == "" {
				v = ver
			}
			a.recordEnv(p, v, plan.Manager, plan.Env)
			where := "on this PC"
			if env == "wsl" {
				where = "inside WSL"
			} else if env == "docker" {
				where = fmt.Sprintf("in Docker container ia-%s", p.Name)
			}
			fmt.Fprintf(a.Out, "\n[ok] %s installed %s\n", p.Name, where)
		}
	}
	return nil
}

func planEnv(plan *planner.Plan, fallback string) string {
	if plan != nil && plan.Env != "" {
		return plan.Env
	}
	if fallback != "" {
		return fallback
	}
	return "host"
}
