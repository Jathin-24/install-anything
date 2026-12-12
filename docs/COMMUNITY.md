# Community website and recipe workflow

The website is a static application backed by the repository's reviewed catalog. It does not need an account or
database to browse recipes, make a local workspace file, or draft a preset.

## Run the website locally

```sh
cd web
npm ci
npm run dev
```

The site reads the built-in presets and `internal/catalog/index.json` through a generated static data snapshot.
Production builds refresh that snapshot automatically:

```sh
npm run build
npm run lint
```

For Vercel, use `web` as the root directory, `npm run build` as the build command, and `dist` as the output
directory. This repository does not currently deploy automatically.

## User workflow

1. Browse or search a reviewed preset and its upstream project.
2. Copy the `ia install ...` command. The browser only provides instructions; the CLI performs the installation
   locally, shows the package-manager plan, and asks for approval.
3. Use **Workspaces** to choose presets and optional package-manager-supported versions. Download
   `ia.workspace.json` and commit it with the project.
4. Run `ia workspace validate ia.workspace.json`, then `ia workspace install ia.workspace.json`.

Workspaces contain no secrets and are stored by the user in their project. Each tool is planned and confirmed by
the existing executor. An install failure stops the workspace; already completed installs remain recorded in
ia's local state.

## Recipe author workflow

1. Use **Create a template** to draft a data-only preset JSON file.
2. Validate it with `ia presets validate <file>` and inspect its effects with
   `ia install <name> --preset-file <file> --dry-run`.
3. Submit a pull request adding the preset under `internal/preset/builtin/`. If it represents a GitHub project,
   add its repository-to-preset mapping to `internal/catalog/index.json`.
4. CI validates the manifest and catalog reference. A maintainer reviews package IDs and platform support before
   merge. A release is required before the new mapping is included in distributed CLI binaries.

GitHub `CODEOWNERS` requests maintainer review but does not enforce it by itself. Before accepting public
contributions, enable branch protection on `main` and require code-owner approval plus successful Go and website CI.

The `gh:owner/repo` shorthand only resolves repositories in the embedded reviewed catalog. It maps to the
project's package-manager preset; it does not clone/build that repository or run its scripts. The catalog is
compiled into the CLI, so it is not dynamically updated between releases.

## Future hosted service

The initial source of truth is GitHub pull requests. A future account-backed service may add cloud-synced
workspaces, publishing dashboards, notifications, and moderation tools. Keep public recipes and workspace
files portable so cloud sync is optional; do not upload environment inventories or secrets by default.
