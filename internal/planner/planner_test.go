package planner

import (
	"reflect"
	"strings"
	"testing"

	"github.com/Jathin-24/install-anything/internal/pkgmgr"
	"github.com/Jathin-24/install-anything/internal/preset"
	"github.com/Jathin-24/install-anything/internal/scanner"
)

func load(t *testing.T, name string) *preset.Preset {
	t.Helper()
	r, err := preset.NewRegistry("")
	if err != nil {
		t.Fatal(err)
	}
	p, ok := r.Get(name)
	if !ok {
		t.Fatalf("no preset %q", name)
	}
	return p
}

func argvs(p *Plan) [][]string {
	var out [][]string
	for _, s := range p.Steps {
		out = append(out, s.Argv)
	}
	return out
}

var (
	ubuntuUser = scanner.Info{OS: "linux", Arch: "amd64", Distro: "ubuntu", HasSudo: true, Managers: []string{"apt"}}
	ubuntuRoot = scanner.Info{OS: "linux", Arch: "amd64", Distro: "ubuntu", IsRoot: true, Managers: []string{"apt"}}
	mac        = scanner.Info{OS: "darwin", Arch: "arm64", Managers: []string{"brew"}}
	windows    = scanner.Info{OS: "windows", Arch: "amd64", Managers: []string{"winget", "scoop"}}
)

func TestInstallUsesSudoForNonRootAptWithEnv(t *testing.T) {
	plan, err := Build(Request{Preset: load(t, "git"), Op: pkgmgr.Install}, ubuntuUser, scanner.Detection{})
	if err != nil {
		t.Fatal(err)
	}
	want := [][]string{
		{"sudo", "env", "DEBIAN_FRONTEND=noninteractive", "apt-get", "update"},
		{"sudo", "env", "DEBIAN_FRONTEND=noninteractive", "apt-get", "install", "-y", "git"},
	}
	if plan.Manager != "apt" || !reflect.DeepEqual(argvs(plan), want) {
		t.Fatalf("manager=%s steps=%v", plan.Manager, argvs(plan))
	}
}

func TestInstallAsRootHasNoSudo(t *testing.T) {
	plan, err := Build(Request{Preset: load(t, "git"), Op: pkgmgr.Install}, ubuntuRoot, scanner.Detection{})
	if err != nil {
		t.Fatal(err)
	}
	if plan.Steps[1].Argv[0] != "apt-get" || len(plan.Steps[1].Env) != 1 {
		t.Fatalf("step: %+v", plan.Steps[1])
	}
}

func TestMissingSudoIsAnError(t *testing.T) {
	info := ubuntuUser
	info.HasSudo = false
	if _, err := Build(Request{Preset: load(t, "git"), Op: pkgmgr.Install}, info, scanner.Detection{}); err == nil || !strings.Contains(err.Error(), "sudo") {
		t.Fatalf("want sudo error, got %v", err)
	}
}

func TestAlreadyInstalledIsSkipped(t *testing.T) {
	plan, err := Build(Request{Preset: load(t, "git"), Op: pkgmgr.Install}, ubuntuUser, scanner.Detection{Installed: true, Version: "2.43.0"})
	if err != nil || !plan.Skip || !strings.Contains(plan.Reason, "2.43.0") || len(plan.Steps) != 0 {
		t.Fatalf("plan=%+v err=%v", plan, err)
	}
}

func TestVersionPinning(t *testing.T) {
	node := load(t, "node")
	// brew: renamed package
	plan, err := Build(Request{Preset: node, Op: pkgmgr.Install, Version: "20.11.1"}, mac, scanner.Detection{})
	if err != nil || !reflect.DeepEqual(argvs(plan), [][]string{{"brew", "install", "node@20"}}) {
		t.Fatalf("brew: %v %v", argvs(plan), err)
	}
	// winget: --version flag
	plan, err = Build(Request{Preset: node, Op: pkgmgr.Install, Version: "20.11.1"}, windows, scanner.Detection{})
	if err != nil || plan.Steps[0].Argv[len(plan.Steps[0].Argv)-1] != "20.11.1" {
		t.Fatalf("winget: %v %v", argvs(plan), err)
	}
	// apt: cannot pin -> clear error
	if _, err = Build(Request{Preset: node, Op: pkgmgr.Install, Version: "20"}, ubuntuUser, scanner.Detection{}); err == nil || !strings.Contains(err.Error(), "cannot install a specific version") {
		t.Fatalf("apt pin: %v", err)
	}
	// installed 20.x satisfies @20 -> skip; 18.x does not
	if plan, _ = Build(Request{Preset: node, Op: pkgmgr.Install, Version: "20"}, mac, scanner.Detection{Installed: true, Version: "20.11.1"}); !plan.Skip {
		t.Fatal("20.11.1 should satisfy @20")
	}
	if plan, _ = Build(Request{Preset: node, Op: pkgmgr.Install, Version: "20"}, mac, scanner.Detection{Installed: true, Version: "18.19.0"}); plan.Skip {
		t.Fatal("18.19.0 must not satisfy @20")
	}
}

func TestUpgradeAndUninstallRules(t *testing.T) {
	git := load(t, "git")
	if _, err := Build(Request{Preset: git, Op: pkgmgr.Upgrade}, mac, scanner.Detection{}); err == nil {
		t.Fatal("upgrade of a missing tool must fail")
	}
	plan, err := Build(Request{Preset: git, Op: pkgmgr.Upgrade}, mac, scanner.Detection{Installed: true, Version: "2.40.0"})
	if err != nil || !reflect.DeepEqual(argvs(plan), [][]string{{"brew", "upgrade", "git"}}) {
		t.Fatalf("%v %v", argvs(plan), err)
	}
	if _, err := Build(Request{Preset: git, Op: pkgmgr.Upgrade, Version: "2"}, mac, scanner.Detection{Installed: true}); err == nil {
		t.Fatal("upgrade with a version must fail")
	}
	plan, _ = Build(Request{Preset: git, Op: pkgmgr.Uninstall}, mac, scanner.Detection{})
	if !plan.Skip {
		t.Fatal("uninstall of a missing tool should be a no-op")
	}
	plan, _ = Build(Request{Preset: git, Op: pkgmgr.Uninstall}, mac, scanner.Detection{Installed: true})
	if !reflect.DeepEqual(argvs(plan), [][]string{{"brew", "uninstall", "git"}}) {
		t.Fatalf("%v", argvs(plan))
	}
}

func TestMethodSelection(t *testing.T) {
	git := load(t, "git")
	if _, err := Build(Request{Preset: git, Op: pkgmgr.Install}, scanner.Info{OS: "linux"}, scanner.Detection{}); err == nil || !strings.Contains(err.Error(), "no supported package manager") {
		t.Fatalf("got %v", err)
	}
	// --via picks a specific manager
	plan, err := Build(Request{Preset: git, Op: pkgmgr.Install, Via: "scoop"}, windows, scanner.Detection{})
	if err != nil || plan.Manager != "scoop" {
		t.Fatalf("%+v %v", plan, err)
	}
	// --via a manager that is not installed
	if _, err := Build(Request{Preset: git, Op: pkgmgr.Install, Via: "choco"}, windows, scanner.Detection{}); err == nil {
		t.Fatal("expected error for unavailable manager")
	}
	// --via a manager the preset does not know
	if _, err := Build(Request{Preset: git, Op: pkgmgr.Install, Via: "nix"}, windows, scanner.Detection{}); err == nil {
		t.Fatal("expected error for unknown manager")
	}
}

func TestOSRestrictedMethodIsSkippedOnLinuxBrew(t *testing.T) {
	docker := load(t, "docker")
	linuxbrewOnly := scanner.Info{OS: "linux", Managers: []string{"brew"}}
	if _, err := Build(Request{Preset: docker, Op: pkgmgr.Install}, linuxbrewOnly, scanner.Detection{}); err == nil {
		t.Fatal("docker cask must not be chosen on Linux brew")
	}
	plan, err := Build(Request{Preset: docker, Op: pkgmgr.Install}, mac, scanner.Detection{})
	if err != nil || !reflect.DeepEqual(argvs(plan), [][]string{{"brew", "install", "--cask", "docker-desktop"}}) {
		t.Fatalf("%v %v", argvs(plan), err)
	}
}

func TestNotesAreCarried(t *testing.T) {
	plan, err := Build(Request{Preset: load(t, "docker"), Op: pkgmgr.Install}, ubuntuUser, scanner.Detection{})
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(plan.Notes, "\n")
	if !strings.Contains(joined, "password") || !strings.Contains(joined, "usermod") {
		t.Fatalf("notes: %v", plan.Notes)
	}
}

func TestEveryBuiltinPresetPlansOnItsPlatforms(t *testing.T) {
	r, _ := preset.NewRegistry("")
	hosts := []scanner.Info{ubuntuRoot, mac, windows,
		{OS: "linux", IsRoot: true, Managers: []string{"dnf"}},
		{OS: "linux", IsRoot: true, Managers: []string{"pacman"}},
		{OS: "linux", IsRoot: true, Managers: []string{"apk"}},
		{OS: "linux", IsRoot: true, Managers: []string{"zypper"}},
		{OS: "darwin", Managers: []string{"npm"}}}
	for _, p := range r.All() {
		planned := 0
		for _, h := range hosts {
			plan, err := Build(Request{Preset: p, Op: pkgmgr.Install}, h, scanner.Detection{})
			if err == nil && len(plan.Steps) > 0 {
				planned++
			}
		}
		if planned == 0 {
			t.Errorf("preset %s cannot be planned on any host", p.Name)
		}
	}
}

func TestEnvWSLAndDockerPlans(t *testing.T) {
	winWSL := scanner.Info{OS: "windows", Arch: "amd64", Managers: []string{"winget"}, WSLDistros: []string{"docker-desktop", "Ubuntu"}, WSLDistro: "Ubuntu", WSLManagers: []string{"apt"}, DockerAvailable: true, DockerRunning: true, DockerVersion: "29"}
	plan, err := Build(Request{Preset: load(t, "git"), Op: pkgmgr.Install, Env: "wsl"}, winWSL, scanner.Detection{})
	if err != nil {
		t.Fatal(err)
	}
	wantWSL := [][]string{{"wsl.exe", "-d", "Ubuntu", "--exec", "bash", "-lc", "env DEBIAN_FRONTEND=noninteractive apt-get update"}, {"wsl.exe", "-d", "Ubuntu", "--exec", "bash", "-lc", "env DEBIAN_FRONTEND=noninteractive apt-get install -y git"}}
	if !reflect.DeepEqual(argvs(plan), wantWSL) {
		t.Fatalf("wsl %v", argvs(plan))
	}
	plan, err = Build(Request{Preset: load(t, "git"), Op: pkgmgr.Install, Env: "docker"}, winWSL, scanner.Detection{})
	if err != nil {
		t.Fatal(err)
	}
	wantDocker := [][]string{{"docker", "run", "--name", "ia-git", "-d", "--entrypoint", "sleep", "debian:bookworm-slim", "infinity"}, {"docker", "exec", "ia-git", "bash", "-lc", "env DEBIAN_FRONTEND=noninteractive apt-get update"}, {"docker", "exec", "ia-git", "bash", "-lc", "env DEBIAN_FRONTEND=noninteractive apt-get install -y git"}}
	if !reflect.DeepEqual(argvs(plan), wantDocker) {
		t.Fatalf("docker %v", argvs(plan))
	}
	if _, err = Build(Request{Preset: load(t, "vscode"), Op: pkgmgr.Install, Env: "docker"}, winWSL, scanner.Detection{}); err == nil {
		t.Fatal("vscode in docker must fail: no apt method / container unsafe")
	}
	if _, err = Build(Request{Preset: load(t, "git"), Op: pkgmgr.Install, Env: "wsl"}, windows, scanner.Detection{}); err == nil || !strings.Contains(err.Error(), "no WSL distro") {
		t.Fatalf("no distro: %v", err)
	}
}

func TestDockerRefreshRemovesOldContainerFirst(t *testing.T) {
	win := scanner.Info{OS: "windows", Arch: "amd64", Managers: []string{"winget"}, DockerAvailable: true, DockerRunning: true}
	plan, err := Build(Request{Preset: load(t, "git"), Op: pkgmgr.Install, Env: "docker", Refresh: true}, win, scanner.Detection{Container: true})
	if err != nil {
		t.Fatal(err)
	}
	got := argvs(plan)
	if len(got) < 3 || got[0][0] != "docker" || got[0][1] != "rm" {
		t.Fatalf("first step must remove the old container: %v", got)
	}
	if got[1][0] != "docker" || got[1][1] != "run" {
		t.Fatalf("second step must create a fresh container: %v", got)
	}
	// Refresh must force a fresh install even when the tool is already
	// inside the container (the live bug: refresh was skipped).
	plan3, err := Build(Request{Preset: load(t, "git"), Op: pkgmgr.Install, Env: "docker", Refresh: true}, win, scanner.Detection{Container: true, Installed: true, Version: "2.53.0"})
	if err != nil {
		t.Fatal(err)
	}
	if plan3.Skip || len(plan3.Steps) == 0 || plan3.Steps[0].Argv[1] != "rm" {
		t.Fatalf("refresh of installed tool must rebuild: skip=%v steps=%v", plan3.Skip, argvs(plan3))
	}
	// Without refresh, an installed tool still skips.
	plan4, err := Build(Request{Preset: load(t, "git"), Op: pkgmgr.Install, Env: "docker"}, win, scanner.Detection{Container: true, Installed: true, Version: "2.53.0"})
	if err != nil {
		t.Fatal(err)
	}
	if !plan4.Skip {
		t.Fatalf("installed tool without refresh must skip: %+v", plan4)
	}
}

func TestVersionMatchesAndQuote(t *testing.T) {
	for _, tt := range []struct {
		have, want string
		ok         bool
	}{{"20.11.1", "20", true}, {"20.11.1", "20.11", true}, {"20.1", "2", false}, {"v18.0.0", "18", true}, {"", "1", false}} {
		if VersionMatches(tt.have, tt.want) != tt.ok {
			t.Errorf("VersionMatches(%q,%q) != %v", tt.have, tt.want, tt.ok)
		}
	}
	if got := Quote([]string{"echo", "a b", "it's"}); got != `echo 'a b' 'it'\''s'` {
		t.Fatalf("Quote: %s", got)
	}
}
