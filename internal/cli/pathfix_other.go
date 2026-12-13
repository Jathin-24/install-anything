//go:build !windows

package cli

import "os/exec"

func lookPathIAImpl() (string, error) {
	return exec.LookPath("ia")
}

func userPathWindows() string { return "" }

func fixPathWindows(dirs []string, out interface{ Write([]byte) (int, error) }) error {
	return fixPathUnix(dirs, out)
}
