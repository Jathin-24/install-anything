package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"text/tabwriter"
)

func init() {
	register("list", "Show tools installed by ia (--scan checks every preset)", cmdList)
}

func cmdList(ctx context.Context, a *App, args []string) error {
	fs := newFlagSet("list")
	var asJSON, scan bool
	fs.BoolVar(&asJSON, "json", false, "")
	fs.BoolVar(&scan, "scan", false, "")
	if _, err := parse(fs, args, "ia list [--json] [--scan]"); err != nil {
		return err
	}
	if scan {
		return listScan(ctx, a, asJSON)
	}
	entries, err := a.store().List()
	if err != nil {
		return err
	}
	if asJSON {
		return writeJSON(a, entries)
	}
	if len(entries) == 0 {
		fmt.Fprintln(a.Out, "No tools installed by ia yet. Try: ia search   or   ia install git")
		return nil
	}
	tw := tabwriter.NewWriter(a.Out, 0, 4, 2, ' ', 0)
	fmt.Fprintln(tw, "NAME\tVERSION\tMANAGER\tINSTALLED")
	for _, e := range entries {
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", e.Name, e.Version, e.Manager, e.InstalledAt.Format("2006-01-02"))
	}
	return tw.Flush()
}

func listScan(ctx context.Context, a *App, asJSON bool) error {
	reg, err := a.registry(nil)
	if err != nil {
		return err
	}
	type row struct {
		Name      string `json:"name"`
		Installed bool   `json:"installed"`
		Version   string `json:"version,omitempty"`
	}
	var rows []row
	for _, p := range reg.All() {
		d := a.detect(ctx, p)
		rows = append(rows, row{p.Name, d.Installed, d.Version})
	}
	if asJSON {
		return writeJSON(a, rows)
	}
	tw := tabwriter.NewWriter(a.Out, 0, 4, 2, ' ', 0)
	fmt.Fprintln(tw, "NAME\tSTATUS\tVERSION")
	for _, r := range rows {
		status := "-"
		if r.Installed {
			status = "installed"
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\n", r.Name, status, r.Version)
	}
	return tw.Flush()
}

func writeJSON(a *App, v any) error {
	enc := json.NewEncoder(a.Out)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}
