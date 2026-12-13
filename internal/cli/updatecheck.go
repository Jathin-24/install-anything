package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/Jathin-24/install-anything/internal/selfupdate"
	"github.com/Jathin-24/install-anything/internal/version"
)

type updateCache struct {
	CheckedAt string `json:"checked_at"`
	Latest    string `json:"latest"`
}

// maybePrintUpdateNote prints one calm line when a newer ia exists.
// It checks at most once a day, never blocks a command for long, and
// never fails a command on a network error. Opt out with
// IA_NO_UPDATE_CHECK=1. JSON commands and self-upgrade stay quiet.
func (a *App) maybePrintUpdateNote(ctx context.Context, args []string) {
	if os.Getenv("IA_NO_UPDATE_CHECK") == "1" {
		return
	}
	if version.Version == "dev" || version.Version == "" {
		return
	}
	if len(args) == 0 {
		return
	}
	switch args[0] {
	case "version", "-v", "--version", "help", "-h", "--help":
		return
	}
	for _, arg := range args {
		if arg == "--json" {
			return
		}
	}
	if len(args) > 1 && args[0] == "upgrade" {
		for _, arg := range args[1:] {
			if arg == "--self" {
				return
			}
		}
	}
	path := filepath.Join(a.Home, "update-check.json")
	latest := ""
	var cache updateCache
	if data, err := os.ReadFile(path); err == nil {
		if json.Unmarshal(data, &cache) == nil {
			latest = cache.Latest
			if t, err := time.Parse(time.RFC3339, cache.CheckedAt); err == nil && time.Since(t) >= 24*time.Hour {
				latest = "" // stale: check again below, then use the fresh value
			}
		}
	}
	if latest != "" {
		if selfupdate.CompareVersions(cache.Latest, version.Version) > 0 {
			fmt.Fprintf(a.Err, "Update available: ia %s (you have %s). Run `ia upgrade --self` to update.\n", cache.Latest, version.Version)
		}
		return
	}
	// Fresh check, at most once a day, with a short timeout so a slow
	// network never stalls real work.
	up, err := selfupdate.New(version.Repo, version.Version)
	if err != nil {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	rel, err := up.Latest(ctx)
	if err != nil {
		// Save the attempt time so we do not retry every command.
		saveUpdateCache(path, updateCache{CheckedAt: time.Now().UTC().Format(time.RFC3339), Latest: cache.Latest})
		return
	}
	saveUpdateCache(path, updateCache{CheckedAt: time.Now().UTC().Format(time.RFC3339), Latest: rel.Tag})
	if selfupdate.CompareVersions(rel.Tag, version.Version) > 0 {
		fmt.Fprintf(a.Err, "Update available: ia %s (you have %s). Run `ia upgrade --self` to update.\n", rel.Tag, version.Version)
	}
}

func saveUpdateCache(path string, c updateCache) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return
	}
	data, err := json.Marshal(c)
	if err != nil {
		return
	}
	_ = os.WriteFile(path, data, 0o600)
}
