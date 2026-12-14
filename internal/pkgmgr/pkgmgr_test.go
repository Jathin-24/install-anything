package pkgmgr

import (
	"reflect"
	"testing"
)

func TestCommands(t *testing.T) {
	tests := []struct {
		name    string
		mgr     string
		op      Op
		pkgs    []string
		cask    bool
		version string
		want    [][]string
	}{
		{"apt install", "apt", Install, []string{"git"}, false, "", [][]string{{"apt-get", "update"}, {"apt-get", "install", "-y", "git"}}},
		{"apt upgrade", "apt", Upgrade, []string{"git"}, false, "", [][]string{{"apt-get", "update"}, {"apt-get", "install", "--only-upgrade", "-y", "git"}}},
		{"apt remove", "apt", Uninstall, []string{"git", "jq"}, false, "", [][]string{{"apt-get", "remove", "-y", "git", "jq"}}},
		{"dnf install", "dnf", Install, []string{"git"}, false, "", [][]string{{"dnf", "install", "-y", "git"}}},
		{"pacman install", "pacman", Install, []string{"git"}, false, "", [][]string{{"pacman", "-S", "--noconfirm", "--needed", "git"}}},
		{"pacman remove", "pacman", Uninstall, []string{"git"}, false, "", [][]string{{"pacman", "-Rs", "--noconfirm", "git"}}},
		{"zypper install", "zypper", Install, []string{"git"}, false, "", [][]string{{"zypper", "--non-interactive", "install", "git"}}},
		{"apk install", "apk", Install, []string{"git"}, false, "", [][]string{{"apk", "update"}, {"apk", "add", "git"}}},
		{"apk upgrade", "apk", Upgrade, []string{"git"}, false, "", [][]string{{"apk", "update"}, {"apk", "add", "-u", "git"}}},
		{"brew install", "brew", Install, []string{"git"}, false, "", [][]string{{"brew", "install", "git"}}},
		{"brew cask", "brew", Install, []string{"docker-desktop"}, true, "", [][]string{{"brew", "install", "--cask", "docker-desktop"}}},
		{"brew upgrade", "brew", Upgrade, []string{"git"}, false, "", [][]string{{"brew", "upgrade", "git"}}},
		{"winget install", "winget", Install, []string{"Git.Git"}, false, "", [][]string{{"winget", "install", "--id", "Git.Git", "-e", "--accept-package-agreements", "--accept-source-agreements", "--disable-interactivity"}}},
		{"winget version", "winget", Install, []string{"OpenJS.NodeJS.LTS"}, false, "20.11.1", [][]string{{"winget", "install", "--id", "OpenJS.NodeJS.LTS", "-e", "--accept-package-agreements", "--accept-source-agreements", "--disable-interactivity", "--version", "20.11.1"}}},
		{"winget uninstall", "winget", Uninstall, []string{"Git.Git"}, false, "", [][]string{{"winget", "uninstall", "--id", "Git.Git", "-e"}}},
		{"choco install", "choco", Install, []string{"git"}, false, "", [][]string{{"choco", "install", "-y", "git"}}},
		{"choco version", "choco", Install, []string{"nodejs-lts"}, false, "20.11.1", [][]string{{"choco", "install", "-y", "nodejs-lts", "--version", "20.11.1"}}},
		{"scoop install", "scoop", Install, []string{"git"}, false, "", [][]string{{"scoop", "install", "git"}}},
		{"scoop upgrade", "scoop", Upgrade, []string{"git"}, false, "", [][]string{{"scoop", "update", "git"}}},
		{"npm install", "npm", Install, []string{"sculta-3d"}, false, "", [][]string{{"npm", "install", "--global", "sculta-3d"}}},
		{"npm upgrade", "npm", Upgrade, []string{"sculta-3d"}, false, "", [][]string{{"npm", "install", "--global", "sculta-3d@latest"}}},
		{"npm uninstall", "npm", Uninstall, []string{"sculta-3d"}, false, "", [][]string{{"npm", "uninstall", "--global", "sculta-3d"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Commands(tt.mgr, tt.op, tt.pkgs, tt.cask, tt.version)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("got %v\nwant %v", got, tt.want)
			}
		})
	}
}

func TestCommandsErrors(t *testing.T) {
	if _, err := Commands("apt", Install, nil, false, ""); err == nil {
		t.Error("want error for no packages")
	}
	if _, err := Commands("apt", Install, []string{"git"}, false, "2.0"); err == nil {
		t.Error("apt must reject --version flag pinning")
	}
	if _, err := Commands("nope", Install, []string{"git"}, false, ""); err == nil {
		t.Error("want error for unknown manager")
	}
	if _, err := Commands("choco", Install, []string{"a", "b"}, false, "1.0"); err == nil {
		t.Error("want error for pinning multiple packages")
	}
}

func TestCommandsDoNotShareBackingArrays(t *testing.T) {
	pkgs := []string{"git"}
	a, _ := Commands("dnf", Install, pkgs, false, "")
	a[0][0] = "changed"
	b, _ := Commands("dnf", Install, pkgs, false, "")
	if b[0][0] != "dnf" {
		t.Fatal("results share memory")
	}
}

func TestRegistry(t *testing.T) {
	if _, ok := Get("apt"); !ok {
		t.Fatal("apt missing")
	}
	if _, ok := Get("nope"); ok {
		t.Fatal("unexpected manager")
	}
	if len(Names()) != len(All()) {
		t.Fatal("Names/All mismatch")
	}
}
