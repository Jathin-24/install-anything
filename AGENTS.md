# Notes for AI tools and new contributors

Read `HANDOFF.md` first. It holds the full state, the open steps and the
conventions. This file is only the short version.

## Ground rules

- Only reviewed recipe data is installable. Do not add a package ID, a
  repository clone or an upstream install script without a checked source.
- No public signup, no user accounts, no marketplace. Admin access is a manual
  allowlist.
- Waitlist mail is double opt-in and every message has an unsubscribe link.
- Never read `web/.env` or `web/.env.local`. Never put a secret in chat, a
  commit or a doc.
- Do not push to `main`, deploy, publish a release or send mail unless the
  owner asks.

## Checks before you say a change works

```sh
cd web && npm run lint && npm run typecheck && npm run test:api && npm run build
go vet ./... && go build ./... && go test ./...
```

For a UI change, start `cd web && npm run dev` and look at the page.

## Deploy

The Vercel project is not linked to GitHub, so a push does not deploy.

```sh
cd web && vercel --prod --yes
```

Releases are tags: `git tag v0.1.x <commit> && git push origin v0.1.x`.

## Where things are

- CLI: `internal/cli/cmd_*.go`
- Recipes: `presets/`, served to the site as `web/public/data/presets.json`
  (tracked with `git add -f`)
- Site pages: `web/src/*.tsx`; routes are chosen in `web/src/main.tsx`
- Server: `web/api/*.ts` with shared code in `web/api/_lib/`
- Database: `web/supabase/migrations/*.sql`
- Work that is left: section 4 of `HANDOFF.md`
