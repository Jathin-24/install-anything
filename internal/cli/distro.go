package cli

import (
	"context"

	"github.com/Jathin-24/install-anything/internal/scanner"
)

// applyDistroToInfo honours --distro / IA_WSL_DISTRO for --in wsl work.
// It validates the name against the installed distros, sets
// info.WSLDistro, and rescans that distro's managers. On Linux it is a
// no-op (WSL targets need Windows, and the planner says so).
func (a *App) applyDistroToInfo(ctx context.Context, info *scanner.Info, f *opFlags) error {
	if f == nil {
		return nil
	}
	name := f.distroName()
	if name == "" {
		return nil
	}
	if err := applyDistro(info, name); err != nil {
		return err
	}
	// applyDistro cleared WSLManagers; rescan for the chosen distro.
	if info.WSLDistro != "" && len(info.WSLManagers) == 0 && a.Scanner != nil {
		info.WSLManagers = a.Scanner.ScanWSLManagers(ctx, info.WSLDistro)
	}
	return nil
}
