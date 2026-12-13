# Community website and recipe workflow

The catalog, workspace builder, and local preset authoring UI are static. Public waitlist and repository-request
forms use Vercel serverless functions and Supabase only after the owner configures the services below. Visitors
can browse, draft, and submit requests without an account; there is no public signup, login, or hosted recipe
publishing.

## Run the website locally

```sh
cd web
npm ci
npm run dev
```

The site reads the built-in presets and `internal/catalog/index.json` through a generated static data snapshot.
Production builds refresh that snapshot and SEO metadata automatically:

```sh
npm run build
npm run lint
npm run typecheck
npm run test:api
```

`npm run dev` serves the static UI only; it does not emulate Vercel functions. Use `vercel dev` with local
environment variables to test the forms against a non-production Supabase project.

## Production setup (owner only)

No domain, Supabase project, Turnstile keys, or Vercel project credentials are stored in this repository. Do not
announce the forms as live until each step is configured and a production smoke test succeeds.

1. **Create Supabase project.** In its SQL Editor, run
   `web/supabase/migrations/20260101000000_public_launch.sql`, then
   `web/supabase/migrations/20260201000000_admin_announcements.sql`. They create the waitlist,
   repository-request, install-event, and rate-limit tables plus the per-recipient announcement tracking and
   atomic claim/lease functions. Both migrations are idempotent, so rerun the full file if an earlier attempt
   stopped. Row-level security is enabled and public `anon`/`authenticated` access is revoked. Do not add
   public `SELECT` policies. The API uses the service-role key server-side.
2. **Create Cloudflare Turnstile site keys.** Allow the exact production hostname and, if needed, a separate local
   development hostname. The site key is public; the secret key is server-only.
3. **Import the GitHub repository into Vercel.** Set root directory to `web`, framework to Vite, build command to
   `npm run build`, output directory to `dist`, and use Node 22 or later. The build validates the committed
   `web/public/data/` catalog snapshots because repository-level `internal/` sources are outside this root.
   Refresh and commit those snapshots with catalog changes. Vercel detects the `api/` functions and `vercel.json`
   security headers from this root.
4. **Attach the production domain in Vercel.** Choose one canonical HTTPS origin and redirect any alternate
   `www`/apex hostname to it. Set these Vercel environment variables for Production (and Preview only if using
   isolated preview secrets):

   | Variable | Scope | Value |
   |---|---|---|
   | `VITE_SITE_URL` | Build-time, public | Canonical origin, e.g. `https://example.com` (no path) |
   | `VITE_TURNSTILE_SITE_KEY` | Build-time, public | Turnstile site key |
   | `PUBLIC_SITE_ORIGIN` | Server-only | The exact same canonical HTTPS origin |
   | `SUPABASE_URL` | Server-only | Supabase project URL |
   | `SUPABASE_SERVICE_ROLE_KEY` | Server-only secret | Supabase service-role key; never prefix with `VITE_` |
   | `TURNSTILE_SECRET_KEY` | Server-only secret | Turnstile secret key |
   | `RATE_LIMIT_SECRET` | Server-only secret | At least 32 random characters; generate, for example, with `node -e "console.log(require('crypto').randomBytes(32).toString('hex'))"` |
   | `SUPABASE_ANON_KEY` | Server-only (public value) | Supabase anon/publishable key; used by the admin sign-in endpoint only |
   | `ADMIN_EMAILS` | Server-only | Comma-separated allowlist of admin email addresses. Never add `VITE_` |
   | `BREVO_API_KEY` | Server-only secret | Brevo API key (free plan, 300 emails/day); never prefix with `VITE_` |
   | `WAITLIST_FROM_EMAIL` | Server-only | Verified Brevo sender address, e.g. `launch@yourdomain` |
   | `WAITLIST_FROM_NAME` | Server-only | Optional sender name, e.g. `Install Anything` |

   A production build fails if `VITE_SITE_URL` is absent, preventing a deploy with missing canonical links.
   Never commit `.env.local`; `web/.env.example` contains placeholders only.
5. **Deploy and smoke-test.** Submit a waitlist entry with a test address, verify it in the private Supabase
   dashboard, submit a test repository request, then remove the test rows. Check bad-origin, missing-consent,
   expired-challenge, and rate-limit responses. Verify secrets do not appear in client bundles or logs.
6. **Enable CLI install metrics for future releases (optional).** In GitHub repository Settings → Secrets and
   variables → Actions → Variables, set `IA_TELEMETRY_ENDPOINT` to
   `https://<canonical-domain>/api/telemetry`. The release workflow embeds it in new binaries. Publish a new
   release after setting it. Without this variable, `ia telemetry enable` is unavailable; telemetry is always
   off by default and existing binaries do not start sending data.

The GitHub CLI and Vercel CLI are not required for users of the deployed site. The owner can use the Vercel
dashboard and GitHub Actions release workflow. This documentation does not prove a deployment: confirm the
migrations, environment variables, Turnstile, and admin sign-in in the live project.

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

The CLI also supports `ia uninstall <preset>`, `ia upgrade <preset>`, `ia upgrade --all`, and
`ia upgrade --self`. The executor displays the commands and asks for approval unless the user passes `--yes`.
Installers and self-upgrade verify release checksums.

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

## Public intake and moderation

- The **Community** page offers a launch waitlist and a public GitHub repository request form. It creates no user
  account and gives no submitter publishing privileges.
- The waitlist stores normalized email, optional name/role, consent version, and consent timestamp. It is used
  only for a launch notice. Repository requests store the GitHub URL, project name, description, and optional
  contact email only when the submitter explicitly authorizes a reply.
- Form submissions require exact same-origin checks, server-verified Turnstile, a honeypot, bounded input, and
  atomic database-backed per-network rate limits. Raw addresses are not written to the application tables;
  rate-limit keys are HMACs using the server-only secret and expire. Hosting providers still process ordinary
  network metadata.
- Public forms never send email. Only the confirmed admin action in the console can send the launch email. It
  goes to waitlist rows with recorded consent only, one message per recipient, so no recipient sees another
  address. Repository requests are reviewed in the console or the private Supabase dashboard. The owner then
  verifies upstream install instructions and opens/merges a reviewed catalog pull request. Never publish an
  unreviewed request automatically.
- Delete waitlist/contact details when they are no longer needed. Install-event rows are retained for 13 months;
  expired rate-limit rows are pruned on API activity. Set a scheduled cleanup if the API can remain idle for
  long periods.

## Admin waitlist console

The console is at `/admin`. It is invite-only. The URL is not the security boundary: every admin API validates the
Supabase access token server-side and checks the `ADMIN_EMAILS` allowlist. A client-side role flag is never trusted.

### Provision the admin account (owner only)

1. In Supabase Dashboard → Authentication → Users, create the admin user with the same address you put in
   `ADMIN_EMAILS`. Do not enable public signup.
2. In Authentication → Providers → Email, turn off "Allow new users to sign up". Keep email confirmations on.
3. Run the later migration `web/supabase/migrations/20260301000000_waitlist_double_opt_in.sql` too. It adds the
   confirmation and unsubscribe tokens, and it makes the claim function return confirmed rows only.
4. Create a free Brevo account, verify one sender address, and create an API key. Brevo rejects sends from an
   unverified sender. Put the verified address in `WAITLIST_FROM_EMAIL`.
5. Optional but recommended: add the free Brevo SMTP relay (`smtp-relay.brevo.com`, port 587, SMTP user and SMTP
   key) under Supabase → Authentication → Emails → SMTP Settings. Supabase's built-in email sender only reaches
   your own team addresses and allows 2 messages per hour, so it cannot deliver real sign-in mail at launch.
6. Set `SUPABASE_ANON_KEY`, `ADMIN_EMAILS`, `BREVO_API_KEY`, `WAITLIST_FROM_EMAIL`, and optionally
   `WAITLIST_FROM_NAME` in Vercel, then redeploy.
7. Open `/admin`, sign in, and confirm the waitlist loads. Press **Send test** to mail your own admin address.
   Do not send a real campaign until you mean to.

### Sending the launch email

- Write an optional subject and message, tick the confirmation box, and press **Send launch email**. Nothing is sent
  on deploy or automatically.
- A visitor joins with one confirmation email. Only a row with `confirmed_at` set and `unsubscribed_at` empty is
  ever claimed, so an address that never confirms receives no launch mail.
- Every message carries a one-click unsubscribe link (`/api/unsubscribe?token=...`). The console also shows the
  count sent today, because the free Brevo plan stops at 300 per day.
- **Export CSV** downloads confirmed rows. **Remove** deletes one row after a confirmation prompt.
- The server claims a batch of consented recipients with `claim_waitlist_announcement` (`for update skip locked`),
  sends one Brevo message per recipient, then records the result with `finish_waitlist_announcement`.
- A recipient is marked `sent` only after a successful provider response, and is never claimed again. A failed send
  is marked `failed` with a short error and can be retried by the next run. A stale `sending` lease (a crashed run)
  is retried after ten minutes.
- One run handles up to 50 recipients. The result panel says when more recipients remain; press the button again.
- The footer states why the person receives the message and how to ask for deletion. Do not remove it.

### Test the admin flow before launch

```sh
cd web
npm run test:api   # mocked Supabase Auth/REST and Brevo responses, no real sends
```

Then use a non-production Supabase project: create a test admin user, add a test waitlist row with your own address,
set `WAITLIST_FROM_EMAIL` to a verified test sender, send once, and confirm the row becomes `sent`. Press send again
and confirm zero messages are claimed. Simulate a failure with an invalid `BREVO_API_KEY` to see `failed`, restore
the key, and confirm the retry sends once. Remove the test rows afterwards. Never send a real campaign during tests.

Brevo's free plan sends up to 300 emails per day, so one 50-recipient run fits easily. A run stops at 50 recipients;
press the button again for the rest.

## Metrics and privacy

The optional CLI metric counts successful `ia install` actions, including installs performed through a workspace.
It stores a random event ID, CLI version, OS, architecture, and server timestamp. It does not store a user/device
ID, preset name/version, email, scan result, or command output. Repeated installs are repeated actions, not unique
users. `ia telemetry status` reports the local setting; `ia telemetry enable` and `ia telemetry disable` control
it. The endpoint receives network metadata at the transport layer; only a keyed hash is stored for rate limits.

Website page-view analytics are not wired into the site yet. Do not claim that page-view or unique-visitor
metrics are available until an approved analytics integration has been added and tested. Vercel deployment
usage/requests are available in the Vercel dashboard but are not a substitute for privacy-reviewed page analytics.
See the public [privacy page](../web/public/privacy.html) for the current data description.

After opting-in users begin sending events, the owner can inspect aggregate install actions in Supabase SQL
Editor. These queries are private owner-only operations:

```sql
select count(*) as successful_install_actions
from public.install_events;

select date_trunc('day', created_at)::date as day, count(*) as install_actions
from public.install_events
group by day
order by day desc;

select os, arch, count(*) as install_actions
from public.install_events
group by os, arch
order by install_actions desc;

select status, count(*) as requests
from public.repository_requests
group by status;
```

These are action counts, not people or devices. The app deliberately has no public metrics endpoint.

## Future hosted service

GitHub pull requests remain the source of truth for recipes. A future invite-only account service may add
cloud-synced workspaces, publishing dashboards, notifications, and moderation tools. Keep public recipes and
workspace files portable so cloud sync is optional; do not upload environment inventories or secrets by default.
If creator accounts are added, use admin-issued, single-use invitations or magic links, least-privilege roles,
audit history, and immediate revocation. Never email reusable passwords or bypass maintainer review.
