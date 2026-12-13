# Install Anything handoff

Updated: 2026-12-13

This note is for the next AI/developer continuing the work. Do not copy secrets into this file or chat.

## Product intent and launch scope

- **Catalog experience:** visitors search a CLI/tool, choose Windows, macOS or Linux, and see the reviewed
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

## Current state

- Branch: `feature/community-presets-roadmap`. The working tree is clean after this session.
- Live website: https://install-anything.vercel.app (Vercel root is `web`).
- The catalog has 13 reviewed presets and 11 GitHub aliases. OpenClaw is **not** verified and must not be added
  without official install sources and package IDs.
- The generated files `web/public/data/presets.json` and `catalog.json` are gitignored; use `git add -f` if a
  catalog change must be committed.
- Production Supabase, Turnstile, Brevo and Vercel settings are **not** verified. `web/.env` may hold secrets.
  Never read, print, copy or commit it; never ask the user to paste secrets into chat.
- No release tag exists yet, so the one-line installers on the site fail until `v0.1.0` is published.

## What is built

Web:
- `/` — hero with the ia install card (OS tabs, no browser redirect), "two ways to install" section, catalog with an
  OS filter and per-OS package IDs, workspaces, local preset drafting, community forms.
- OS detection: the hero install tab defaults to the visitor's system. `/?tools=node,git` opens the workspace builder
  with those tools already selected.
- `/tools/<name>` — shareable reviewed-recipe page with the command and the package ID per OS. Unknown names show a
  request path. `web/vercel.json` rewrites `/tools/*` to `index.html`.
- `/admin` — sign-in, confirmed/unconfirmed state, pagination, sent-today counter (free Brevo limit is 300/day),
  CSV export, send test to an allowlisted address, row removal, and the confirmed launch send.
- Waitlist: `POST /api/waitlist` stores random confirm/unsubscribe tokens and sends one confirmation email.
  `GET /api/confirm?token=` and `GET /api/unsubscribe?token=` return small self-contained pages.
- Dark purple theme across the site, admin and the privacy page. Skip link, live copy notice, violet focus rings.

CLI:
- `ia setup` — first-run check of OS, package managers, sudo, presets, plus next steps. Changes nothing.
- `ia doctor --json` — the doctor report as JSON for bug reports.
- `ia completion bash|zsh|fish|powershell` — completion scripts.

## Checks run in this session

- `cd web && npm run test:api` — 30 of 30 pass (auth, allowlist, pagination, CSV escaping, removal confirmation,
  test-recipient allowlist, confirm/unsubscribe tokens, double opt-in storage, Brevo confirmation mail, send retry).
- `npm run build` — passed. `npm run lint` — 0 warnings, 0 errors.
- `go build ./...` and `go test ./internal/cli` — passed.
- Browser: home (1280 and 390 px), catalog cards, opened install-options panel, Workspaces, Create a template,
  Community, `/admin` sign-in, `/privacy.html`, `/tools/node`, `/tools/openclaw`, `/?tools=node,git`.
- Not checked: a signed-in admin table, a real confirmation email, a real launch send. All need Supabase and Brevo.

## Remaining work before launch

### A. Owner-only steps

1. Publish a release (`git tag v0.1.0 && git push origin v0.1.0`). This enables the installers and
   `ia upgrade --self`.
2. Run all three migrations in Supabase: `20260101000000_public_launch.sql`,
   `20260201000000_admin_announcements.sql`, `20260301000000_waitlist_double_opt_in.sql`.
3. Create the admin user in Supabase Auth, turn public signup off, add the address to `ADMIN_EMAILS`.
4. Create a free Brevo account, verify the sender, set `BREVO_API_KEY`, `WAITLIST_FROM_EMAIL` (and optional
   `WAITLIST_FROM_NAME`) in Vercel. Optional: use Brevo SMTP in Supabase Auth.
5. Set the remaining Vercel variables and redeploy: `VITE_SITE_URL`, `VITE_TURNSTILE_SITE_KEY`,
   `PUBLIC_SITE_ORIGIN`, `SUPABASE_URL`, `SUPABASE_SERVICE_ROLE_KEY`, `SUPABASE_ANON_KEY`, `TURNSTILE_SECRET_KEY`,
   `RATE_LIMIT_SECRET`. Never prefix secrets with `VITE_`.
6. Test in a real browser: join the waitlist, open the confirmation link, press **Send test**, send one real message,
   press send again and confirm zero claims. Remove the test rows.
7. Keep `IA_TELEMETRY_ENDPOINT` in GitHub Actions repository Variables, not Vercel.

### B. Known gaps (next work, not started)

- Signed remote catalog updates, so a recipe change does not need a CLI release.
- macOS and Windows CI jobs; only Ubuntu/apt installs have been tested for real.
- Homebrew, Scoop and winget distribution, plus signed releases, as an alternative to `curl | sh`.
- A "requested recipes" public page, and a quickstart page.
- Admin audit trail, and a split of the large `web/src/App.tsx`.
- A page for install failures that points at `ia.log`.

## Git and deployment constraints

- Do not push or deploy unless the user asks.
- Do not stage unrelated file-mode changes (`scripts/*.sh`, `tests/e2e/*.sh`) or the owner's `web/.gitignore` edits.
- Never send a real campaign during tests. Never ask for passwords or secret keys in chat.

## Decisions

- Brevo is the email provider (free, 300/day). Supabase's built-in sender allows 2 messages per hour and only to
  project team addresses, so it cannot send a launch email.
- Admin access is a manual allowlist; no public signup.
- Canonical origin stays `https://install-anything.vercel.app` unless the owner says a custom domain replaced it.
