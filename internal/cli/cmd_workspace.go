package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/Jathin-24/install-anything/internal/workspace"
)

const usageWorkspace = "ia workspace init <name> [--output file] | validate <file> | install <file> [--yes] [--dry-run]"

func init() {
	register("workspace", "Create, validate, and install project workspaces", cmdWorkspace)
}

func cmdWorkspace(ctx context.Context, a *App, args []string) error {
	if len(args) == 0 {
		return usagef("usage: %s", usageWorkspace)
	}
	switch args[0] {
	case "init", "new":
		fs := newFlagSet("workspace init")
		output := fs.String("output", "ia.workspace.json", "")
		pos, err := parse(fs, args[1:], "ia workspace init <name> [--output file]")
		if err != nil {
			return err
		}
		if len(pos) != 1 {
			return usagef("usage: ia workspace init <name> [--output file]")
		}
		if _, err := os.Stat(*output); err == nil {
			return fmt.Errorf("refusing to overwrite %s", *output)
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}
		w := &workspace.Workspace{Schema: workspace.SchemaVersion, Name: strings.ToLower(pos[0]), Tools: []workspace.Tool{}}
		if err := workspace.Save(*output, w); err != nil {
			return err
		}
		fmt.Fprintf(a.Out, "Created %s. Add tools, then run `ia workspace validate %s`.\n", *output, *output)
		return nil

	case "validate", "install":
		action := args[0]
		fs := newFlagSet("workspace " + action)
		var f opFlags
		f.bind(fs)
		usage := "ia workspace validate <file>"
		if action == "install" {
			usage = "ia workspace install <file> [--yes] [--dry-run]"
		}
		pos, err := parse(fs, args[1:], usage)
		if err != nil {
			return err
		}
		if len(pos) != 1 {
			return usagef("usage: %s", usage)
		}
		w, err := workspace.Load(pos[0])
		if err != nil {
			return err
		}
		reg, err := a.registry(f.files)
		if err != nil {
			return err
		}
		for _, tool := range w.Tools {
			if _, err := a.lookup(reg, tool.Name); err != nil {
				return fmt.Errorf("workspace %s: %w", w.Name, err)
			}
		}
		if action == "validate" {
			fmt.Fprintf(a.Out, "[ok] workspace %s (%d tools)\n", w.Name, len(w.Tools))
			return nil
		}
		if len(w.Tools) == 0 {
			return fmt.Errorf("workspace %s has no tools to install", w.Name)
		}
		installArgs := make([]string, 0, len(w.Tools)+2)
		for _, tool := range w.Tools {
			name := tool.Name
			if tool.Version != "" {
				name += "@" + tool.Version
			}
			installArgs = append(installArgs, name)
		}
		if f.yes {
			installArgs = append(installArgs, "--yes")
		}
		if f.dry {
			installArgs = append(installArgs, "--dry-run")
		}
		if f.via != "" {
			installArgs = append(installArgs, "--via", f.via)
		}
		if len(f.files) > 0 {
			for _, file := range f.files {
				installArgs = append(installArgs, "--preset-file", file)
			}
		}
		return cmdInstall(ctx, a, installArgs)

	default:
		return usagef("unknown subcommand %q\nusage: %s", args[0], usageWorkspace)
	}
}
