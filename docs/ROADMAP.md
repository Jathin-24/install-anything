# Product roadmap

## Product direction

`ia` should make a reviewed developer setup easy to discover and repeat across operating systems. A user should
be able to request a tool or a supported GitHub project, inspect a clear plan, and approve the changes before
anything is installed. Project maintainers should be able to publish versioned setup recipes, and contributors
should be able to propose them through a transparent review process.

The current release is a package-manager installer with data-only presets. It does not install arbitrary GitHub
repositories or run their setup scripts. Keep that boundary explicit until the source-build and trust model below
is implemented and tested.

## Principles and trust model

- Keep GitHub as the catalog's public source and review workflow. A small database-backed API may accept waitlist
  and project requests, but must not become an unreviewed recipe source or require public accounts.
- Community recipes are declarative data, validated by a versioned schema. A schema validator catches mistakes;
  it does not prove that a recipe is safe, so maintainers still review changes.
- Resolve a community request such as `ia install gh:owner/repo@version` only through a reviewed catalog entry.
  Pin catalog revisions, upstream commits, and downloadable artifact checksums; do not trust a mutable branch or
  a repository name as a version.
- Prefer typed operations (package install, pinned source fetch, supported build adapter) over shell scripts.
  Never pass recipe text to a shell. Any build step that can execute project code must be visible in the plan and
  require explicit approval.
- Before approval, show the source and version, exact commands, packages/files affected, network access, required
  privileges, and known restart or configuration changes. Do not silently elevate privileges.
- Track supported, deprecated, disabled, and withdrawn recipe versions explicitly. Check OS, architecture,
  dependency, and conflict constraints before execution; explain incompatibilities rather than guessing.
- Keep system discovery local by default. AI assistance and any upload of machine details must be opt-in, send
  only the minimum required information, and remain advisory. AI output must never bypass recipe validation,
  planning, or user approval.
- A future GUI should use the same planner and executor as the CLI; it must not create a second installation path
  with weaker safety checks.

## Delivery phases

### 1. Local community MVP (implemented)

The CLI includes `cmake`, `make`, and `rust` presets, `ia catalog` commands, reviewed `gh:owner/repo` aliases,
and project-local workspace files. The static website browses presets, exports workspaces, and drafts local
presets. CI builds and lints the website and tests the Go code.

Current boundaries: the catalog is embedded in the binary; changes require a release. GitHub aliases map to
package-manager installs and do not fetch/build upstream source. Website drafts are local downloads, not
published until a maintainer-reviewed pull request is merged. Workspaces are local files without cloud sync.
The website includes waitlist and repository-request endpoints, but they remain unavailable until the owner
configures Vercel, Supabase, Turnstile, and the canonical domain. There is no public account or publisher flow.
CLI install metrics are separately opt-in and off by default. Page-view analytics are not implemented.

### 2. Harden and version the community catalog

- Add immutable catalog snapshots and a safe update mechanism so reviewed recipes can be updated without
  rebuilding the entire CLI for every catalog change.
- Track recipe versions and lifecycle status (active, deprecated, disabled/withdrawn), with compatibility,
  dependency, and conflict metadata.
- Add platform-specific CI/e2e evidence and maintainer controls for quickly disabling a broken mapping.
- Keep GitHub pull requests as the publication workflow; add a website-assisted PR submission flow after
  authorization and abuse-control requirements are designed.

### 3. Versioned project setup

- Add source-based project recipes only through reviewed build adapters, starting with a small supported set
  such as Go, Node, Python, Rust, and CMake. Current GitHub aliases only select package-manager presets.
- Pin source commits and artifacts; support exact versions, compatibility ranges, conflicts, and disabled or
  withdrawn versions.
- Record what `ia` changed so users can inspect state and safely upgrade or remove managed installations.
- Test install, upgrade, failure, and uninstall behavior on supported OS/architecture combinations. Build steps
  that execute upstream code must be called out separately in the approval plan.

### 4. Cloud workspaces and publisher accounts (future)

- Add an account-backed service and database only when private/cloud-synced workspaces and author dashboards are
  ready to ship. Keep the public catalog GitHub-reviewable and workspace files exportable.
- Use GitHub OAuth for publisher identity and PR creation; do not store long-lived user tokens in the browser or
  upload system inventory/secrets by default.
- Add moderation, abuse controls, audit history, data export/deletion, backups, and operational monitoring.

### 5. AI assistance and launcher integration (deferred)

- Add opt-in, privacy-conscious environment summaries and recommendations. The current build has no AI provider.
- Let AI recommend reviewed recipes or explain failures; require the normal plan review and confirmation before
  any action. AI output must never become an arbitrary command.
- The current website is a catalog and workspace builder, not a local installer. A future desktop app or
  explicitly consented browser-to-CLI handoff can use the shared planner/executor.

## Production readiness gates

Before calling the community installer production-ready:

1. Version and document the recipe schema; reject unknown or invalid fields and add adversarial input tests.
2. Verify repository ownership and pinned release/source identity; make catalog changes reviewable and auditable.
3. Test recipes in isolated CI environments for every claimed platform, and provide maintainers a way to disable
   a broken or unsafe recipe quickly.
4. Make execution plans complete and understandable, use argument-list process execution rather than a shell,
   and require explicit consent for privileged or code-executing steps.
5. Test cancellation, partial failure, retries, upgrade/downgrade, and uninstall; never report success after an
   incomplete operation.
6. Publish checksummed (and, when key management is in place, signed) releases; document support policy,
   deprecation, security reports, and recovery steps.
7. Keep the catalog usable without sending telemetry or system inventory to a server. Add a hosted API only if
   GitHub-based distribution no longer meets reliability or scale needs; public intake APIs must remain
   independent from catalog publication.
8. Configure and exercise the public intake in a real Vercel/Supabase/Turnstile deployment, verify owner-only
   access and deletion/retention procedures, and publish the privacy/contact policy before announcing it.
9. Add and verify website page-view analytics only after the owner approves an integration and its disclosure;
   never report unique-user counts from the anonymous CLI install-action events.
