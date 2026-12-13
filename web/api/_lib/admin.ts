import type { APIRequest, APIResponse } from './http.ts'
import { reply } from './http.ts'

export type AdminIdentity = { email: string }
export type AdminResult =
  | { ok: true; identity: AdminIdentity }
  | { ok: false; status: number; error: string }

const emailPattern = /^[^\s@]+@[^\s@]+\.[^\s@]+$/

export function adminAllowlist(): string[] {
  return (process.env.ADMIN_EMAILS ?? '')
    .split(',')
    .map((value) => value.trim().toLowerCase())
    .filter((value) => value.length <= 254 && emailPattern.test(value))
}

function supabaseBase(): string | null {
  const value = process.env.SUPABASE_URL
  if (!value) return null
  try {
    const parsed = new URL(value)
    if (parsed.protocol !== 'https:' || parsed.pathname !== '/' || parsed.search || parsed.hash) return null
    if (parsed.username || parsed.password) return null
    return parsed.origin
  } catch {
    return null
  }
}

export function supabaseEndpoint(): string | null {
  return supabaseBase()
}

export function adminBackendConfigured(): boolean {
  return Boolean(supabaseBase() && process.env.SUPABASE_SERVICE_ROLE_KEY && adminAllowlist().length)
}

export function bearerToken(request: APIRequest): string | null {
  const header = request.headers.authorization
  const value = (Array.isArray(header) ? header[0] : header) ?? ''
  const match = /^Bearer ([A-Za-z0-9._~+/-]{20,4096})$/.exec(value.trim())
  return match ? match[1] : null
}

export function adminError(response: APIResponse, status: number, error: string): void {
  reply(response, status, { error })
}

/**
 * Validate the caller's Supabase access token and an ADMIN_EMAILS allowlist entry.
 * The browser's role/state is never trusted; a server-side allowlist decides access.
 */
export async function authenticateAdmin(request: APIRequest): Promise<AdminResult> {
  const endpoint = supabaseBase()
  const allowlist = adminAllowlist()
  if (!endpoint || !process.env.SUPABASE_SERVICE_ROLE_KEY || !allowlist.length) {
    return { ok: false, status: 503, error: 'The admin console is not configured yet.' }
  }
  const token = bearerToken(request)
  if (!token) return { ok: false, status: 401, error: 'Sign in to continue.' }

  const key = process.env.SUPABASE_SERVICE_ROLE_KEY
  let response: Response
  try {
    response = await fetch(`${endpoint}/auth/v1/user`, {
      method: 'GET',
      headers: { apikey: key, Authorization: `Bearer ${token}` },
      signal: AbortSignal.timeout(4000),
    })
  } catch {
    return { ok: false, status: 502, error: 'The sign-in service is unavailable. Try again later.' }
  }
  if (!response.ok) return { ok: false, status: 401, error: 'Your session is not valid. Sign in again.' }

  let payload: unknown
  try {
    payload = await response.json()
  } catch {
    return { ok: false, status: 401, error: 'Your session is not valid. Sign in again.' }
  }
  const user = payload !== null && typeof payload === 'object' ? payload as { email?: unknown } : {}
  const email = typeof user.email === 'string' ? user.email.trim().toLowerCase() : ''
  if (!email || !emailPattern.test(email)) {
    return { ok: false, status: 401, error: 'Your session is not valid. Sign in again.' }
  }
  if (!allowlist.includes(email)) {
    return { ok: false, status: 403, error: 'This account is not allowed to use the admin console.' }
  }
  return { ok: true, identity: { email } }
}

export async function supabaseRequest(
  path: string,
  init: { method?: string; body?: unknown; prefer?: string },
): Promise<Response> {
  const endpoint = supabaseBase()
  const key = process.env.SUPABASE_SERVICE_ROLE_KEY
  if (!endpoint || !key) throw new Error('Supabase service is not configured')
  return fetch(`${endpoint}${path}`, {
    method: init.method ?? 'POST',
    headers: {
      apikey: key,
      Authorization: `Bearer ${key}`,
      'Content-Type': 'application/json',
      ...(init.prefer ? { Prefer: init.prefer } : {}),
    },
    body: init.body === undefined ? undefined : JSON.stringify(init.body),
    signal: AbortSignal.timeout(8000),
  })
}

export function queryParam(request: APIRequest, name: string): string | null {
  try {
    const url = new URL(request.url ?? '/', 'https://admin.invalid')
    return url.searchParams.get(name)
  } catch {
    return null
  }
}
