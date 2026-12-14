# Writing presets

A preset is one JSON file. It says how to **detect** a tool and which **package** provides it on each package manager.
It cannot run scripts - that is what keeps presets safe to share.

```json
{
  "schema": 1,
  "name": "bat",
  "description": "A cat clone with syntax highlighting",
  "homepage": "https://github.com/sharkdp/bat",
  "tags": ["cli"],
  "detect": [
    { "command": ["bat", "--version"], "version_regex": "bat (\\d+(?:\\.\\d+)+)" },
    { "command": ["batcat", "--version"], "version_regex": "bat (\\d+(?:\\.\\d+)+)" }
  ],
  "methods": [
    { "manager": "apt", "packages": ["bat"], "notes": "On Debian/Ubuntu the command is called batcat." },
    { "manager": "brew", "packages": ["bat"] },
    { "manager": "winget", "packages": ["sharkdp.bat"] }
  ]
}
```

## Fields

| Field | Meaning |
|---|---|
| `schema` | Always `1`. |
| `name` | Lowercase letters, digits, `.` `_` `-`. This is what users type. |
| `description` | One line shown in `ia search`. |
| `detect` | Probes tried in order. `command` is a bare program name + args. `version_regex` needs one capture group (default: first dotted number). A probe that fails to run means "not installed". |
| `methods` | One entry per package manager, **in order of preference**. The first one available on the machine wins (`--via` overrides). |
| `methods[].manager` | `apt` `dnf` `pacman` `zypper` `apk` `brew` `winget` `choco` `scoop` `npm` |
| `methods[].packages` | Package names (winget: package IDs). Letters, digits, `+ . _ : @ = / -`, must not start with `-`. |
| `methods[].os` | Optional: `["darwin"]` etc. Use for Homebrew casks, which only work on macOS. |
| `methods[].cask` | `true` for a Homebrew cask. |
| `methods[].version_packages` | Used when the user asks for `@version`; may contain `{version}` and `{major}`, e.g. `["node@{major}"]`. |
| `methods[].notes` | Shown in the plan (post-install advice, caveats). |

Unknown fields are rejected, so typos are caught. Validate with:

```sh
ia presets validate my-preset.json
ia install bat --preset-file my-preset.json --dry-run
```

## Adding a built-in preset

1. Add `internal/preset/builtin/<name>.json` (file name must equal the preset name).
2. `go test ./...` - tests check every built-in preset is valid and can be planned on at least one platform.
3. Test on real machines: `tests/e2e/docker-e2e.sh` (edit `tests/e2e/inside.sh` to use your tool) and `scripts/smoke-test.* --real`.
4. Commit: `git add -A && git commit -m "preset: add <name>"`.

Finding package names: `apt search <x>`, `brew search <x>`, `winget search <x>`, `scoop search <x>`, https://repology.org.

The website can draft a local preset, but publication is still a pull-request workflow. Add proposed built-ins
as data-only JSON and request maintainer review; they select packages from supported package managers and
cannot contain install scripts. GitHub project mappings are added separately to `internal/catalog/index.json`.
See [COMMUNITY.md](COMMUNITY.md) for the full contribution workflow and [ROADMAP.md](ROADMAP.md) for future
hosted publishing and source-build support.
