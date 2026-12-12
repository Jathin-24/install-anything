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

- Start with GitHub as the catalog's public source and review workflow; do not operate a database or central
  service until there is a demonstrated need.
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

### 1. Broaden the stable preset set

Add carefully scoped, commonly requested developer tools (`cmake`, `make`, and `rust`), validate every built-in,
and keep platform package mappings covered by tests. Confirm package names in real distro/package-manager tests
before claiming a platform is production-verified.

### 2. Community catalog MVP

- Define a versioned recipe format with identity, maintainer/repository, release, OS/architecture support,
  dependencies, conflicts, and typed install actions.
- Accept contributions as pull requests. Require schema validation, ownership/source checks, package-name
  validation, reviewer approval, and CI before publication. Publish a clear contribution guide and security
  reporting process.
- Add remote search and an explicit GitHub-qualified install syntax. Cache immutable catalog snapshots and
  report their revision and recipe version.
- Keep arbitrary repository URLs and scripts out of the default install path. Allow local JSON presets for
  experimentation; do not imply that local validation is a security audit.

### 3. Versioned project setup

- Add source-based project recipes only through reviewed build adapters, starting with a small supported set
  such as Go, Node, Python, Rust, and CMake.
- Pin source commits and artifacts; support explicit version selection, compatibility ranges, conflicts, and
  disabled/withdrawn versions.
- Record what `ia` changed so users can inspect state and safely upgrade or remove managed installations.
- Test install, upgrade, failure, and uninstall behavior on supported OS/architecture combinations. Build steps
  that execute upstream code must be called out separately in the approval plan.

### 4. AI assistance and graphical launcher

- Add opt-in, privacy-conscious environment summaries and recommendations. Keep raw inventories local unless a
  user explicitly chooses to share a minimal summary.
- Let AI recommend reviewed recipes or explain failures; require the normal plan review and confirmation before
  any action.
- Build a GUI on the shared planner API, with the same plan preview, prompts, logs, cancellation, and error
  reporting as the CLI.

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
   GitHub-based distribution no longer meets reliability or scale needs.
