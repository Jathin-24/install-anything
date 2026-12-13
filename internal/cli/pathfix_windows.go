//go:build windows

package cli

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
)

func lookPathIAImpl() (string, error) {
	return exec.LookPath("ia")
}

func userPathWindows() string {
	out, err := exec.Command("powershell.exe", "-NoProfile", "-Command",
		"[Environment]::GetEnvironmentVariable('PATH','User')").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func isTempDir(d string) bool {
	for _, t := range []string{os.Getenv("TEMP"), os.Getenv("TMP")} {
		t = strings.TrimSpace(t)
		if t == "" {
			continue
		}
		td := strings.TrimRight(t, "\\/")
		ld, lt := strings.ToLower(d), strings.ToLower(td)
		if ld == lt || strings.HasPrefix(ld, lt+"\\") || strings.HasPrefix(ld, lt+"/") {
			return true
		}
	}
	return false
}

func fixPathWindows(dirs []string, out interface{ Write([]byte) (int, error) }) error {
	current := userPathWindows()
	parts := []string{}
	seen := map[string]bool{}
	for _, p := range strings.Split(current, ";") {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		k := strings.ToLower(p)
		if seen[k] {
			continue
		}
		seen[k] = true
		parts = append(parts, p)
	}
	added := 0
	for _, d := range dirs {
		if !seen[strings.ToLower(d)] {
			parts = append(parts, d)
			added++
		}
	}
	if added == 0 {
		fmt.Fprintln(out, "PATH is already fine. Nothing to fix. Open a new terminal if ia still says not found.")
		return nil
	}
	joined := strings.Join(parts, ";")
	// Write through a small PowerShell command. Single quotes protect
	// the value; paths here never contain a single quote.
	script := "[Environment]::SetEnvironmentVariable('PATH', '" + strings.ReplaceAll(joined, "'", "''") + "', 'User')"
	cmd := exec.Command("powershell.exe", "-NoProfile", "-Command", script)
	if b, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("could not update PATH (%v): %s", err, strings.TrimSpace(string(b)))
	}
	// Also update this process so a re-check right away passes.
	cur := os.Getenv("PATH")
	for _, d := range dirs {
		if !pathHasDir(cur, d) {
			cur += ";" + d
		}
	}
	os.Setenv("PATH", cur)
	fmt.Fprintf(out, "Added %d folder(s) to your saved PATH. Open a NEW terminal, then run `ia doctor`.\n", added)
	return nil
}
