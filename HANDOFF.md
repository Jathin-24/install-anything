# Install Anything — project handoff

Last updated: 2026-12-13. Written for the next person or AI tool that opens this
repository. Read this file first. It says what is done, what is left, how to
check the work, and what must not be touched.

Repository: https://github.com/Jathin-24/install-anything
Live site: https://install-anything.vercel.app
Latest release: https://github.com/Jathin-24/install-anything/releases/tag/v0.1.2

---

## 1. What the product is

`ia` is a command-line tool that installs developer tools from reviewed
recipes. A recipe is a checked list of package IDs for each operating system.
`ia` picks one method for the machine, prints the exact commands, and waits for
approval before it runs anything.

The website is the catalog, the request form and the launch waitlist.

Rules that must not change:

- Only reviewed preset data is installable. Never guess a package ID, never run
  an upstream install script, never clone a repository to install from it.
- No public signup, no user accounts, no creator marketplace. Visitors browse,
  draft a template locally, request a recipe, and join the waitlist.
- Admin access is a manual allowlist. Admin users are created by hand in
  Supabase Auth, and public signup stays off.
- Waitlist mail is double opt-in. Only confirmed rows are mailed. Every message
  has a one-click unsubscribe link.
- Secrets never go into chat, commits or this file. Never read `web/.env` or
  `web/.env.local`.
- Do not push to `main`, deploy, publish a release, or run a real email campaign
  unless the owner asks.

## 2. Layout

```
cmd/ia/                  CLI entry point
internal/cli/            one cmd_*.go file per command
internal/preset/         recipe loading and validation
internal/planner/        turns a recipe + machine scan into a command plan
internal/pkgmgr/         per-manager command templates (apt, brew, winget, ...)
internal/executor/       runs a plan, logs it, asks for approval
internal/scanner/        finds installed tools, OS, package managers
internal/state/          state.json: what ia installed (`ia list`)
internal/selfupdate/     `ia upgrade --self`
internal/telemetry/      opt-in install counter
internal/workspace/      local template drafts
web/                     the Astro-free React site (Vite + TypeScript)
web/api/                 Vercel functions (TypeScript, no framework)
web/api/_lib/            shared server helpers
web/src/                 React pages
web/public/data/         generated catalog JSON (tracked with `git add -f`)
web/supabase/migrations/ database migrations
scripts/                 installers, build-dist, smoke test
tests/e2e/               Docker end-to-end test
.github/workflows/       ci.yml, release.yml
```

Pages and routes:

| Path | File | What it does |
| --- | --- | --- |
| `/` | `web/src/App.tsx` | hero, catalog, workspaces, template drafting, community forms |
| `/tools/<name>` | `web/src/ToolPage.tsx` | one reviewed recipe: command and package IDs per OS |
| `/quickstart` | `web/src/Pages.tsx` | install ia, then install a tool (4 steps per OS) |
| `/help` | `web/src/Pages.tsx` | what to do when an install fails |
| `/requested` | `web/src/Pages.tsx` | public list of requested tools and their review status |
| `/admin` | `web/src/Admin.tsx` | waitlist console (sign-in required) |
| `/privacy.html` | `web/public/privacy.html` | privacy notice |
| `/api/waitlist` | `web/api/waitlist.ts` | join the waitlist (double opt-in mail) |
| `/api/confirm`, `/api/unsubscribe` | `web/api/confirm.ts`, `web/api/unsubscribe.ts` | token pages, one shared handler |
| `GET /api/repository-requests` | `web/api/repository-requests.ts` | public list of requested tools, no contact data |
| `POST /api/repository-requests` | `web/api/repository-requests.ts` | submit a request (Turnstile + rate limit) |
| `/api/admin/*` | `web/api/admin/*.ts` | login, waitlist page, export, remove, test, announce |

`web/vercel.json` rewrites every SPA route to `index.html` and sets the security
headers, including a content security policy.

## 3. State of the work, 2026-12-13

### Done and checked

| Item | Evidence |
| --- | --- |
| Release pipeline | Tag `v0.1.2` built 6 binaries, `install.sh`, `install.ps1` and `checksums.txt` in 91 s. The Windows binary reports `ia 0.1.2 (commit 8c05095, windows/amd64)`. |
| Downloads work | Downloaded the Windows binary from `releases/latest`: `ia 0.1.1 (commit 01e6dfe, windows/amd64)`; `ia doctor --json` returned a report; `ia upgrade --self` said "ia is up to date". |
| macOS binaries run on macOS 26 | Both darwin binaries in v0.1.1 and v0.1.2 contain the `LC_UUID` load command (checked by reading the Mach-O load commands). v0.1.0 did not, so it can be refused. |
| Site is live | `/`, `/admin`, `/tools/node`, `/tools/git`, `/quickstart`, `/help`, `/requested`, `/privacy.html` return 200 on the production domain; the sitemap lists 5 pages. |
| Requested-tools API | `GET /api/repository-requests` returns `{"requests":[]}` with HTTP 200 from the live database. The same path still rejects a bad POST with HTTP 400. |
| Catalog | 13 reviewed recipes served from `/data/presets.json`. |
| Tool pages | Shareable recipe pages with a per-OS method list and a request path for unknown tools. |
| Catalog filter | Starts on the visitor's operating system. |
| Waitlist | Double opt-in, confirm and unsubscribe token pages, unsubscribe footer, `status`/`attempts` tracking, 300-a-day guard. |
| Admin console | Sign-in, confirmed chip, pagination, sent-today count, CSV export, row removal, test send, launch send. |
| CLI | `ia setup`, `ia doctor --json`, `ia completion bash|zsh|fish|powershell`, `ia list`, `ia upgrade --all`, `ia upgrade --self`. |
| Install state bug | `ia install <tool>` on a machine that already has the tool used to print "already installed" and record nothing. Fixed: it records the tool with the method that would have installed it, but a dry run still changes nothing. Verified here: `ia list` shows `git 2.56.0 winget`; `ia install git --dry-run` leaves the list empty. |
| Contrast | Every text pair on the site reaches at least 4.5:1 (checked 13 pairs, lowest 5.47:1). |
| npm audit | `npm audit --omit=dev` reports 0 vulnerabilities. |
| CI macOS job | Read the cause of the "missing LC_UUID" crash: Go 1.22 does not emit `LC_UUID`, macOS 26 refuses the binary. Workflows now use Go 1.25. |
| CI distro job | The six Docker runs failed with "jq still installed" after `ia uninstall jq`. Cause: the shell caches the deleted `jq` path, and `command -v` returned the stale path. The test now runs `jq --version` in a subshell and clears the cache; the product never had this bug. |

### Owner steps still open (blocking a real mail test)

Done by the owner on 2026-12-13: `SUPABASE_ANON_KEY` and `BREVO_API_KEY` added
to Vercel production, the admin user `23jr1a05a4@gmail.com` created in Supabase
Auth and confirmed, public signup turned off, site redeployed. Checked after
the redeploy: `POST /api/admin/login` with no body returns HTTP 400 (it passes
the setup check), and `POST /api/waitlist` with no bot token returns HTTP 400,
not the 503 “Confirmation email is not configured yet”. So both keys are read
by the live functions. A wrong Brevo key would still pass this check and fail
only when mail is sent.

Still open:

1. Confirm the sender address `23jr1a05a4@gmail.com` is verified in Brevo
   (Senders → the address, or verify a domain).
2. One real test: join the waitlist, open the confirmation mail, check the row
   in `/admin`, press **Send test**, send one real message, press send again and
   confirm zero claims. Then remove the test rows.

Already set in Vercel production: `VITE_SITE_URL`, `VITE_TURNSTILE_SITE_KEY`,
`PUBLIC_SITE_ORIGIN` (exactly `https://install-anything.vercel.app`),
`SUPABASE_URL`, `SUPABASE_SERVICE_ROLE_KEY`, `TURNSTILE_SECRET_KEY`,
`RATE_LIMIT_SECRET`, `IA_TELEMETRY_ENDPOINT`, `WAITLIST_FROM_NAME`,
`ADMIN_EMAILS`, `WAITLIST_FROM_EMAIL`.

Production Supabase has all three migrations applied: every column of
`waitlist_submissions` (including `confirm_token`, `confirmed_at`,
`unsubscribe_token`, `unsubscribed_at`) and the functions
`claim_waitlist_announcement`, `finish_waitlist_announcement` and
`consume_public_rate_limit` exist.

## 4. Not done

These need the owner. Everything else that can be done without a secret,
an account or a paid plan is done.

1. **A real mail test is still open (owner step).** The keys are in Vercel, the
   admin user exists and is confirmed, and the site is redeployed (section 3).
   What no check has proved: the Brevo key is valid, the sender is verified in
   Brevo, and a real message reaches an inbox. Join, confirm, press **Send
   test**, then send one real message. Only the owner can do this.
3. **The requested list is empty.** The page and `GET /api/repository-requests`
   are live and return `{"requests":[]}`. A row appears only after a real
   community request, which needs working Brevo and Turnstile settings.
4. **Signed releases** need a signing key held only by the owner.
5. **Homebrew, Scoop and winget packages** each need an owner account and a
   published manifest.
6. **`vercel git connect`** turns on deploys on push and needs the owner in the
   browser. Until then `cd web && vercel --prod --yes` is the deploy.

### Code work we chose not to do now

1. **"Tell me when `<tool>` is available".** Needs one column or table, a
   migration, a mail template, and a free serverless function slot. Vercel gives
   12 and the project has 12. First merge the seven admin routes into one
   dynamic route (`web/api/admin/[action].ts`).
2. **Admin audit trail.** A new migration (`admin_events`), one insert helper,
   and a table in the console. Blocked by the same 12-function limit.
3. **macOS and Windows real-install jobs in CI.** `ci.yml` now passes on all
   three systems for Go tests, the web build and the Linux smoke and Docker
   tests. A real install of jq on macOS and Windows runners is still missing.
4. **Page counter.** Needs an analytics choice and a privacy update. Not
   started on purpose: adding analytics now would break the privacy notice.
5. **Split `web/src/App.tsx`** (543 lines, four tabs). Safe but touches every
   visual state, so only do it with a browser check of all tabs afterwards.
6. **Interest capture on tool pages.** `/tools/<missing>` shows a request link.
   It could submit the name straight into the form.
7. **Maintainer status change from `/admin`.** A row in `repository_requests`
   can be moved to `reviewing` or `accepted` only in the Supabase table editor
   today. Needs one admin function, so merge the admin routes first.

## 5. How to check your work

Front end:

```sh
cd web
npm run lint        # oxlint, must be 0 warnings
npm run typecheck   # tsc -b
npm run test:api    # 30 node tests over the server helpers
npm run build       # generate catalog, tsc, vite build, SEO files
```

Go:

```sh
go vet ./...
go build ./...
go test ./...
```

Real install test on Linux or WSL (installs and removes jq):

```sh
scripts/smoke-test.sh --real
```

Docker test over six distros (needs a running Docker daemon):

```sh
tests/e2e/docker-e2e.sh
tests/e2e/docker-e2e.sh ubuntu:24.04   # one image
```

Browser check: start `cd web && npm run dev` (Vite prints the port, usually
4180) and open `/`, `/quickstart`, `/requested`, `/help`, `/tools/node`,
`/admin`, `/?tools=node,git`.

Secrets are not needed for any of the commands above. API tests replace the
environment variables with fakes.

## 6. Deploy and release

The Vercel project is **not linked to GitHub**. A push does not start a build.

```sh
cd web && vercel --prod --yes      # deploy the site
```

Optional one-time fix: `cd web && vercel git connect` turns on deploys on push.

A release is a pushed tag. The workflow runs the Go tests, builds the six
binaries with Go 1.25, and creates the release:

```sh
git tag v0.1.2 <commit>
git push origin v0.1.2
```

`scripts/install.sh` and `scripts/install.ps1` download from
`releases/latest`, so a new release reaches users at once.

## 7. Conventions

- Language: user-facing text is short, in simple English, active voice.
- Code style: TypeScript without a UI framework beyond React; one shared helper
  instead of copied code; comment the reason, not the mechanics.
- Server code: `web/api/_lib/http.ts` (origin, body, rate limit, Turnstile),
  `web/api/_lib/supabase.ts` (one request helper), `web/api/_lib/admin.ts`
  (bearer token, auth check, allowlist), `web/api/_lib/tokenPage.ts` (shared
  confirm and unsubscribe page).
- Colors: dark purple theme. Tokens live in `web/src/index.css`; check a new
  pair at 4.5:1 before you ship it.
- Generated files: `web/public/data/*.json` are ignored by git. If the catalog
  changes, commit them with `git add -f`.
- Do not stage file-mode changes in `scripts/*.sh` or `tests/e2e/*.sh`, and do
  not stage the owner's `web/.gitignore` edits.

## 8. Decisions

- Brevo sends the mail (free plan, 300 a day). Supabase's built-in sender allows
  2 messages an hour and only to team addresses, so it cannot send a launch
  message.
- Double opt-in, not a single checkbox. A row can only be claimed when
  `confirmed_at is not null` and `unsubscribed_at is null`.
- The waitlist checks the mail configuration **before** it saves a row, so a
  person never gets a row that cannot be confirmed.
- Admin access is a manual allowlist in `ADMIN_EMAILS`; the console signs in
  with the Supabase anon key.
- Tool pages are a client route (`/tools/<name>`) behind a Vercel rewrite, not a
  build-time page, so a new recipe needs no rebuild.
- One canonical origin: `https://install-anything.vercel.app`. A custom domain
  means changing `PUBLIC_SITE_ORIGIN` and `VITE_SITE_URL`, then redeploying.
- **The Vercel Hobby plan allows 12 serverless functions and the project uses
  all 12.** `web/api/*.ts` plus `web/api/admin/*.ts` are the functions. A new
  endpoint will fail the deploy with "No more than 12 Serverless Functions".
  Add a method to an existing function, or first merge the seven admin routes
  into one dynamic route (`web/api/admin/[action].ts`).

## 9. Design and Cloudflare mail round (2026-12-13)

Done and committed in this round; not yet deployed until the migration runs.

- Admin routes merged into one function `web/api/admin/[action].ts`
  (login, session, waitlist, export, remove, test, announce, tools).
  The project now uses 6 functions, under the Hobby limit of 12.
  The old seven admin files are deleted. `admin.test.mjs` now calls the
  merged handler.
- Fonts: self-hosted variable fonts (Figtree sans, Newsreader serif headings
  weight 350, JetBrains Mono). Anthropic's own fonts are proprietary, so these
  free look-alikes are used.
- Logo: download arrow into a tray on a dark purple rounded square
  (`web/src/Logo.tsx`, `web/public/favicon.svg`).
- Tool logos: official Simple Icons (CC0) via jsDelivr for most tools;
  jq, ripgrep and VS Code use clean letter tiles. An uploaded image wins.
- Admin tool editor (`/admin` > "Tools on the website"): upload an image
  file (PNG/JPG/GIF/WebP/SVG under 900 KB), or paste an https image link,
  edit description and the displayed command, or hide a tool. Edits are in
  the `tool_overrides` table. The displayed command is words only; real
  package IDs stay in the reviewed preset files and cannot be changed in the
  admin. Public list: `GET /api/repository-requests?tools=1` (a path suffix does not route to the function on Vercel); it returns an
  empty list until the migration is applied, so the site works before it.
- Mail: Cloudflare Email Sending is tried first, Brevo is the fallback
  (`web/api/_lib/email.ts`). Owner setup is still open (see below).

Owner steps still open:

1. Run `web/supabase/migrations/20260401000000_tool_overrides.sql` in the
   Supabase SQL Editor. Exact behaviour until then: the public site shows
   default logos and works; Admin > Tools save fails with 404 (table
   missing).
2. Cloudflare mail (optional, needs a domain on Cloudflare DNS):
   Dashboard > Compute > Email Service > Email Sending > Onboard Domain
   (adds SPF/DKIM/DMARC records). Sending to arbitrary addresses needs
   Workers Paid. Then create an API token with Email Sending permission,
   add `CLOUDFLARE_API_TOKEN` and `CLOUDFLARE_ACCOUNT_ID` in Vercel, set
   `WAITLIST_FROM_EMAIL` to an address on that domain, and redeploy.
3. One real mail test: join > confirm mail > Admin send test > one real
   send > second send shows zero claims.

## 10. Launch fixes (2026-12-13, evening)

- Cloudflare mail payload fixed: `from`/`to` are now objects
  (`{address,name}` / `[{address}]`), not strings. Live logs showed
  `email.sending.error.email.invalid` and Brevo `401 Key not found`.
- Brevo key is invalid. Cloudflare is the only working path, and the sender
  matters more than the domain: `WAITLIST_FROM_EMAIL` must be an address on
  the onboarded Cloudflare sending domain (e.g. `hello@<domain>`). A Gmail
  sender is always rejected. The user has a subdomain on Cloudflare DNS
  connected to Vercel as a website domain only, which does not send mail.
- Waitlist and repository-request limits raised from 3 to 10 per hour per IP.
  This stops the false "Too many submissions" during testing.
- Admin-created tools (`tool_overrides` rows with no built-in preset) now
  appear as catalog cards and get a tool page with their saved command.
  Before this fix an override with a new name had no card and no page.
- Owner domain: main domain is `aquaries.dev` (spelled with an "a", not
  "aqueries"). Site subdomain `install-anything.aquaries.dev` is live on
  Vercel (200). `aquaries.dev` has Cloudflare mail MX records. Vercel
  production now has `WAITLIST_FROM_EMAIL=hello@aquaries.dev`,
  `PUBLIC_SITE_ORIGIN=https://install-anything.aquaries.dev`, and
  `VITE_SITE_URL=https://install-anything.aquaries.dev`; redeployed.
  A real mail delivery is still not confirmed; next step is one admin
  Send test to the owner address.
- Mail root cause (2026-12-13 late): Cloudflare returns `403
  email.sending.error.email.sending_disabled` (code 10203). Public DNS has
  no `cf-bounce.aquaries.dev` MX/SPF/DKIM or `_dmarc` record, so the domain
  is not onboarded for sending. Brevo returns `401 ... unrecognised IP`
  (server IP changes) and previously `401 Key not found`. Redis/API tests
  pass because tests set no Cloudflare vars and use mocked Brevo. Fix path:
  owner onboards `aquaries.dev` in Cloudflare Email Sending, verifies own
  address as a destination if on Workers Free, then one admin test mail.
  The "authorize this IP" prompt is Brevo only; do not authorize server IPs.
  The browser never holds mail keys; keys stay in Vercel server settings.
- Owner onboarded `install-anything.aquaries.dev` (not the apex) for
  Cloudflare Email Sending: Enabled / Configured. DNS now shows
  `cf-bounce.install-anything.aquaries.dev` MX + SPF, DMARC on the
  subdomain. `WAITLIST_FROM_EMAIL` changed to
  `hello@install-anything.aquaries.dev` and redeployed. A real delivery is
  still unconfirmed; next step is one admin Send test. If it fails with a
  plan restriction, verify the owner address as a destination address or
  move to Workers Paid.
- Owner verified their Gmail as a Cloudflare destination address. A real
  waitlist join in the browser then returned the success message ("Check
  your email..."), and no new error appeared in the live logs. Confirmation
  mail works to verified destinations. Sending to arbitrary waitlist
  addresses still needs Workers Paid; until then only verified addresses
  receive mail. Brave/IP prompt is Brevo noise and is ignored.
- Owner chose Brevo for launch (free, sends to any person). Code now tries
  Brevo first, Cloudflare as fallback. The old Brevo key is dead ("Key not
  found", then IP blocks). Owner must create a new API key in Brevo, replace
  BREVO_API_KEY in Vercel, and authenticate aquaries.dev in Brevo (Brevo
  DKIM TXT record). Brevo "unrecognised IP" comes from Vercel server IPs;
  Brevo docs say IP whitelist is not required for server/CLI calls, only for
  the browser playground - if it recurs, authorize the IP from the Brevo
  email once. Sender stays hello@install-anything.aquaries.dev.
- 2026-12-13 test after owner said sender+key done: live log at 14:23:45
  shows Brevo `401 Key not found`, then Cloudflare recipient_plan_restricted
  for the new test address (expected on free plan). So the new Brevo key is
  NOT live in Vercel yet, or the old key was edited in place. Vercel env list
  still shows BREVO_API_KEY created 4h ago. Owner must replace the value in
  Vercel with a freshly created key, then redeploy and retest.
- Premium launch pass (Dec 2026): new filled-arrow logo on a violet
  gradient squircle (Logo.tsx + favicon + social card), italic-serif
  wordmark "install anything", layered hero glow, glass install panel,
  gradient pill buttons, glass cards, launch closing band with the logo,
  premium polish on tool/quickstart/help/admin pages. Checked: lint 0,
  typecheck pass, build pass, screenshots at desktop + tool page.
  Mail unchanged (Brevo first). Rate-limit window reset pending for the
  final live waitlist test.
