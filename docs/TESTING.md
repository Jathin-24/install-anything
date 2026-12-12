# Testing ia

## 1. Automated tests (any OS, needs Go 1.22+)
```sh
make test        # or: go test ./...
make vet
```
What they cover: preset validation (including malicious presets), package-manager command tables for all 9 managers,
machine detection for fake Ubuntu/WSL/Alpine/macOS/Windows hosts, planning (sudo, version pinning, skipping what is
installed), the executor (dry-run, confirmation, stop-on-failure, logging, no-shell execution), the state file
(including corruption), self-upgrade (good checksum, bad checksum, missing checksum, up-to-date, dev build), and the
full command lifecycle (install -> list -> upgrade -> uninstall) against a fake host.

## 2. Smoke test of the built binary
```sh
scripts/smoke-test.sh            # Linux / macOS / WSL - safe, installs nothing
scripts/smoke-test.sh --real     # also installs, upgrades and removes jq for real
.\scripts\smoke-test.ps1         # Windows PowerShell
.\scripts\smoke-test.ps1 -Real   # real jq install via winget/scoop/choco
```
It uses a temporary `IA_HOME`, so your real state is untouched. Expect `N passed, 0 failed`.

## 3. Real installs on many Linux distributions (needs Docker)
```sh
tests/e2e/docker-e2e.sh                 # Ubuntu, Debian, Fedora, Alpine, Arch, openSUSE
tests/e2e/docker-e2e.sh fedora:40       # one distro
```
Each container runs `ia install jq`, checks it runs, upgrades, uninstalls and verifies it is gone.
If a distro fails, the output shows which package-manager command failed - usually a package name to fix in a preset.

## 4. Manual checks worth doing once
```sh
ia doctor                       # every line should be [ok] (or an understandable [warn])
ia install git --dry-run        # shows the plan, runs nothing
ia install jq                   # asks for confirmation, then installs
ia list ; ia upgrade --all ; ia uninstall jq
ia upgrade --self --check       # after you publish a release
```

## 5. Testing self-upgrade before publishing
Build two versions with `VERSION=0.1.0 scripts/build-dist.sh` and `VERSION=0.2.0 ...`, serve the newer `dist/` plus a
fake `/repos/<owner>/<repo>/releases/latest` JSON from a local web server, and point ia at it with
`IA_API_BASE=http://127.0.0.1:PORT ia upgrade --self`. The unit tests in `internal/selfupdate` do exactly this.
