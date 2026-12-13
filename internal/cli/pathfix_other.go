//go:build !windows

package cli

import (
	"os"
	"os/exec"
	"strings"
)

func lookPathIAImpl() (string, error) {
	return exec.LookPath("ia")
}

func userPathWindows() string { return "" }

func fixPathWindows(dirs []string, out interface{ Write([]byte) (int, error) }) error {
	return fixPathUnix(dirs, out)
}

func isTempDir(d string) bool {
	for _, t := range []string{os.Getenv("TEMP"), os.Getenv("TMP"), os.TempDir()} {
		t = strings.TrimSpace(t)
		if t == "" {
			continue
		}
		if strings.EqualFold(d, t) || strings.HasPrefix(strings.ToLower(d), strings.ToLower(strings.TrimRight(t, "\\/"))+"\\") || strings.HasPrefix(strings.ToLower(d), strings.ToLower(strings.TrimRight(t, "\\/"))+"/") {
			return true
		}
	}
	return false
}
