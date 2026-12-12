# Build phases and git commits

The git history in this repo already has one commit per phase (`git log --oneline`).
Use this file to understand each phase, re-create the history yourself, or push it.

| Phase | What it adds | Commit message |
|---|---|---|
| 0 | Go module, CLI skeleton (`ia version`, `ia help`), Makefile, .gitignore, license | `phase 0: project foundation, CLI skeleton, Makefile` |
| 1 | Preset JSON format + validator, package-manager command table, 10 built-in presets | `phase 1: preset format, package-manager table, 10 built-in presets` |
| 2 | Scanner: OS, distro, WSL, root/sudo, package managers, installed-tool versions | `phase 2: scanner (OS, distro, WSL, package managers, tool versions)` |
| 3 | Planner: preset + scan -> ordered command plan (sudo, version pinning, skip if satisfied) | `phase 3: planner (preset + scan -> ordered command plan)` |
| 4 | Executor: show plan, dry-run, confirm, run without shell, stop on failure, log, Advisor hook | `phase 4: guarded executor (dry-run, confirm, no-shell runs, logging, advisor hook)` |
| 5 | State file + pip-style commands: install, upgrade, uninstall, list, search, info, scan | `phase 5: pip-style commands (install, upgrade, uninstall, list, search, info, scan) + state file` |
| 6 | Hardening: `ia doctor`, `ia presets validate`, smoke tests, Docker e2e | `phase 6: hardening (doctor, presets validate, smoke tests, docker e2e)` |
| 7 | Release builds, install.sh / install.ps1, checksum-verified `ia upgrade --self`, CI | `phase 7: release builds, one-line installers, verified self-upgrade (ia upgrade --self), CI` |
| 8 | README, preset guide, testing guide, roadmap | `phase 8: documentation` |

## Use the included history

```sh
cd install-anything
git log --oneline            # see the 9 phase commits
git remote add origin https://github.com/Jathin-24/install-anything.git
git push -u origin main
```

## Or start a fresh history yourself (one commit per phase)

Run these as you complete each phase's files:

```sh
git init -b main
git add -A && git commit -m "phase 0: project foundation, CLI skeleton, Makefile"
git add -A && git commit -m "phase 1: preset format, package-manager table, 10 built-in presets"
git add -A && git commit -m "phase 2: scanner (OS, distro, WSL, package managers, tool versions)"
git add -A && git commit -m "phase 3: planner (preset + scan -> ordered command plan)"
git add -A && git commit -m "phase 4: guarded executor (dry-run, confirm, no-shell runs, logging, advisor hook)"
git add -A && git commit -m "phase 5: pip-style commands + state file"
git add -A && git commit -m "phase 6: hardening (doctor, presets validate, smoke tests, docker e2e)"
git add -A && git commit -m "phase 7: release builds, installers, verified self-upgrade, CI"
git add -A && git commit -m "phase 8: documentation"
```

## Walk through any phase

```sh
git checkout <commit>        # e.g. the phase 4 commit hash from git log
go test ./...                # every phase compiles and passes its own tests
git checkout main            # come back
```

## First release

```sh
git tag v0.1.0
git push origin main --tags  # triggers .github/workflows/release.yml
```
