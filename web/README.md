# Install Anything community website

This static React/TypeScript site reads its catalog from the Go presets and the reviewed
`internal/catalog/index.json`. It has no account backend and does not execute install commands.

```sh
npm ci
npm run dev
npm run lint
npm run build
```

The build synchronizes catalog data into `public/data/` before bundling. It refreshes the snapshots from the
repository-level `internal/` sources when available and validates the committed snapshots when building with
`web/` as an isolated deployment root. Commit updated `public/data/presets.json` and `public/data/catalog.json`
with catalog changes. For Vercel, set the project root to `web`, the build command to `npm run build`, and the
output directory to `dist`.

The website can browse presets, draft local package-manager presets, and export project workspaces. Publishing
still happens through reviewed GitHub pull requests; see `../docs/COMMUNITY.md`.
