package cli

import (
	"context"

	"github.com/Jathin-24/install-anything/internal/selfupdate"
	"github.com/Jathin-24/install-anything/internal/version"
)

// newUpdater is a variable so tests can point it at a fake server.
var newUpdater = func() (*selfupdate.Updater, error) {
	return selfupdate.New(version.Repo, version.Version)
}

func init() {
	selfUpgrade = func(ctx context.Context, a *App, check, force bool) error {
		u, err := newUpdater()
		if err != nil {
			return err
		}
		_, err = u.Update(ctx, check, force, a.Out)
		return err
	}
}
