package cli

import (
	"errors"
	"testing"

	"github.com/Jathin-24/install-anything/internal/executor"
	"github.com/Jathin-24/install-anything/internal/planner"
)

func TestAlreadyCurrent(t *testing.T) {
	winget := &executor.StepError{
		Index:  1,
		Step:   planner.Step{Argv: []string{"winget", "upgrade", "--id", "jqlang.jq"}},
		Err:    errors.New("exit status 0x8a15002b"),
		Output: "No available upgrade found.\nNo newer package versions are available from the configured sources.",
	}
	if !alreadyCurrent(winget) {
		t.Fatal("winget 'no available upgrade' must count as already current")
	}

	apt := &executor.StepError{Output: "git is already the newest version (1:2.43.0-1)."}
	if !alreadyCurrent(apt) {
		t.Fatal("apt 'already the newest version' must count as already current")
	}

	realBug := &executor.StepError{Output: "error: package not found"}
	if alreadyCurrent(realBug) {
		t.Fatal("a real failure must not count as already current")
	}
	if alreadyCurrent(errors.New("boom")) {
		t.Fatal("a plain error must not count as already current")
	}
}
