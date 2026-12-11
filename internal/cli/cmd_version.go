package cli

import (
	"context"
	"fmt"
	"runtime"

	"github.com/Jathin-24/install-anything/internal/version"
)

func init() {
	register("version", "Print version information", cmdVersion)
}

func cmdVersion(_ context.Context, a *App, _ []string) error {
	fmt.Fprintf(a.Out, "ia %s (commit %s, %s/%s)\n", version.Version, version.Commit, runtime.GOOS, runtime.GOARCH)
	return nil
}
