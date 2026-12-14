# ia - Install Anything

`ia` installs and manages everyday developer tools with simple, pip-style commands.
It looks at your machine first, picks the right package manager (apt, dnf, pacman,
zypper, apk, Homebrew, winget, Chocolatey, Scoop, npm), shows you the exact commands,
and only runs them after you say yes.

```
ia install git            # install a preset
ia install node@20        # pin a version (where the package manager allows it)
ia list                   # what ia installed
ia search editor          # find presets
ia info docker            # what a preset does on each platform
ia upgrade git            # upgrade one tool
ia upgrade --all          # upgrade everything ia installed
ia upgrade --self         # upgrade ia itself (checksum-verified)
ia uninstall git
ia undo                   # remove the last tool ia installed
ia setup                  # first-run guide: what you have, what is missing, what to run next
ia doctor                 # check this machine, ia's health, and its PATH
ia doctor --json          # the same report as JSON, for bug reports and scripts
ia doctor --fix-state     # repair a damaged list file (backs up the old one first)
ia doctor --fix-path      # put ia's folder on PATH (Windows User PATH, or shell file on Mac/Linux)
ia status                 # installed / not installed for every tool, host + WSL + Docker
ia completion bash        # shell completion (bash, zsh, fish, powershell)
ia scan --json            # what ia detects (OS, distro, WSL, package managers)
ia telemetry status       # optional install metrics are off by default
```

Useful flags: `--dry-run` (show the plan only), `--yes` (skip the question),
`--via brew` (force a package manager), `--preset-file my.json` (use your own preset),
`--in wsl|docker` (install inside WSL or a Docker container), `--distro NAME` (pick a WSL distro by name, or set `IA_WSL_DISTRO`),
`--refresh` (Docker only: delete the old `ia-<tool>` container and start fresh), `--no-retry` (network failures are retried once by default).

## Launch status (beta)

`ia` is in beta. It is ready for early users. It is not ready for a "works everywhere" claim.

Verified by a real install (not only unit tests):
- Windows 10 x64: one-line install, `doctor`, `doctor --fix-path`, `install`, `undo`.
- Ubuntu and Debian-based Docker containers: real installs and upgrades.
- Clean one-line install on Windows, Ubuntu and macOS on every push.

Not verified by a real install yet:
- macOS Homebrew installs.
- dnf, pacman, zypper and apk.
- Windows winget/Chocolatey/Scoop installs, until the CI job below is green.

Every push now runs a real `winget` install on a Windows runner and a real
Homebrew install on a macOS runner. A final `gate` job fails the whole run if
any job is cancelled or never starts, so a cancelled job cannot pass as green.

There is no code signing yet. Windows SmartScreen and macOS Gatekeeper may warn
once. The installers tell you what to do.

## Supported platforms

| Platform | Package managers used |
|---|---|
| Linux (Debian/Ubuntu, Fedora, Arch, openSUSE, Alpine) | apt, dnf, pacman, zypper, apk (+ Linuxbrew) |
| WSL (Ubuntu etc.) | same as Linux - tools install inside the Linux distro |
| macOS (Intel + Apple Silicon) | Homebrew |
| Windows (native) | winget, Chocolatey, Scoop |
| Any OS, npm tools | npm (needs Node.js 18 or newer; `ia install node` adds it) |
| Other Unix | needs Homebrew; `ia doctor` tells you what is missing |

Native binaries are built for linux/darwin/windows on amd64 and arm64.

## Install ia

**Linux / macOS / WSL**
```sh
curl -fsSL https://raw.githubusercontent.com/Jathin-24/install-anything/main/scripts/install.sh | sh
```
**Windows (PowerShell)**
```powershell
irm https://raw.githubusercontent.com/Jathin-24/install-anything/main/scripts/install.ps1 | iex
```
After the install, `ia` is in a folder that may not be on your PATH in the
terminal you already have open. Open a new terminal, or refresh this one:

```powershell
# Windows: refresh PATH in the current window
$env:Path = [Environment]::GetEnvironmentVariable("Path","User") + ";" + [Environment]::GetEnvironmentVariable("Path","Machine")
```
```sh
# Linux, macOS, WSL: refresh PATH in the current shell
export PATH="$HOME/.local/bin:$PATH"
```

**From source (needs Go 1.22+)**
```sh
go install github.com/Jathin-24/install-anything/cmd/ia@latest
```
The installers download a release binary and verify its SHA-256 against `checksums.txt`
before installing anything. After that, `ia upgrade --self` keeps it current, like `pip install -U pip`.
A DNS or proxy failure during download now gets a plain fix hint (check internet, check `HTTPS_PROXY`), and a network failure is retried once; use `--no-retry` to stop that.
Set `IA_NO_UPDATE_CHECK=1` to stop the once-a-day "update available" note. On Windows the installer clears the downloaded-file flag after the checksum check; if Windows SmartScreen or antivirus still warns, check it names `ia.exe`, then choose Run anyway. On macOS, if Gatekeeper blocks ia, allow it in System Settings > Privacy & Security; ia never removes that warning for you.

> The installers and `ia upgrade --self` read GitHub Releases, so they work only after you
> publish a release (see "Publish a release" below).

## What you need on your machine

- **Nothing** to run `ia` (it is one static binary).
- **Linux/WSL:** `sudo` (or run as root) - apt/dnf/etc. need admin rights; ia asks for your password through sudo.
- **macOS:** [Homebrew](https://brew.sh).
- **Windows:** winget (built into Windows 11 / current Windows 10) or Scoop or Chocolatey (Chocolatey needs an Administrator terminal).
- **To build/develop:** Go 1.22+, git, make. **For the multi-distro tests:** Docker.

## How it stays safe

- Presets are **data, not scripts**: a preset can only name packages for known package managers. It cannot contain shell commands.
- Commands run as argument lists, **never through a shell**, so a package name can't inject anything. Names starting with `-` are rejected.
- You see the full plan first. Nothing runs without confirmation (or `--yes`).
- `--dry-run` shows the plan and changes nothing.
- Every command run is logged to `ia.log` in ia's config folder (`ia presets dir` shows the neighbouring path).
- Self-upgrade refuses to install a binary unless its checksum is listed and matches.
- If a step fails, ia stops there, shows the output, and exits non-zero. It does not auto-rollback in v1; package managers are transactional per command, and `ia uninstall <tool>` undoes an install.

## Your own presets

Put a `.json` file in ia's presets folder (`ia presets dir`) or pass `--preset-file`. See `docs/PRESETS.md`
and `examples/presets/bat.json`. Check one with `ia presets validate my.json`.

## Community website and catalog

The community website at `web/` lets people browse reviewed recipes, create project workspaces, draft data-only
local presets, join a launch waitlist, and request a repository recipe. Every reviewed tool also has its own page
at `/tools/<name>`, and a workspace can be shared as `/?tools=node,git`. A quickstart at `/quickstart`
shows the install steps for each system, `/help` covers common install failures, and `/requested` lists the
tools people asked for and their review status.
The waitlist uses double opt-in: a visitor confirms the address by email, and every launch message has a
one-click unsubscribe link. The owner console at `/admin` reads the list, exports a CSV, removes a row, checks the
daily send count, and sends a test message. Public forms do not create accounts or
publish recipes; submissions are reviewed by the maintainer. The intake API requires owner-configured Vercel,
Supabase, and Turnstile settings. See [docs/COMMUNITY.md](docs/COMMUNITY.md) before deploying.
`ia install gh:owner/repo` works only for mappings in the reviewed catalog embedded in the CLI. It installs
through the mapped package manager; it does not clone or run the repository's scripts.

```sh
ia catalog list
ia install gh:nodejs/node --dry-run
ia workspace init student-tools
# Add tools in the website or edit the generated file, then:
ia workspace validate ia.workspace.json
ia workspace install ia.workspace.json --dry-run
```

Run the website locally with `cd web; npm ci; npm run dev`. The Vite server runs the static UI; use Vercel's
local development server to exercise API routes. See [docs/COMMUNITY.md](docs/COMMUNITY.md) for environment
setup, privacy, moderation, and deployment. The app has no public accounts, hosted recipe publishing,
page-view analytics, dynamic catalog updates, source-build recipes, AI, or direct browser-to-CLI installation.
These limits are tracked in the [roadmap](docs/ROADMAP.md).

## Where ia keeps things

`~/.config/ia` on Linux, `~/Library/Application Support/ia` on macOS, `%AppData%\ia` on Windows
(override with the `IA_HOME` environment variable): `state.json` (what ia installed; one record per tool per place: host, WSL, Docker), `ia.log`,
`telemetry.json` (only after opt-in), and `presets/`.

## Test it

```sh
make test                      # unit + integration tests (any OS with Go)
cd web && npm run test:api     # mocked public intake and telemetry API tests
scripts/smoke-test.sh          # safe command checks on the built binary
scripts/smoke-test.sh --real   # also really installs, upgrades and removes jq
tests/e2e/docker-e2e.sh        # real installs on Ubuntu, Debian, Fedora, Alpine, Arch, openSUSE (Docker)
```
Windows: `.\scripts\smoke-test.ps1` (add `-Real` for a real jq install). Details in `docs/TESTING.md`.
CI also runs a real `winget` install (`scripts/smoke-test.ps1 -Real`) and a real
Homebrew install (`scripts/smoke-test.sh --real`) on every push, plus a `gate` job
that fails the run when a job is cancelled or skipped.

## Publish a release (enables the one-line installers and `ia upgrade --self`)

```sh
git remote add origin https://github.com/Jathin-24/install-anything.git
git push -u origin main
git tag v0.1.0 && git push origin v0.1.0     # the release workflow builds and uploads every binary + checksums.txt
```
If you use a different GitHub account/repo name, change `Repo` in `internal/version/version.go`,
the module path in `go.mod`, and the URLs in this README and the two installer scripts.

## Project layout

```
cmd/ia/                 entry point
internal/cli/           commands (one file per command)
internal/preset/        preset format, validation, 13 built-in presets (builtin/*.json)
internal/pkgmgr/        how each package manager is driven
internal/scanner/       machine + installed-tool detection
internal/planner/       preset + scan -> ordered command plan
internal/executor/      confirm, run without a shell, log; Advisor hook for v2
internal/state/         what ia installed
internal/selfupdate/    checksum-verified self-upgrade
scripts/  tests/e2e/    installers, release build, smoke + Docker tests
web/                    catalog browser, workspace builder, and local preset authoring UI
docs/                   PRESETS.md, TESTING.md, ROADMAP.md
```

## If something goes wrong

- Wrong word? `ia` suggests the right command (for example `instal` -> `install`).
- List file damaged? Run `ia doctor --fix-state`. It saves a copy of the old file, starts a clean list, then `ia status --adopt` tracks tools already on the PC.
- Tool installed but not seen? Run `ia status`. It says installed, not installed, or not on PATH yet, for host, WSL, and Docker.

## Known limits of v1

- Real installs were verified on Ubuntu/apt. The macOS (brew), Windows (winget/choco/scoop), dnf, pacman, zypper and apk
  command paths are unit-tested and built for every platform, but package names for those managers should be confirmed
  with `tests/e2e/docker-e2e.sh` (Linux) and `scripts/smoke-test.* --real` on your own Mac/Windows machine.
- Version pinning works only where the package manager supports it (Homebrew `name@major` packages, winget, Chocolatey).
- The website's GitHub aliases install mapped packages; they do not build a repository from source.
- The community catalog is embedded in CLI releases and needs a new release to distribute changes.
- Workspaces and custom templates are local files; no cloud sync, AI integration, or website account system exists yet.
- See `docs/ROADMAP.md` for the planned hosted registry, source-build adapters, AI, and GUI integration.
