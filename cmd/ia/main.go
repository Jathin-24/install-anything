// Command ia installs and manages developer tools from safe, reviewed presets.
package main

import (
	"context"
	"os"
	"os/signal"

	"github.com/Jathin-24/install-anything/internal/cli"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	code := cli.New().Run(ctx, os.Args[1:])
	stop()
	os.Exit(code)
}
