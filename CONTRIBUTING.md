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

## Branch, commit, and pull request protocol

1. Search for an existing issue, then branch from `main` using `feat/<short-name>`, `fix/<short-name>`,
   `docs/<short-name>`, or `test/<short-name>`. Do not work directly on `main`.
2. Use a short Conventional Commit subject, such as `feat(catalog): add reviewed bun preset` or
   `fix(api): reject cross-origin requests`. Keep each commit to one coherent change.
3. Push your branch and open a pull request against `main`. Link the issue, describe user-visible behavior,
   list tests and platforms run, and call out migration, security, or privacy impact.
4. Complete the pull request checklist and respond to maintainer review. Do not merge your own recipe or label
   it verified; a maintainer makes that decision.
5. A maintainer merges reviewed catalog changes and publishes a release when ready. The CLI's embedded catalog
   changes only when a new release is built.

Issues should include clear reproduction steps, expected and actual behavior, `ia version`, and relevant
OS/package-manager details. Remove usernames, home-directory paths, tokens, and private information from logs.
Feature requests should explain the user need and a testable acceptance condition. Use the private process in
[SECURITY.md](./SECURITY.md) for vulnerability reports.

## Public intake and release controls

The website's public waitlist and project-request forms do not create accounts or publish recipes. They are
available only after the owner configures Vercel, Supabase, and Turnstile as described in
[docs/COMMUNITY.md](./docs/COMMUNITY.md). Keep the Supabase service-role key and Turnstile secret in Vercel's
server-only environment; never put them in a `VITE_*` variable or commit them.

GitHub `CODEOWNERS` requests maintainer review but does not enforce it. The repository owner should enable branch
protection on `main`, require code-owner approval and successful CI, and restrict release-tag creation.

## Website/API validation

Run `npm ci`, `npm run lint`, `npm run typecheck`, `npm run test:api`, and `npm run build` from `web/`.
API tests use mocked provider calls and do not require production credentials.
