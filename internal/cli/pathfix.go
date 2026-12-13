package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// iaBinDirs is every folder ia may live in that PATH should contain:
// the running exe's folder, plus the standard install folders.
func iaBinDirs() []string {
	var dirs []string
	add := func(d string) {
		d = strings.TrimSpace(d)
		if d == "" {
			return
		}
		for _, x := range dirs {
			if strings.EqualFold(x, d) {
				return
			}
		}
		dirs = append(dirs, d)
	}
	if exe, err := os.Executable(); err == nil {
		if d := filepath.Dir(exe); !isTempDir(d) {
			add(d)
		}
	}
	if runtime.GOOS == "windows" {
		if la := os.Getenv("LOCALAPPDATA"); la != "" {
			add(filepath.Join(la, "ia", "bin"))
		}
	} else {
		if home, err := os.UserHomeDir(); err == nil {
			add(filepath.Join(home, ".local", "bin"))
		}
	}
	return dirs
}

// pathHasDir reports whether dir is on the given PATH string.
func pathHasDir(pathEnv, dir string) bool {
	for _, p := range filepath.SplitList(pathEnv) {
		if strings.EqualFold(strings.TrimSpace(p), strings.TrimSpace(dir)) {
			return true
		}
	}
	return false
}

// pathProblems returns short, plain problems with ia's PATH setup.
func pathProblems() []string {
	var problems []string
	if _, err := lookPathIA(); err != nil {
		problems = append(problems, "ia is not on PATH in this terminal (open a new terminal after install, or run `ia doctor --fix-path`)")
	}
	pathEnv := os.Getenv("PATH")
	if runtime.GOOS == "windows" {
		// The saved User PATH matters here, not just this terminal's.
		if userPath := userPathWindows(); userPath != "" {
			pathEnv = userPath
		}
	}
	for _, dir := range iaBinDirs() {
		if !pathHasDir(pathEnv, dir) {
			problems = append(problems, fmt.Sprintf("folder %s is missing from PATH (run `ia doctor --fix-path`)", dir))
		}
	}
	segments := filepath.SplitList(pathEnv)
	seen := map[string]bool{}
	for _, s := range segments {
		k := strings.ToLower(strings.TrimSpace(s))
		if k == "" {
			continue
		}
		if seen[k] {
			problems = append(problems, "PATH has a duplicate folder: "+s)
			break
		}
		seen[k] = true
	}
	if strings.Contains(pathEnv, ";;") {
		problems = append(problems, "PATH has an empty entry (;;)")
	}
	return problems
}

func lookPathIA() (string, error) {
	return lookPathIAImpl()
}

// fixPath adds ia's folders to PATH where that is safe and simple.
// Windows: adds to the saved User PATH (no admin needed). Unix: prints
// the exact line to add and appends it to the shell file once.
func fixPath(out interface{ Write([]byte) (int, error) }) error {
	dirs := iaBinDirs()
	if runtime.GOOS == "windows" {
		return fixPathWindows(dirs, out)
	}
	return fixPathUnix(dirs, out)
}

func fixPathUnix(dirs []string, out interface{ Write([]byte) (int, error) }) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	line := ""
	if len(dirs) > 0 {
		line = "export PATH=\"$HOME/.local/bin:$PATH\""
		_ = dirs
	}
	for _, rc := range []string{".bashrc", ".zshrc", ".profile"} {
		path := filepath.Join(home, rc)
		data, _ := os.ReadFile(path)
		if strings.Contains(string(data), ".local/bin") {
			fmt.Fprintf(out, "Already in %s: %s\n", path, line)
			return nil
		}
	}
	target := filepath.Join(home, ".bashrc")
	if _, err := os.Stat(filepath.Join(home, ".zshrc")); err == nil && runtime.GOOS == "darwin" {
		target = filepath.Join(home, ".zshrc")
	}
	sep := "\n"
	if data, _ := os.ReadFile(target); len(data) == 0 || (len(data) > 0 && data[len(data)-1] == '\n') {
		sep = ""
	}
	f, err := os.OpenFile(target, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		fmt.Fprintf(out, "Add this line to %s:\n  %s\n", target, line)
		return nil
	}
	defer f.Close()
	fmt.Fprintf(f, "%s# ia: put installed tools on PATH\n%s\n", sep, line)
	fmt.Fprintf(out, "Added to %s:\n  %s\nOpen a new terminal, then run `ia doctor`.\n", target, line)
	_ = strings.TrimSpace
	return nil
}
