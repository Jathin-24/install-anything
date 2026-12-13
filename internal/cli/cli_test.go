package cli

import (
	"bytes"
	"context"
	"os"
	"strings"
	"testing"
)

func newTestApp(t *testing.T) (*App, *bytes.Buffer, *bytes.Buffer) {
	t.Helper()
	var out, errb bytes.Buffer
	return &App{In: strings.NewReader(""), Out: &out, Err: &errb, Home: t.TempDir()}, &out, &errb
}

func TestVersionCommand(t *testing.T) {
	a, out, _ := newTestApp(t)
	if code := a.Run(context.Background(), []string{"version"}); code != 0 {
		t.Fatalf("exit %d", code)
	}
	if !strings.HasPrefix(out.String(), "ia ") {
		t.Fatalf("unexpected output %q", out.String())
	}
}

func TestVersionFlag(t *testing.T) {
	a, out, _ := newTestApp(t)
	if code := a.Run(context.Background(), []string{"--version"}); code != 0 || !strings.Contains(out.String(), "ia ") {
		t.Fatalf("code=%d out=%q", code, out.String())
	}
}

func TestHelpListsCommands(t *testing.T) {
	a, out, _ := newTestApp(t)
	if code := a.Run(context.Background(), []string{"--help"}); code != 0 {
		t.Fatalf("exit %d", code)
	}
	if !strings.Contains(out.String(), "version") {
		t.Fatalf("help missing version: %q", out.String())
	}
}

func TestNoArgsShowsHelp(t *testing.T) {
	a, out, _ := newTestApp(t)
	if code := a.Run(context.Background(), nil); code != 0 || !strings.Contains(out.String(), "Usage:") {
		t.Fatalf("code=%d out=%q", code, out.String())
	}
}

func TestUnknownCommandTypoSuggestion(t *testing.T) {
	a, _, errb := newTestApp(t)
	if code := a.Run(context.Background(), []string{"instal"}); code != 2 {
		t.Fatalf("want exit 2, got %d", code)
	}
	if !strings.Contains(errb.String(), "Did you mean: ia install") {
		t.Fatalf("stderr: %q", errb.String())
	}
	if got := nearestCommand("zzzzzz"); got != "" {
		t.Fatalf("far word must have no suggestion, got %q", got)
	}
}

func TestDoctorFixStateRepairsCorruptFile(t *testing.T) {
	dir := t.TempDir()
	var out, errb bytes.Buffer
	a := &App{In: strings.NewReader(""), Out: &out, Err: &errb, Home: dir}
	writeFile(t, a.store().Path(), "{not json")
	code := a.Run(context.Background(), []string{"doctor", "--fix-state"})
	if code != 0 || !strings.Contains(out.String(), "State file was corrupt") {
		t.Fatalf("code=%d out=%q err=%q", code, out.String(), errb.String())
	}
	if entries, err := a.store().List(); err != nil || len(entries) != 0 {
		t.Fatalf("after fix: entries=%v err=%v", entries, err)
	}
}

func TestUnknownCommand(t *testing.T) {
	a, _, errb := newTestApp(t)
	if code := a.Run(context.Background(), []string{"bogus"}); code != 2 {
		t.Fatalf("want exit 2, got %d", code)
	}
	if !strings.Contains(errb.String(), "unknown command") {
		t.Fatalf("stderr: %q", errb.String())
	}
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}
