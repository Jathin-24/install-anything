package cli

import (
	"context"
	"fmt"
	"path/filepath"

	"github.com/Jathin-24/install-anything/internal/preset"
)

const usagePresets = "ia presets validate <file>... | ia presets dir"

func init() {
	register("presets", "Work with presets (validate your own, show the user preset folder)", cmdPresets)
}

func cmdPresets(_ context.Context, a *App, args []string) error {
	if len(args) == 0 {
		return usagef("usage: %s", usagePresets)
	}
	switch args[0] {
	case "dir":
		fmt.Fprintln(a.Out, filepath.Join(a.Home, "presets"))
		return nil
	case "validate":
		if len(args) < 2 {
			return usagef("usage: %s", usagePresets)
		}
		bad := 0
		for _, f := range args[1:] {
			if _, err := preset.LoadFile(f); err != nil {
				fmt.Fprintf(a.Err, "[fail] %v\n", err)
				bad++
			} else {
				fmt.Fprintf(a.Out, "[ok] %s\n", f)
			}
		}
		if bad > 0 {
			return exitCode(1)
		}
		return nil
	default:
		return usagef("unknown subcommand %q\nusage: %s", args[0], usagePresets)
	}
}
