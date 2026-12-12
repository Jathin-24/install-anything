package cli

import (
	"context"
	"fmt"
	"strings"
)

func init() {
	register("scan", "Show what ia detects about this machine", cmdScan)
}

func cmdScan(ctx context.Context, a *App, args []string) error {
	fs := newFlagSet("scan")
	var asJSON bool
	fs.BoolVar(&asJSON, "json", false, "")
	if _, err := parse(fs, args, "ia scan [--json]"); err != nil {
		return err
	}
	info := a.Scanner.Scan(ctx)
	if asJSON {
		return writeJSON(a, info)
	}
	fmt.Fprintf(a.Out, "OS:               %s/%s\n", info.OS, info.Arch)
	if info.Distro != "" {
		fmt.Fprintf(a.Out, "Distro:           %s %s\n", info.Distro, info.DistroVersion)
	}
	fmt.Fprintf(a.Out, "WSL:              %v\n", info.WSL)
	fmt.Fprintf(a.Out, "Root:             %v   sudo: %v\n", info.IsRoot, info.HasSudo)
	managers := "none found"
	if len(info.Managers) > 0 {
		managers = strings.Join(info.Managers, ", ")
	}
	fmt.Fprintf(a.Out, "Package managers: %s\n", managers)
	return nil
}
