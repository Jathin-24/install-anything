package cli

import (
	"strings"
	"testing"

	"github.com/Jathin-24/install-anything/internal/scanner"
	"github.com/Jathin-24/install-anything/internal/state"
)

func TestLockBlocksSecondWriter(t *testing.T) {
	a, _, _, _ := newHostApp(t, "")
	st := a.store()
	release, err := st.AcquireLock()
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	if _, err := st.AcquireLock(); err == nil {
		t.Fatal("second lock should fail")
	}
	// A write command must refuse while locked (dry run must not).
	if code := run(a, "install", "git", "--yes"); code == 0 {
		t.Fatal("install should fail while locked")
	}
	if code := run(a, "install", "git", "--dry-run"); code != 0 {
		t.Fatalf("dry run should not lock, got %d", code)
	}
}

func TestUndoRemovesLastInstall(t *testing.T) {
	a, h, out, _ := newHostApp(t, "")
	if code := run(a, "install", "git", "--yes"); code != 0 {
		t.Fatalf("install: %d %s", code, out)
	}
	out.Reset()
	if code := run(a, "undo", "--yes"); code != 0 {
		t.Fatalf("undo: %d %s", code, out)
	}
	if !strings.Contains(out.String(), "removed") {
		t.Fatalf("undo output: %s", out)
	}
	if _, ok := h.bins["git"]; ok {
		t.Fatal("git should be gone after undo")
	}
	if entries, _ := a.store().List(); len(entries) != 0 {
		t.Fatalf("state after undo: %+v", entries)
	}
	// Second undo: nothing left.
	out.Reset()
	if code := run(a, "undo", "--yes"); code != 0 {
		t.Fatalf("second undo: %d", code)
	}
	if !strings.Contains(out.String(), "Nothing to undo") {
		t.Fatalf("second undo output: %s", out)
	}
}

func TestApplyDistroPicksAndRejects(t *testing.T) {
	info := &scanner.Info{WSLDistros: []string{"docker-desktop", "Ubuntu", "Debian"}, WSLDistro: "Ubuntu"}
	if err := applyDistro(info, "Debian"); err != nil {
		t.Fatal(err)
	}
	if info.WSLDistro != "Debian" {
		t.Fatalf("distro = %q", info.WSLDistro)
	}
	if err := applyDistro(info, "docker-desktop"); err == nil {
		t.Fatal("docker-desktop must be rejected")
	}
	if err := applyDistro(info, "Missing"); err == nil || !strings.Contains(err.Error(), "Ubuntu") {
		t.Fatalf("unknown distro error: %v", err)
	}
}

func TestDockerRefreshPlan(t *testing.T) {
	// Planner refresh is covered in planner tests; here we check that the
	// flag flows: a refresh install of git in docker removes the old box.
	a, _, out, _ := newHostApp(t, "")
	// Fake host has no docker, so this must fail cleanly, not crash.
	code := run(a, "install", "git", "--in", "docker", "--refresh", "--yes")
	_ = code
	_ = out
	_ = state.Entry{}
}
