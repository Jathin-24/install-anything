package preset

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBuiltinPresetsAreValid(t *testing.T) {
	r, err := NewRegistry("")
	if err != nil {
		t.Fatal(err)
	}
	all := r.All()
	if len(all) < 13 {
		t.Fatalf("expected at least 13 built-in presets, got %d", len(all))
	}
	for _, name := range []string{"git", "gh", "node", "python", "docker", "go", "jq", "ripgrep", "neovim", "vscode", "cmake", "make", "rust"} {
		if _, ok := r.Get(name); !ok {
			t.Errorf("missing built-in preset %q", name)
		}
	}
}

func TestBuiltinFileNamesMatchPresetNames(t *testing.T) {
	entries, err := builtinFS.ReadDir("builtin")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		data, _ := builtinFS.ReadFile("builtin/" + e.Name())
		p, err := Parse(data)
		if err != nil {
			t.Fatalf("%s: %v", e.Name(), err)
		}
		if p.Name+".json" != e.Name() {
			t.Errorf("file %s holds preset %q", e.Name(), p.Name)
		}
	}
}

const good = `{"schema":1,"name":"tool","description":"d","detect":[{"command":["tool","--version"]}],"methods":[{"manager":"apt","packages":["tool"]}]}`

func TestParseRejectsBadPresets(t *testing.T) {
	tests := map[string]string{
		"bad json":         `{`,
		"unknown field":    strings.Replace(good, `"description":"d"`, `"description":"d","run":"rm -rf /"`, 1),
		"wrong schema":     strings.Replace(good, `"schema":1`, `"schema":2`, 1),
		"bad name":         strings.Replace(good, `"name":"tool"`, `"name":"../x"`, 1),
		"no description":   strings.Replace(good, `"description":"d"`, `"description":" "`, 1),
		"no detect":        strings.Replace(good, `[{"command":["tool","--version"]}]`, `[]`, 1),
		"detect with path": strings.Replace(good, `"tool","--version"`, `"/bin/sh","-c"`, 1),
		"unknown manager":  strings.Replace(good, `"manager":"apt"`, `"manager":"curlbash"`, 1),
		"option injection": strings.Replace(good, `"packages":["tool"]`, `"packages":["--allow-unauthenticated"]`, 1),
		"shell in package": strings.Replace(good, `"packages":["tool"]`, `"packages":["tool;reboot"]`, 1),
		"no packages":      strings.Replace(good, `"packages":["tool"]`, `"packages":[]`, 1),
		"bad os":           strings.Replace(good, `"packages":["tool"]`, `"packages":["tool"],"os":["plan9"]`, 1),
		"regex no group":   strings.Replace(good, `"command":["tool","--version"]`, `"command":["tool","--version"],"version_regex":"\\d+"`, 1),
	}
	for name, doc := range tests {
		t.Run(name, func(t *testing.T) {
			if _, err := Parse([]byte(doc)); err == nil {
				t.Fatal("expected an error")
			}
		})
	}
	if _, err := Parse([]byte(good)); err != nil {
		t.Fatalf("good preset rejected: %v", err)
	}
}

func TestRegistryOverlayAndSearch(t *testing.T) {
	dir := t.TempDir()
	custom := strings.Replace(good, `"name":"tool"`, `"name":"git"`, 1)
	custom = strings.Replace(custom, `"description":"d"`, `"description":"my own git"`, 1)
	if err := os.WriteFile(filepath.Join(dir, "git.json"), []byte(custom), 0o600); err != nil {
		t.Fatal(err)
	}
	r, err := NewRegistry(dir)
	if err != nil {
		t.Fatal(err)
	}
	p, _ := r.Get("GIT")
	if p.Description != "my own git" {
		t.Fatalf("user preset did not override built-in: %q", p.Description)
	}
	builtin, ok := r.GetBuiltin("git")
	if !ok || builtin.Description == "my own git" {
		t.Fatal("GetBuiltin must not return a user override")
	}
	if got := r.Search("json"); len(got) == 0 || got[0].Name != "jq" {
		t.Fatalf("search json: %+v", got)
	}
	if len(r.Search("")) != len(r.All()) {
		t.Fatal("empty search should return all")
	}
	if len(r.Search("zzz-no-match")) != 0 {
		t.Fatal("expected no matches")
	}
}

func TestInvalidUserPresetIsAnError(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "bad.json"), []byte(`{"schema":1}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := NewRegistry(dir); err == nil || !strings.Contains(err.Error(), "bad.json") {
		t.Fatalf("want error naming the file, got %v", err)
	}
}
