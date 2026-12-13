// Package cli wires the ia commands together. Each command lives in its own
// cmd_*.go file and registers itself in init().
package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"text/tabwriter"

	"github.com/Jathin-24/install-anything/internal/executor"
	"github.com/Jathin-24/install-anything/internal/preset"
	"github.com/Jathin-24/install-anything/internal/scanner"
	"github.com/Jathin-24/install-anything/internal/state"
	"github.com/Jathin-24/install-anything/internal/telemetry"
	"github.com/Jathin-24/install-anything/internal/version"
)

// App holds everything a command needs. Tests replace the fields.
type App struct {
	In      io.Reader
	Out     io.Writer
	Err     io.Writer
	Home    string // ia's config/state directory
	Scanner *scanner.Scanner
	Runner  executor.Runner
	Advisor executor.Advisor // nil in v1; the hook for LLM-assisted recovery
}

// New returns an App wired to the real terminal.
func New() *App {
	return &App{
		In: os.Stdin, Out: os.Stdout, Err: os.Stderr,
		Home:    state.DefaultDir(),
		Scanner: scanner.New(),
		Runner:  &executor.ExecRunner{Stdin: os.Stdin},
	}
}

func (a *App) registry(extra []string) (*preset.Registry, error) {
	return preset.NewRegistry(filepath.Join(a.Home, "presets"), extra...)
}

func (a *App) store() *state.Store { return state.New(a.Home) }

func (a *App) logger() *executor.Logger { return executor.NewLogger(filepath.Join(a.Home, "ia.log")) }

type handler func(ctx context.Context, a *App, args []string) error

type command struct {
	summary string
	run     handler
}

var commands = map[string]command{}

func register(name, summary string, h handler) {
	commands[name] = command{summary: summary, run: h}
}

// helpOrder is the preferred order of commands in `ia help`.
var helpOrder = []string{"setup", "install", "bundle", "export", "import", "workspace", "catalog", "upgrade", "uninstall", "list", "status", "search", "info", "scan", "doctor", "presets", "telemetry", "completion", "version"}

func (a *App) reportSuccessfulInstall(ctx context.Context) {
	enabled, err := telemetry.Enabled(a.Home)
	if err != nil {
		fmt.Fprintf(a.Err, "warning: could not read telemetry settings: %v\n", err)
		return
	}
	if !enabled || version.TelemetryEndpoint == "" {
		return
	}
	if err := telemetry.Send(ctx, version.TelemetryEndpoint, version.Version, runtime.GOOS, runtime.GOARCH); err != nil {
		fmt.Fprintf(a.Err, "warning: install succeeded, but telemetry was not sent: %v\n", err)
	}
}

type usageError struct{ msg string }

func (e *usageError) Error() string { return e.msg }

func usagef(format string, args ...any) error {
	return &usageError{msg: fmt.Sprintf(format, args...)}
}

// exitCode lets a handler end the program with a specific code after it has
// already printed its own message.
type exitCode int

func (e exitCode) Error() string { return fmt.Sprintf("exit status %d", int(e)) }

// Run executes the CLI and returns the process exit code.
func (a *App) Run(ctx context.Context, args []string) int {
	if len(args) == 0 {
		a.help(a.Out)
		return 0
	}
	switch args[0] {
	case "-h", "--help", "help":
		a.help(a.Out)
		return 0
	case "-v", "--version":
		args = []string{"version"}
	}
	cmd, ok := commands[args[0]]
	if !ok {
		fmt.Fprintf(a.Err, "ia: unknown command %q\n\n", args[0])
		a.help(a.Err)
		return 2
	}
	err := cmd.run(ctx, a, args[1:])
	var ec exitCode
	var ue *usageError
	switch {
	case err == nil:
		return 0
	case errors.As(err, &ec):
		return int(ec)
	case errors.As(err, &ue):
		fmt.Fprintf(a.Err, "ia: %s\n", ue.msg)
		return 2
	case errors.Is(err, flag.ErrHelp):
		return 0
	default:
		fmt.Fprintf(a.Err, "ia: %v\n", err)
		return 1
	}
}

func (a *App) help(w io.Writer) {
	fmt.Fprintln(w, "ia - install and manage developer tools from safe, reviewed presets")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Usage: ia <command> [arguments] [flags]")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Commands:")
	tw := tabwriter.NewWriter(w, 0, 4, 2, ' ', 0)
	seen := map[string]bool{}
	for _, name := range helpOrder {
		if c, ok := commands[name]; ok {
			fmt.Fprintf(tw, "  %s\t%s\n", name, c.summary)
			seen[name] = true
		}
	}
	var rest []string
	for name := range commands {
		if !seen[name] {
			rest = append(rest, name)
		}
	}
	sort.Strings(rest)
	for _, name := range rest {
		fmt.Fprintf(tw, "  %s\t%s\n", name, commands[name].summary)
	}
	tw.Flush()
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Run 'ia <command> -h' for details on a command.")
}
