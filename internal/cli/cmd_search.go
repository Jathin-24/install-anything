package cli

import (
	"context"
	"fmt"
	"strings"
	"text/tabwriter"
)

func init() {
	register("search", "Search presets (ia search editor)", cmdSearch)
	register("info", "Show details about a preset (ia info node)", cmdInfo)
}

func cmdSearch(_ context.Context, a *App, args []string) error {
	fs := newFlagSet("search")
	var files stringList
	fs.Var(&files, "preset-file", "")
	pos, err := parse(fs, args, "ia search [query]")
	if err != nil {
		return err
	}
	reg, err := a.registry(files)
	if err != nil {
		return err
	}
	found := reg.Search(strings.Join(pos, " "))
	if len(found) == 0 {
		fmt.Fprintln(a.Out, "No presets match.")
		return nil
	}
	tw := tabwriter.NewWriter(a.Out, 0, 4, 2, ' ', 0)
	for _, p := range found {
		fmt.Fprintf(tw, "%s\t%s\n", p.Name, p.Description)
	}
	return tw.Flush()
}

func cmdInfo(_ context.Context, a *App, args []string) error {
	fs := newFlagSet("info")
	var files stringList
	fs.Var(&files, "preset-file", "")
	pos, err := parse(fs, args, "ia info <preset>")
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		return usagef("usage: ia info <preset>")
	}
	reg, err := a.registry(files)
	if err != nil {
		return err
	}
	name, _ := splitNameVersion(pos[0])
	p, err := a.lookup(reg, name)
	if err != nil {
		return err
	}
	fmt.Fprintf(a.Out, "%s - %s\n", p.Name, p.Description)
	if p.Homepage != "" {
		fmt.Fprintf(a.Out, "Homepage: %s\n", p.Homepage)
	}
	if len(p.Tags) > 0 {
		fmt.Fprintf(a.Out, "Tags:     %s\n", strings.Join(p.Tags, ", "))
	}
	fmt.Fprintln(a.Out, "Installs via:")
	for _, m := range p.Methods {
		extra := ""
		if m.Cask {
			extra = " (cask)"
		}
		if len(m.OS) > 0 {
			extra += " [" + strings.Join(m.OS, ",") + " only]"
		}
		fmt.Fprintf(a.Out, "  %-7s %s%s\n", m.Manager, strings.Join(m.Packages, " "), extra)
	}
	return nil
}
