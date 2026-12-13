package cli

import (
	"errors"
	"strings"

	"github.com/Jathin-24/install-anything/internal/state"
)

// acquireLock takes the one-run lock for write commands. Dry runs and
// read-only commands never take it. The caller must call the returned
// release function. A locked home returns ErrLocked with a plain message.
func (a *App) acquireLock() (func(), error) {
	release, err := a.store().AcquireLock()
	if err != nil {
		var locked *state.ErrLocked
		if errors.As(err, &locked) {
			return nil, locked
		}
		return nil, err
	}
	return release, nil
}

// isWriteCommand reports whether a command changes the machine or the
// list file, and so must take the lock. Doctor fix commands do their
// own careful work and are excluded.
func isWriteCommand(name string) bool {
	switch strings.ToLower(name) {
	case "install", "uninstall", "upgrade", "import", "undo", "status":
		return true
	default:
		return false
	}
}
