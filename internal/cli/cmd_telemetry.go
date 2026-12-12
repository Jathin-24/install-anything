package cli

import (
	"context"
	"fmt"

	"github.com/Jathin-24/install-anything/internal/telemetry"
	"github.com/Jathin-24/install-anything/internal/version"
)

const usageTelemetry = "ia telemetry <status|enable|disable>"

func init() {
	register("telemetry", "View or change optional install telemetry", cmdTelemetry)
}

func cmdTelemetry(_ context.Context, a *App, args []string) error {
	if len(args) != 1 {
		return usagef("usage: %s", usageTelemetry)
	}
	switch args[0] {
	case "status":
		enabled, err := telemetry.Enabled(a.Home)
		if err != nil {
			return err
		}
		switch {
		case version.TelemetryEndpoint == "":
			fmt.Fprintln(a.Out, "Telemetry: unavailable in this build; no install data is sent.")
		case enabled:
			fmt.Fprintf(a.Out, "Telemetry: enabled (%s)\n", version.TelemetryEndpoint)
		default:
			fmt.Fprintln(a.Out, "Telemetry: disabled (default). Enable with `ia telemetry enable`.")
		}
		return nil
	case "enable":
		if version.TelemetryEndpoint == "" {
			return fmt.Errorf("telemetry is not configured in this build; no data was sent")
		}
		if err := telemetry.SetEnabled(a.Home, true); err != nil {
			return fmt.Errorf("save telemetry preference: %w", err)
		}
		fmt.Fprintln(a.Out, "Telemetry enabled. After successful install actions, including workspace installs, the event body contains a random event ID, ia version, operating system, and CPU architecture.")
		fmt.Fprintln(a.Out, "It excludes tool names and versions, email, system scans, and command output. The API host still processes network metadata. Disable any time with `ia telemetry disable`.")
		return nil
	case "disable":
		if err := telemetry.SetEnabled(a.Home, false); err != nil {
			return fmt.Errorf("save telemetry preference: %w", err)
		}
		fmt.Fprintln(a.Out, "Telemetry disabled. No further install events will be sent.")
		return nil
	default:
		return usagef("unknown telemetry action %q\nusage: %s", args[0], usageTelemetry)
	}
}
