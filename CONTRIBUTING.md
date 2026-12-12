# Contributing

Thank you for helping make developer setup easier to share. Start with a focused issue or pull request and
include the operating systems and package managers you tested.

## Add or improve a preset

1. Add a data-only JSON preset at `internal/preset/builtin/<name>.json`.
2. Include a safe detection probe and package IDs for each supported package manager.
3. If this preset represents a GitHub project, add its reviewed upstream mapping to
   `internal/catalog/index.json`.
4. Run `go test ./...`, `go vet ./...`, and `ia presets validate` for your preset.
5. Add evidence for package names and platform coverage to the pull request.

Do not add shell commands, download-and-execute snippets, credentials, or install hooks to preset data.
Catalog inclusion means the mapping has been reviewed; it does not mean every operating system has been tested
unless the pull request demonstrates that coverage.

## Website and workspace changes

The website lives in `web/`. It creates portable workspace files and local preset drafts; it does not publish
directly to the catalog. Run `npm ci`, `npm run lint`, and `npm run build` from that directory.

## Review and publishing

Catalog changes require maintainer review. The catalog is embedded in the Go binary, so merged catalog changes
become available to CLI users in a published release. Keep version changes explicit and document any deprecated
or withdrawn mapping.
