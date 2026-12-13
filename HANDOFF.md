# Install Anything handoff

Updated: 2026-12-13

This note is for the next AI/developer continuing the work. Do not copy secrets into this file or chat.

## Product intent and launch scope

- **Catalog experience:** visitors search for a CLI/tool, choose Windows, macOS or Linux, and see the reviewed
  package-manager method and package IDs for each supported OS. The site says that `ia` selects a matching method
  and shows the plan locally before approval.
- **Trust boundary:** only reviewed preset data is installable. Do not guess package IDs, clone arbitrary
  repositories, or run upstream install scripts. Unknown projects go through the request form and a maintainer review.
- **Accounts:** no public signup, login, recipe publishing or creator accounts. Visitors browse, draft a local
  template, request a recipe, and join the launch waitlist.
- **Admin:** allowlisted admin emails sign in at `/admin`, read the waitlist, export it, remove rows, and send the
  launch email or a test. Admin users are created manually in Supabase Auth; public signup must stay off.
- **Waitlist email:** double opt-in and one-click unsubscribe. Only confirmed rows are ever mailed. Per-recipient
  state tracks success/failure, and successful recipients are never claimed again.
- **AI/system detection:** not implemented. Do not advertise it as live.

## Current state (checked 2026-12-13)

- `main` is at `d77d315` and `feature/community-presets-roadmap` is the same commit. Production serves the new
  site: `https://install-anything.vercel.app`, `/admin`, `/tools/node` and `/tools/git` all return 200.
- The Vercel project is **not linked to GitHub**. A push does not start a build. Deploy by hand (see below).
  Connecting Git once fixes this: `cd web && vercel git connect`.
- `PUBLIC_SITE_ORIGIN` was set to a different origin, so every waitlist post returned 403. It is now exactly
  `https://install-anything.vercel.app`. The next missing item is the Brevo key: a post now stops at
  "Confirmation email is not configured yet" (503) before it saves a row, which is the intended guard.
- Release **v0.1.1** is the latest release, from tag `v0.1.1` at commit `01e6dfe`. Assets: `ia_linux_amd64`,
  `ia_linux_arm64`, `ia_darwin_amd64`, `ia_darwin_arm64`, `ia_windows_amd64.exe`, `ia_windows_arm64.exe`,
  `install.sh`, `install.ps1`, `checksums.txt`.
- Both macOS binaries in v0.1.1 contain the `LC_UUID` load command, so macOS 26 runs them. The v0.1.0 macOS
  binaries had no `LC_UUID` (built with Go 1.22) and macOS 26 can refuse them. The workflows now use Go 1.25.
- The released Windows binary was downloaded and run here: `ia version` printed
  `ia 0.1.1 (commit 01e6dfe, windows/amd64)`. v0.1.0 was also checked: checksum matched, `ia doctor --json`
  returned a report, and `ia upgrade --self` said "ia is up to date". The installer and self-upgrade work.
- Fixed in v0.1.1: `ia install <tool>` on a machine that already has the tool printed "already installed" and
  never recorded it, so `ia list` stayed empty and `ia upgrade`/`ia uninstall` ignored it. It is recorded now, with
  the method that would have installed it.
- Known failing check: the `e2e-distros` job fails on all six images with "jq still installed" after
  `ia uninstall jq`, although the package manager log shows the removal. This failed the same way before v0.1.1 and
  has never passed on `main`. It needs a machine with Docker to debug. The same removal passes in `smoke-linux`.
- The production Supabase project has every column and RPC from all three migrations (`confirm_token`,
  `confirmed_at`, `unsubscribe_token`, `unsubscribed_at`, `claim_waitlist_announcement`,
  `finish_waitlist_announcement`, `consume_public_rate_limit`). Checked by reading the project schema.
- Vercel production variables already set: `VITE_SITE_URL`, `VITE_TURNSTILE_SITE_KEY`, `PUBLIC_SITE_ORIGIN`,
  `SUPABASE_URL`, `SUPABASE_SERVICE_ROLE_KEY`, `TURNSTILE_SECRET_KEY`, `RATE_LIMIT_SECRET`,
  `IA_TELEMETRY_ENDPOINT`, `WAITLIST_FROM_NAME`, `ADMIN_EMAILS`, `WAITLIST_FROM_EMAIL`.
- Still missing in Vercel: `SUPABASE_ANON_KEY` and `BREVO_API_KEY`. Without them the admin console cannot sign in
  and the waitlist cannot send the confirmation mail. A waitlist post now stops at "Confirmation email is not
  configured yet" before it saves a row, which is the intended guard.
- Generated files `web/public/data/presets.json` and `catalog.json` are tracked with `git add -f`, so a Vercel build
  of `web/` alone still has the catalog.
- No release signing (cosign or minisign) yet. Checksums are published, but not signed.
- `web/.env` and `web/.env.local` may hold secrets. Never read, print, copy or commit them; never ask the user to
  paste secrets into chat.

## What is built

Web:
- `/` — hero with the ia install card (OS tabs, no browser redirect), "two ways to install" section, catalog with an
  OS filter that starts on the visitor's system, workspaces, local preset drafting, community forms.
- `/?tools=node,git` opens the workspace builder with those tools already selected.
- `/tools/<name>` — shareable reviewed-recipe page with the command and the package ID per OS. Unknown names show a
  request path. `web/vercel.json` rewrites `/tools/*` to `index.html`.
- `/admin` — sign-in, confirmed/unconfirmed state, pagination, sent-today counter (free Brevo limit is 300/day),
  CSV export, send test to an allowlisted address, row removal, and the confirmed launch send.
- Waitlist: `POST /api/waitlist` stores random confirm/unsubscribe tokens and sends one confirmation email.
  `GET /api/confirm?token=` and `GET /api/unsubscribe?token=` share one handler (`web/api/_lib/tokenPage.ts`).
- Dark purple theme across the site, admin and the privacy page. Skip link, live copy notice, violet focus rings.

CLI:
- `ia setup` — first-run check of OS, package managers, sudo, presets, plus next steps. Changes nothing.
- `ia doctor --json` — the doctor report as JSON for bug reports.
- `ia completion bash|zsh|fish|powershell` — completion scripts.

Server code layout:
- `web/api/_lib/supabase.ts` — project URL check and the service-role request helper (one copy).
- `web/api/_lib/tokenPage.ts` — the shared confirm/unsubscribe handler.
- `web/api/_lib/http.ts` — origin, JSON body, rate limit, Turnstile, insert.
- `web/api/_lib/admin.ts` — bearer token, Supabase Auth check, allowlist, query params.

## Checks run

- `cd web && npm run lint` — 0 warnings, 0 errors.
- `npm run test:api` — 30 of 30 pass.
- `npm run build` — passed.
- `go build ./...` and `go test ./...` — passed.
- Browser: home (1280 and 390 px), catalog cards, install panel, Workspaces, Create a template, Community,
  `/admin` sign-in, `/privacy.html`, `/tools/node`, `/tools/openclaw`, `/?tools=node,git`, and the catalog filter
  starting on Windows.
- Not checked: a signed-in admin table, a real confirmation email, a real launch send. They need the missing
  Vercel values.

## Remaining work before launch

1. **Move `main` to the feature branch** so Vercel builds the new site. Confirm this first; it publishes the site.
2. **Add the two keys:** `SUPABASE_ANON_KEY` (public key from Supabase, Settings → API) and `BREVO_API_KEY` (create
   a key with Transactional email → All, not "Restricted" with no permissions). `ADMIN_EMAILS`
   (`23jr1a05a4@gmail.com`), `WAITLIST_FROM_EMAIL` (same address) and `WAITLIST_FROM_NAME` are already set.
   Redeploy after the keys are set: `cd web && vercel --prod --yes`.
3. **Create the admin user** in Supabase Auth, turn public signup off, and use the same address in `ADMIN_EMAILS`.
4. **One real test:** join the waitlist, open the confirmation mail, check the row in `/admin`, press **Send test**,
   send one real message, press send again and confirm zero claims. Remove the test rows.
5. Optional: add Brevo SMTP to Supabase Auth, so sign-in mail is not limited to 2 messages per hour.

## Not started (next work)

- A `/requested` page that lists asked-for tools and their review status.
- "Tell me when `<tool>` is available" interest capture.
- Signed catalog snapshots for `ia catalog update`.
- macOS and Windows CI install jobs, and a "tested on" line per recipe.
- Homebrew, Scoop and winget packages, and signed releases.
- Quickstart page, "install failed" help page, admin audit trail, split of `App.tsx`, `npm audit` and CSP in CI.

## How to deploy the site

```sh
cd web && vercel --prod --yes
```

This uploads `web/` with the project settings and builds it on Vercel. Env changes need this command too.

## Git and deployment constraints

- Do not push to `main` or deploy unless the user asks.
- Do not stage unrelated file-mode changes (`scripts/*.sh`, `tests/e2e/*.sh`) or the owner's `web/.gitignore` edits.
- Never send a real campaign during tests. Never ask for passwords or secret keys in chat.

## Decisions

- Brevo is the email provider (free, 300/day). Supabase's built-in sender allows 2 messages per hour and only to
  project team addresses, so it cannot send a launch email.
- Admin access is a manual allowlist; no public signup.
- Canonical origin stays `https://install-anything.vercel.app` unless the owner says a custom domain replaced it.
