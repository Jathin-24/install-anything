// Package executor runs a plan safely: show it, ask for consent, run each step
// without a shell, stop at the first failure, and log everything.
package executor

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/Jathin-24/install-anything/internal/planner"
)

// Outcome says what Execute did.
type Outcome int

const (
	OutcomeDone    Outcome = iota // every step ran successfully
	OutcomeSkipped                // nothing to do
	OutcomeDryRun                 // plan shown, nothing run
	OutcomeAborted                // user declined
	OutcomeFailed                 // a step failed
)

// ErrAborted is returned when the user declines the plan.
var ErrAborted = errors.New("aborted by user")

// StepError reports a failed step together with the tail of its output.
type StepError struct {
	Index  int // 1-based
	Step   planner.Step
	Err    error
	Output string
}

func (e *StepError) Error() string { return fmt.Sprintf("step %d failed: %v", e.Index, e.Err) }
func (e *StepError) Unwrap() error { return e.Err }

// Runner executes one step. Tests use a fake; ExecRunner is the real one.
type Runner interface {
	Run(ctx context.Context, step planner.Step, stdout, stderr io.Writer) error
}

// ExecRunner runs steps as real processes, never through a shell.
type ExecRunner struct {
	Stdin io.Reader
}

// Run implements Runner.
func (r *ExecRunner) Run(ctx context.Context, step planner.Step, stdout, stderr io.Writer) error {
	if len(step.Argv) == 0 {
		return errors.New("empty command")
	}
	cmd := exec.CommandContext(ctx, step.Argv[0], step.Argv[1:]...)
	cmd.Stdin = r.Stdin
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	cmd.Env = append(os.Environ(), step.Env...)
	return cmd.Run()
}

// Failure is passed to an Advisor when a step fails. It is the hook for the
// planned LLM "self-healing" layer; v1 ships without an advisor.
type Failure struct {
	Plan   *planner.Plan
	Step   planner.Step
	Err    error
	Output string
}

// Advisor can suggest what to do about a failure.
type Advisor interface {
	Diagnose(ctx context.Context, f Failure) (string, error)
}

// Options controls Execute.
type Options struct {
	DryRun  bool
	Yes     bool // skip the confirmation prompt
	In      io.Reader
	Out     io.Writer
	Err     io.Writer
	Log     *Logger
	Advisor Advisor
}

// Execute shows and (unless DryRun) runs a plan.
func Execute(ctx context.Context, plan *planner.Plan, r Runner, o Options) (Outcome, error) {
	out, errw := o.Out, o.Err
	if out == nil {
		out = io.Discard
	}
	if errw == nil {
		errw = io.Discard
	}
	if plan.Skip {
		fmt.Fprintf(out, "%s: %s\n", plan.Preset, plan.Reason)
		o.Log.Event("skip", map[string]any{"preset": plan.Preset, "op": plan.Op, "reason": plan.Reason})
		return OutcomeSkipped, nil
	}
	PrintPlan(out, plan)
	if o.DryRun {
		fmt.Fprintln(out, "\nDry run: nothing was executed.")
		o.Log.Event("dry-run", map[string]any{"preset": plan.Preset, "op": plan.Op, "manager": plan.Manager})
		return OutcomeDryRun, nil
	}
	if !o.Yes {
		ok, err := Confirm(o.In, out, "\nProceed?")
		if err != nil {
			return OutcomeAborted, err
		}
		if !ok {
			o.Log.Event("aborted", map[string]any{"preset": plan.Preset, "op": plan.Op})
			return OutcomeAborted, ErrAborted
		}
	}
	for i, step := range plan.Steps {
		fmt.Fprintf(out, "\n[%d/%d] %s\n", i+1, len(plan.Steps), step)
		tail := &tailBuffer{max: 4096}
		o.Log.Event("step-start", map[string]any{"preset": plan.Preset, "step": step.String()})
		err := r.Run(ctx, step, io.MultiWriter(out, tail), io.MultiWriter(errw, tail))
		if err != nil {
			o.Log.Event("step-failed", map[string]any{"preset": plan.Preset, "step": step.String(), "error": err.Error(), "output_tail": tail.String()})
			se := &StepError{Index: i + 1, Step: step, Err: err, Output: tail.String()}
			if o.Advisor != nil {
				if advice, aerr := o.Advisor.Diagnose(ctx, Failure{Plan: plan, Step: step, Err: err, Output: se.Output}); aerr == nil && advice != "" {
					fmt.Fprintf(errw, "\nSuggestion: %s\n", advice)
				}
			}
			return OutcomeFailed, se
		}
	}
	o.Log.Event("done", map[string]any{"preset": plan.Preset, "op": plan.Op, "manager": plan.Manager})
	return OutcomeDone, nil
}

// PrintPlan prints the plan in a human-readable form.
func PrintPlan(w io.Writer, plan *planner.Plan) {
	title := fmt.Sprintf("Plan: %s %s", plan.Op, plan.Preset)
	if plan.Version != "" {
		title += "@" + plan.Version
	}
	fmt.Fprintf(w, "%s (via %s)\n", title, plan.Manager)
	for i, s := range plan.Steps {
		fmt.Fprintf(w, "  %d. %s\n", i+1, s)
	}
	for _, n := range plan.Notes {
		fmt.Fprintf(w, "  note: %s\n", n)
	}
}

// Confirm asks a yes/no question. Anything but y/yes (including EOF) is "no".
func Confirm(in io.Reader, out io.Writer, question string) (bool, error) {
	fmt.Fprintf(out, "%s [y/N] ", question)
	if in == nil {
		return false, nil
	}
	var line []byte
	buf := make([]byte, 1)
	for {
		n, err := in.Read(buf)
		if n > 0 {
			if buf[0] == '\n' {
				break
			}
			line = append(line, buf[0])
		}
		if err != nil {
			if err == io.EOF {
				break
			}
			return false, err
		}
	}
	ans := strings.ToLower(strings.TrimSpace(string(line)))
	return ans == "y" || ans == "yes", nil
}

// tailBuffer keeps the last max bytes written to it.
type tailBuffer struct {
	buf []byte
	max int
}

func (t *tailBuffer) Write(p []byte) (int, error) {
	t.buf = append(t.buf, p...)
	if len(t.buf) > t.max {
		t.buf = t.buf[len(t.buf)-t.max:]
	}
	return len(p), nil
}

func (t *tailBuffer) String() string { return string(t.buf) }

// Logger appends JSON lines to a file. A nil *Logger is valid and logs nothing.
type Logger struct {
	path string
	mu   sync.Mutex
}

// NewLogger returns a logger that writes to path (created on first use).
func NewLogger(path string) *Logger { return &Logger{path: path} }

// Event records one event. Logging failures are ignored on purpose: a broken
// log file must never stop an install.
func (l *Logger) Event(event string, fields map[string]any) {
	if l == nil || l.path == "" {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if err := os.MkdirAll(filepath.Dir(l.path), 0o700); err != nil {
		return
	}
	f, err := os.OpenFile(l.path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	defer f.Close()
	rec := map[string]any{"time": time.Now().UTC().Format(time.RFC3339), "event": event}
	for k, v := range fields {
		rec[k] = v
	}
	if b, err := json.Marshal(rec); err == nil {
		f.Write(append(b, '\n'))
	}
}
