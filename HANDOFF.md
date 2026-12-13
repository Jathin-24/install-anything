# Install Anything handoff

Updated: 2026-12-12

This note is for the next AI/developer continuing the current work. Do not copy secrets into this file or chat.

## Product intent and launch scope

- **Catalog experience:** visitors search for a CLI/tool, choose/filter by Windows, macOS, or Linux, and see the reviewed package-manager method and package IDs for each supported OS. The site explains that `ia` selects a matching method and shows the exact execution plan locally before approval.
- **Trust boundary:** only reviewed preset data is installable. Do not guess package IDs, clone arbitrary repositories, or run upstream install scripts. A project not in the catalog must be requested, verified against original/official sources, added as a preset/catalog mapping, reviewed, and released.
- **Current launch accounts:** no public signup, login, recipe publishing, or creator accounts. Visitors can browse, draft a local template, request a recipe, and join the launch waitlist.
- **Admin:** one or more allowlisted admin emails sign in at `/admin`, view the paginated waitlist, and explicitly trigger a launch email. Admin users are manually provisioned in Supabase Auth; public signup must stay disabled.
- **Waitlist email:** send only to records with explicit email consent. Sending is an intentional admin action, not a deploy side effect. Per-recipient state tracks success/failure, and retries never email a successful recipient twice.
- **AI/system detection:** not implemented. Do not advertise it as live.

## Current state

- Branch: `feature/community-presets-roadmap`.
- Live website: https://install-anything.vercel.app
- The catalog shows reviewed recipes only; OpenClaw is **not** a verified preset and must not be added without official install sources and package IDs.
- Vercel uses `web` as the isolated root. The catalog generator falls back to committed JSON snapshots when repository-level `internal/` is missing. `web/public/data/presets.json` and `catalog.json` are gitignored and need `git add -f` when committing.
- Supabase migration `20260101000000_public_launch.sql` no longer grants sequences for UUID-backed tables. Whether the corrected SQL ran in the production project is still unverified.
- Production environment variables, Turnstile, Supabase Auth, and Brevo are **not** independently verified. `web/.env` may hold secrets. Never read, print, copy, or commit its values; never ask the user to paste secrets in chat.

## Work completed in this session

1. `web/src/App.tsx` and `web/src/App.css`: OS filter plus per-OS install details (manager support intersected with preset `os`), an empty state with a "Request a project recipe" path to the Community form, and a catalog-note link to the same form.
2. `web/api/_lib/admin.ts`: bearer-token parsing, server-side Supabase Auth validation, `ADMIN_EMAILS` allowlist, Supabase REST helper, query parsing.
3. `web/api/admin/login.ts`: password sign-in through Supabase Auth, allowlist check before and after sign-in, DB-backed rate limit (10/hour), same-origin check.
4. `web/api/admin/session.ts` and `web/api/admin/waitlist.ts`: token check and paginated waitlist read with consent/created/sent state.
5. `web/api/admin/announce.ts`: confirmed admin send through the Brevo email API (free plan, 300 emails/day), up to 50 recipients per run, sequential per-recipient delivery, atomic claim, per-recipient result, retry of failures only, no resend of successful rows.
6. `web/supabase/migrations/20260201000000_admin_announcements.sql`: announcement status/lease/attempts/error columns, `claim_waitlist_announcement`, `finish_waitlist_announcement`, service-role-only grants.
7. `web/src/Admin.tsx`, `web/src/admin.css`, `web/src/main.tsx`: `/admin` console with sign-in, waitlist table, pagination, confirmed announcement form, result summary, sign-out. `web/vercel.json` rewrites `/admin` to `index.html`.
8. `web/api/_lib/admin.test.mjs` (mocked Supabase Auth/REST and Brevo) added to `npm run test:api`; `docs/COMMUNITY.md`, `web/README.md`, and `web/public/privacy.html` updated for the admin console, provisioning, sender verification, consent, and test procedure.
9. `HANDOFF.md`: this note.

## Validation performed

- `cd web && npm run test:api` — all 25 tests pass, including missing/invalid token, non-allowlisted account, public access denied, pagination, confirmation required, consented claim only, duplicate-safety, provider failure, and retry.
- `npm run build` — passed (typecheck, catalog sync, Vite build, SEO generation).
- `npm run lint` — passed (0 warnings, 0 errors).
- The `/admin` page and the new OS filter were **not** viewed in a browser. Start `npm run dev` and open `/admin` to check layout; sign-in cannot work without Supabase Auth and the admin env vars.
- Production Supabase migrations, Turnstile, Auth, Brevo, and Vercel variables were not checked or changed.

## Remaining work and acceptance criteria

### A. Verify production state (needs owner access)

- Run both Supabase migrations in the intended project and confirm the columns/RPCs exist.
- Create the admin user manually in Supabase Auth, disable public signup, add the same address to `ADMIN_EMAILS`.
- Set `SUPABASE_ANON_KEY`, `ADMIN_EMAILS`, `BREVO_API_KEY`, `WAITLIST_FROM_EMAIL` (and optional `WAITLIST_FROM_NAME`) in Vercel; redeploy.
- Verify one Brevo sender address. Optional: set the Brevo SMTP relay as Supabase custom SMTP so Auth mail is not limited to 2 messages/hour and team addresses. Test Turnstile in a normal browser, submit one controlled waitlist row, confirm `/admin` shows it, send one test message to your own address, then confirm a second run claims zero. Remove test rows.
- Full variable list: `VITE_SITE_URL`, `VITE_TURNSTILE_SITE_KEY`, `PUBLIC_SITE_ORIGIN`, `SUPABASE_URL`, `SUPABASE_SERVICE_ROLE_KEY`, `TURNSTILE_SECRET_KEY`, `RATE_LIMIT_SECRET`, plus the admin variables above. Never prefix secrets with `VITE_`.
- `IA_TELEMETRY_ENDPOINT` belongs in GitHub Actions repository Variables, not Vercel.

### B. Optional catalog follow-ups

- Add an unavailable-recipe page beyond the current empty state if the request form needs its own URL.
- Add OpenClaw only after verifying its canonical upstream and official package IDs for each reviewed manager.

## Git and deployment constraints

- Do not push or deploy without the user requesting it.
- Do not stage unrelated file-mode changes (`scripts/*.sh`, `tests/e2e/*.sh`) or the user's `web/.gitignore` additions.
- Generated data stays ignored; force-add only when a catalog change is committed:

  ```sh
  git add -f web/public/data/presets.json web/public/data/catalog.json
  ```

## Decisions and when to ask

- Brevo is the email provider for the admin-triggered launch update and for Supabase Auth SMTP. It is free at 300 emails/day, and does not need a credit card. Supabase's own built-in sender cannot send a launch email: it allows 2 messages per hour and only to the project team's addresses.
- Default to a manually provisioned admin allowlist, no public signup.
- Canonical origin stays `https://install-anything.vercel.app` unless the user says a custom domain replaced it.
- Never ask for passwords, Supabase service-role keys, Turnstile secrets, or Brevo keys in chat. Ask the user to set them in the provider dashboard or CLI prompt.
- Send no real campaign during tests.
