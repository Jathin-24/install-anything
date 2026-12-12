package cli

import (
	"context"
	"fmt"
	"strings"
	"text/tabwriter"

	"github.com/Jathin-24/install-anything/internal/catalog"
)

const usageCatalog = "ia catalog list | ia catalog search <query>"

func init() {
	register("catalog", "Browse reviewed GitHub project recipes", cmdCatalog)
}

func cmdCatalog(_ context.Context, a *App, args []string) error {
	if len(args) == 0 {
		return usagef("usage: %s", usageCatalog)
	}
	index, err := catalog.Load()
	if err != nil {
		return err
	}
	action := args[0]
	query := ""
	switch action {
	case "list":
		if len(args) != 1 {
			return usagef("usage: %s", usageCatalog)
		}
	case "search":
		if len(args) < 2 {
			return usagef("usage: ia catalog search <query>")
		}
		query = strings.ToLower(strings.Join(args[1:], " "))
	default:
		return usagef("unknown subcommand %q\nusage: %s", action, usageCatalog)
	}
	reg, err := a.registry(nil)
	if err != nil {
		return err
	}
	tw := tabwriter.NewWriter(a.Out, 0, 4, 2, ' ', 0)
	count := 0
	for _, entry := range index.Repositories {
		p, ok := reg.GetBuiltin(entry.Preset)
		if !ok {
			return fmt.Errorf("catalog entry %s refers to missing preset %q", entry.Repo, entry.Preset)
		}
		if query != "" && !strings.Contains(strings.ToLower(entry.Repo+" "+p.Name+" "+p.Description), query) {
			continue
		}
		fmt.Fprintf(tw, "gh:%s\t%s\t%s\n", entry.Repo, p.Name, p.Description)
		count++
	}
	if err := tw.Flush(); err != nil {
		return err
	}
	if count == 0 {
		fmt.Fprintln(a.Out, "No reviewed GitHub project recipes match.")
	}
	return nil
}
