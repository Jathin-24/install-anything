# Install Anything community website

This React/TypeScript site reads its catalog from the Go presets and the reviewed
`internal/catalog/index.json`. It does not execute install commands. Public visitors have no accounts. An
invite-only admin console at `/admin` lists the waitlist and can send a confirmed launch email; see
`../docs/COMMUNITY.md` for provisioning, environment variables, and the test procedure.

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

The admin console is served from the same Vite build (`/admin`); `vercel.json` rewrites that path to
`index.html`. Admin API routes live under `api/admin/` and are not part of the static bundle. `npm run test:api`
covers the mocked admin sign-in, allowlist, pagination, announcement claim, duplicate-safety, and provider-failure
paths.
