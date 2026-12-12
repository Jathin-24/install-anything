package catalog

import (
	"testing"

	"github.com/Jathin-24/install-anything/internal/preset"
)

func TestEmbeddedCatalogMapsReviewedRepositories(t *testing.T) {
	index, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	presets, err := preset.NewRegistry("")
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range index.Repositories {
		if _, ok := presets.Get(entry.Preset); !ok {
			t.Errorf("%s refers to missing preset %q", entry.Repo, entry.Preset)
		}
	}
	for shorthand, want := range map[string]string{
		"gh:nodejs/node":    "node",
		"gh:git/git":        "git",
		"GH:Kitware/CMake":  "cmake",
		"gh:rust-lang/rust": "rust",
	} {
		got, ok := index.Resolve(shorthand)
		if !ok || got != want {
			t.Errorf("Resolve(%q) = %q, %t; want %q, true", shorthand, got, ok, want)
		}
	}
	if _, ok := index.Resolve("gh:unknown/project"); ok {
		t.Fatal("unknown repositories must not resolve")
	}
}

func TestCatalogRejectsInvalidAndDuplicateEntries(t *testing.T) {
	for _, tc := range []struct {
		name  string
		index Index
	}{
		{"schema", Index{Schema: 2, Repositories: []Repository{{Repo: "owner/repo", Preset: "git"}}}},
		{"repo", Index{Schema: 1, Repositories: []Repository{{Repo: "owner/../repo", Preset: "git"}}}},
		{"preset", Index{Schema: 1, Repositories: []Repository{{Repo: "owner/repo", Preset: "-git"}}}},
		{"duplicate", Index{Schema: 1, Repositories: []Repository{{Repo: "owner/repo", Preset: "git"}, {Repo: "OWNER/REPO", Preset: "git"}}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := tc.index.Validate(); err == nil {
				t.Fatal("expected invalid catalog to be rejected")
			}
		})
	}
}
