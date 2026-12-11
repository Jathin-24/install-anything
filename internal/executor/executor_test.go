package executor

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Jathin-24/install-anything/internal/pkgmgr"
	"github.com/Jathin-24/install-anything/internal/planner"
)

type fakeRunner struct {
	ran    []string
	failOn int // 1-based step index to fail, 0 = never
	output string
}

func (f *fakeRunner) Run(_ context.Context, s planner.Step, stdout, _ io.Writer) error {
	f.ran = append(f.ran, s.String())
	if f.output != "" {
		io.WriteString(stdout, f.output)
	}
	if f.failOn == len(f.ran) {
		return errors.New("exit status 100")
	}
	return nil
}

func twoStepPlan() *planner.Plan {
	return &planner.Plan{
		Preset: "git", Op: pkgmgr.Install, Manager: "apt",
		Steps: []planner.Step{{Argv: []string{"apt-get", "update"}}, {Argv: []string{"apt-get", "install", "-y", "git"}}},
		Notes: []string{"hello note"},
	}
}

func TestDryRunRunsNothing(t *testing.T) {
	var out bytes.Buffer
	r := &fakeRunner{}
	oc, err := Execute(context.Background(), twoStepPlan(), r, Options{DryRun: true, Out: &out})
	if err != nil || oc != OutcomeDryRun || len(r.ran) != 0 {
		t.Fatalf("oc=%v err=%v ran=%v", oc, err, r.ran)
	}
	for _, want := range []string{"Plan: install git (via apt)", "1. apt-get update", "note: hello note", "Dry run"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("output missing %q:\n%s", want, out.String())
		}
	}
}

func TestConfirmationRequired(t *testing.T) {
	r := &fakeRunner{}
	oc, err := Execute(context.Background(), twoStepPlan(), r, Options{In: strings.NewReader("n\n"), Out: io.Discard})
	if !errors.Is(err, ErrAborted) || oc != OutcomeAborted || len(r.ran) != 0 {
		t.Fatalf("oc=%v err=%v ran=%v", oc, err, r.ran)
	}
	// EOF on stdin must be treated as "no", never as "yes"
	oc, err = Execute(context.Background(), twoStepPlan(), r, Options{In: strings.NewReader(""), Out: io.Discard})
	if !errors.Is(err, ErrAborted) || len(r.ran) != 0 {
		t.Fatalf("EOF should abort: oc=%v err=%v", oc, err)
	}
	oc, err = Execute(context.Background(), twoStepPlan(), r, Options{In: strings.NewReader("YES\n"), Out: io.Discard})
	if err != nil || oc != OutcomeDone || len(r.ran) != 2 {
		t.Fatalf("oc=%v err=%v ran=%v", oc, err, r.ran)
	}
}

func TestYesSkipsPromptAndRunsInOrder(t *testing.T) {
	r := &fakeRunner{}
	oc, err := Execute(context.Background(), twoStepPlan(), r, Options{Yes: true, Out: io.Discard})
	if err != nil || oc != OutcomeDone {
		t.Fatalf("oc=%v err=%v", oc, err)
	}
	if len(r.ran) != 2 || r.ran[0] != "apt-get update" || r.ran[1] != "apt-get install -y git" {
		t.Fatalf("ran %v", r.ran)
	}
}

func TestStopsAtFirstFailureAndKeepsOutput(t *testing.T) {
	r := &fakeRunner{failOn: 1, output: "E: Unable to locate package git\n"}
	oc, err := Execute(context.Background(), twoStepPlan(), r, Options{Yes: true, Out: io.Discard})
	var se *StepError
	if !errors.As(err, &se) || oc != OutcomeFailed {
		t.Fatalf("oc=%v err=%v", oc, err)
	}
	if se.Index != 1 || !strings.Contains(se.Output, "Unable to locate") || len(r.ran) != 1 {
		t.Fatalf("index=%d output=%q ran=%v", se.Index, se.Output, r.ran)
	}
}

type fakeAdvisor struct{ got Failure }

func (f *fakeAdvisor) Diagnose(_ context.Context, fl Failure) (string, error) {
	f.got = fl
	return "run apt-get update", nil
}

func TestAdvisorIsConsultedOnFailure(t *testing.T) {
	var errb bytes.Buffer
	adv := &fakeAdvisor{}
	r := &fakeRunner{failOn: 2, output: "boom"}
	_, err := Execute(context.Background(), twoStepPlan(), r, Options{Yes: true, Out: io.Discard, Err: &errb, Advisor: adv})
	if err == nil || !strings.Contains(errb.String(), "Suggestion: run apt-get update") {
		t.Fatalf("err=%v stderr=%q", err, errb.String())
	}
	if adv.got.Plan == nil || adv.got.Output != "boom" {
		t.Fatalf("advisor got %+v", adv.got)
	}
}

func TestSkipPlan(t *testing.T) {
	var out bytes.Buffer
	r := &fakeRunner{}
	oc, err := Execute(context.Background(), &planner.Plan{Preset: "git", Skip: true, Reason: "already installed (2.43.0)"}, r, Options{Out: &out})
	if err != nil || oc != OutcomeSkipped || len(r.ran) != 0 || !strings.Contains(out.String(), "already installed") {
		t.Fatalf("oc=%v err=%v out=%q", oc, err, out.String())
	}
}

func TestLoggerWritesJSONLines(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "ia.log")
	r := &fakeRunner{}
	if _, err := Execute(context.Background(), twoStepPlan(), r, Options{Yes: true, Out: io.Discard, Log: NewLogger(path)}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) != 3 || !strings.Contains(lines[2], `"event":"done"`) {
		t.Fatalf("log:\n%s", data)
	}
	var nilLogger *Logger
	nilLogger.Event("x", nil) // must not panic
}

func TestTailBufferKeepsLastBytes(t *testing.T) {
	tb := &tailBuffer{max: 5}
	tb.Write([]byte("abc"))
	tb.Write([]byte("defgh"))
	if tb.String() != "defgh" {
		t.Fatalf("got %q", tb.String())
	}
}

func TestExecRunnerRunsRealProcessWithoutShell(t *testing.T) {
	var out bytes.Buffer
	exe, _ := os.Executable() // the test binary itself: no dependency on OS tools
	step := planner.Step{Argv: []string{exe, "-test.run=^$"}}
	if err := (&ExecRunner{}).Run(context.Background(), step, &out, &out); err != nil {
		t.Fatalf("run: %v (%s)", err, out.String())
	}
	if err := (&ExecRunner{}).Run(context.Background(), planner.Step{Argv: []string{exe, "-no-such-flag"}}, &out, &out); err == nil {
		t.Fatal("expected non-zero exit to be an error")
	}
	if err := (&ExecRunner{}).Run(context.Background(), planner.Step{}, &out, &out); err == nil {
		t.Fatal("empty command must error")
	}
	// A shell metacharacter must stay a literal argument.
	out.Reset()
	if err := (&ExecRunner{}).Run(context.Background(), planner.Step{Argv: []string{exe, "-test.run=^$", "; echo pwned"}}, &out, &out); err != nil {
		t.Fatalf("metacharacters must be passed as a literal argument: %v", err)
	}
}
