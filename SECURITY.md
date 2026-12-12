# Security policy

## Reporting a vulnerability

Please report vulnerabilities through GitHub's private vulnerability reporting for this repository, if enabled.
Otherwise contact the repository owner privately on GitHub. Do not publish exploit details in a public issue
before maintainers have had a chance to investigate.

## Safety boundaries

- Presets and catalog entries are data, not executable scripts.
- The CLI only accepts reviewed GitHub aliases and known package-manager methods.
- The website does not run installation commands or upload machine inventories.
- Public form handlers check same-origin requests, verify Turnstile tokens server-side, validate bounded input,
  and apply database-backed rate limits. Supabase service-role credentials must remain server-only.
- Public intake submissions are private to the project owner. They must never be exposed through anonymous
  database policies or a public API route.
- CLI install telemetry is off by default and sends only the documented minimal event after opt-in. The event
  does not include preset names, system scans, or command output.
- Users should inspect every CLI plan and only approve changes they understand.

A schema-valid community recipe can still select an unsuitable package. Maintainers should review source
ownership, package identifiers, platform behavior, and version changes before publishing it.
