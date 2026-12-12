export type Validation<T> =
  | { ok: true; value: T }
  | { ok: false; error: string }

export type WaitlistSubmission = {
  email: string
  name: string | null
  role: string | null
  turnstileToken: string
}

export type RepositoryRequest = {
  repositoryUrl: string
  projectName: string
  description: string
  contactEmail: string | null
  contactConsent: boolean
  turnstileToken: string
}

export type InstallEvent = {
  eventId: string
  cliVersion: string
  os: string
  arch: string
}

function record(value: unknown): Record<string, unknown> | null {
  return value !== null && typeof value === 'object' && !Array.isArray(value)
    ? value as Record<string, unknown>
    : null
}

function containsControlCharacters(value: string): boolean {
  return Array.from(value).some((character) => {
    const code = character.charCodeAt(0)
    return code <= 8 || code === 11 || code === 12 || (code >= 14 && code <= 31) || code === 127
  })
}

function text(value: unknown, maximum: number): string | null {
  if (typeof value !== 'string') return null
  const normalized = value.trim()
  if (!normalized || normalized.length > maximum || containsControlCharacters(normalized)) return null
  return normalized
}

function email(value: unknown, optional: boolean): string | null | undefined {
  if (optional && (value === undefined || value === null || value === '')) return null
  const normalized = text(value, 254)?.toLowerCase()
  const pattern = /^[^\s@]+@[a-z0-9](?:[a-z0-9-]*[a-z0-9])?(?:\.[a-z0-9](?:[a-z0-9-]*[a-z0-9])?)+$/
  if (!normalized || !pattern.test(normalized)) return undefined
  return normalized
}

function token(value: unknown): string | null {
  return text(value, 2048)
}

export function validateWaitlist(value: unknown): Validation<WaitlistSubmission> {
  const input = record(value)
  if (!input) return { ok: false, error: 'Enter a valid email address and accept the contact notice.' }
  const normalizedEmail = email(input.email, false)
  const name = input.name === undefined || input.name === '' ? null : text(input.name, 80)
  const role = input.role === undefined || input.role === '' ? null : text(input.role, 60)
  const challenge = token(input.turnstileToken)
  if (
    !normalizedEmail ||
    (input.name !== undefined && input.name !== '' && !name) ||
    (input.role !== undefined && input.role !== '' && !role) ||
    input.consent !== true ||
    !challenge
  ) {
    return { ok: false, error: 'Check the required fields, consent box, and bot challenge.' }
  }
  return { ok: true, value: { email: normalizedEmail, name, role, turnstileToken: challenge } }
}

export function validateRepositoryRequest(value: unknown): Validation<RepositoryRequest> {
  const input = record(value)
  if (!input) return { ok: false, error: 'Enter a public GitHub repository and project details.' }

  const rawUrl = text(input.repositoryUrl, 256)
  const projectName = text(input.projectName, 100)
  const description = text(input.description, 1200)
  const contactEmail = email(input.contactEmail, true)
  const challenge = token(input.turnstileToken)
  let repositoryUrl: string | null = null
  if (rawUrl) {
    try {
      const url = new URL(rawUrl)
      const segments = url.pathname.split('/').filter(Boolean)
      const ownerPattern = /^[A-Za-z0-9](?:[A-Za-z0-9-]{0,37}[A-Za-z0-9])?$/
      const repoPattern = /^[A-Za-z0-9._-]{1,100}$/
      if (
        url.protocol === 'https:' &&
        url.hostname === 'github.com' &&
        !url.username &&
        !url.password &&
        !url.port &&
        !url.search &&
        !url.hash &&
        segments.length === 2 &&
        ownerPattern.test(segments[0] ?? '') &&
        repoPattern.test(segments[1] ?? '') &&
        segments[1] !== '.' &&
        segments[1] !== '..' &&
        url.pathname === `/${segments[0]}/${segments[1]}`
      ) {
        repositoryUrl = `https://github.com/${segments[0]}/${segments[1]}`
      }
    } catch {
      repositoryUrl = null
    }
  }

  if (
    !repositoryUrl ||
    !projectName ||
    !description ||
    contactEmail === undefined ||
    (contactEmail !== null && input.contactConsent !== true) ||
    (contactEmail === null && input.contactConsent === true) ||
    !challenge
  ) {
    return {
      ok: false,
      error: 'Check the GitHub URL, project details, optional contact consent, and bot challenge.',
    }
  }
  return {
    ok: true,
    value: { repositoryUrl, projectName, description, contactEmail, contactConsent: input.contactConsent === true, turnstileToken: challenge },
  }
}

export function validateInstallEvent(value: unknown): Validation<InstallEvent> {
  const input = record(value)
  if (!input) return { ok: false, error: 'Invalid install event.' }
  if (Object.keys(input).some((key) => !['event_id', 'cli_version', 'os', 'arch'].includes(key))) {
    return { ok: false, error: 'Invalid install event.' }
  }
  const eventId = text(input.event_id, 32)
  const cliVersion = text(input.cli_version, 40)
  const os = text(input.os, 20)
  const arch = text(input.arch, 20)
  if (
    !eventId || !/^[a-f0-9]{32}$/.test(eventId) ||
    !cliVersion || !/^[A-Za-z0-9.+-]{1,40}$/.test(cliVersion) ||
    !os || !/^[a-z0-9_-]{1,20}$/.test(os) ||
    !arch || !/^[a-z0-9_-]{1,20}$/.test(arch)
  ) {
    return { ok: false, error: 'Invalid install event.' }
  }
  return { ok: true, value: { eventId, cliVersion, os, arch } }
}
