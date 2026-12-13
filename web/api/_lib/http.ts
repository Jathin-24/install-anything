import { createHmac } from 'node:crypto'
import { isIP } from 'node:net'
import type { IncomingHttpHeaders, IncomingMessage, ServerResponse } from 'node:http'
import { supabaseBase, supabaseKey, supabaseRequest } from './supabase.ts'

export type APIRequest = IncomingMessage & { body?: unknown }
export type APIResponse = ServerResponse & {
  status(code: number): APIResponse
  json(body: unknown): void
}

type JsonBody =
  | { ok: true; value: Record<string, unknown> }
  | { ok: false; status: number; error: string }

function header(headers: IncomingHttpHeaders, name: string): string {
  const value = headers[name]
  return Array.isArray(value) ? value[0] ?? '' : value ?? ''
}

export function reply(response: APIResponse, status: number, body: unknown): void {
  response.setHeader('Cache-Control', 'no-store')
  response.status(status).json(body)
}

export function requirePost(request: APIRequest, response: APIResponse): boolean {
  if (request.method === 'POST') return true
  response.setHeader('Allow', 'POST')
  reply(response, 405, { error: 'Use POST for this endpoint.' })
  return false
}

export function readJsonBodySized(request: APIRequest, maxBytes: number): JsonBody {
  const contentLength = Number(header(request.headers, 'content-length') || 0)
  if (contentLength > maxBytes) return { ok: false, status: 413, error: 'Request is too large.' }
  const contentType = header(request.headers, 'content-type').split(';', 1)[0]?.trim().toLowerCase()
  if (contentType !== 'application/json') {
    return { ok: false, status: 415, error: 'Send a JSON request.' }
  }
  let value = request.body
  if (typeof value === 'string') {
    try { value = JSON.parse(value) as unknown } catch { return { ok: false, status: 400, error: 'Request body is not valid JSON.' } }
  }
  if (value === null || typeof value !== 'object' || Array.isArray(value)) {
    return { ok: false, status: 400, error: 'Request body must be a JSON object.' }
  }
  try {
    if (Buffer.byteLength(JSON.stringify(value), 'utf8') > maxBytes) return { ok: false, status: 413, error: 'Request is too large.' }
  } catch { return { ok: false, status: 400, error: 'Request body is invalid.' } }
  return { ok: true, value: value as Record<string, unknown> }
}

export function readJsonBody(request: APIRequest): JsonBody {
  const contentLength = Number(header(request.headers, 'content-length') || 0)
  if (contentLength > 8192) return { ok: false, status: 413, error: 'Request is too large.' }
  const contentType = header(request.headers, 'content-type').split(';', 1)[0]?.trim().toLowerCase()
  if (contentType !== 'application/json') {
    return { ok: false, status: 415, error: 'Send a JSON request.' }
  }

  let value = request.body
  if (typeof value === 'string') {
    try {
      value = JSON.parse(value) as unknown
    } catch {
      return { ok: false, status: 400, error: 'Request body is not valid JSON.' }
    }
  }
  if (value === null || typeof value !== 'object' || Array.isArray(value)) {
    return { ok: false, status: 400, error: 'Request body must be a JSON object.' }
  }
  try {
    if (Buffer.byteLength(JSON.stringify(value), 'utf8') > 8192) {
      return { ok: false, status: 413, error: 'Request is too large.' }
    }
  } catch {
    return { ok: false, status: 400, error: 'Request body is invalid.' }
  }
  return { ok: true, value: value as Record<string, unknown> }
}

export function publicSiteOrigin(): string | null {
  const value = process.env.PUBLIC_SITE_ORIGIN
  if (!value) return null
  try {
    const parsed = new URL(value)
    const localHTTP = parsed.protocol === 'http:' &&
      (parsed.hostname === 'localhost' || parsed.hostname === '127.0.0.1' || parsed.hostname === '::1')
    if (
      parsed.origin !== value.replace(/\/$/, '') ||
      (parsed.protocol !== 'https:' && !localHTTP)
    ) return null
    return parsed.origin
  } catch {
    return null
  }
}

export function hasValidOrigin(request: APIRequest): boolean {
  const origin = header(request.headers, 'origin')
  const expected = publicSiteOrigin()
  if (!origin || !expected) return false
  try {
    const parsed = new URL(origin)
    return parsed.origin === expected && origin === parsed.origin
  } catch {
    return false
  }
}

export function backendConfigured(requireTurnstile: boolean): boolean {
  const rateSecret = process.env.RATE_LIMIT_SECRET
  if (!publicSiteOrigin() || !supabaseBase() || !supabaseKey() || !rateSecret || rateSecret.length < 32) {
    return false
  }
  return !requireTurnstile || Boolean(process.env.TURNSTILE_SECRET_KEY)
}

export function clientRateLimitKey(request: APIRequest, bucket: string): string | null {
  const forwarded = header(request.headers, 'x-vercel-forwarded-for') || header(request.headers, 'x-forwarded-for')
  const address = forwarded.split(',')[0]?.trim() ?? ''
  const secret = process.env.RATE_LIMIT_SECRET
  if (!secret || isIP(address) === 0) return null
  const digest = createHmac('sha256', secret).update(address).digest('hex')
  return `${bucket}:${digest}`
}

export async function consumeRateLimit(
  request: APIRequest,
  bucket: string,
  maximum: number,
  windowSeconds: number,
): Promise<boolean> {
  const subjectHash = clientRateLimitKey(request, bucket)
  if (!subjectHash) throw new Error('Client network address is unavailable')

  const response = await supabaseRequest('/rest/v1/rpc/consume_public_rate_limit', {
    body: {
      p_subject_hash: subjectHash,
      p_maximum: maximum,
      p_window_seconds: windowSeconds,
    },
    timeout: 3000,
  })
  if (!response.ok) throw new Error(`Rate-limit service returned HTTP ${response.status}`)
  const allowed: unknown = await response.json()
  if (typeof allowed !== 'boolean') throw new Error('Rate-limit service returned an invalid response')
  return allowed
}

export async function insertRow(
  table: 'waitlist_submissions' | 'repository_requests' | 'install_events',
  value: Record<string, unknown>,
  conflict?: string,
): Promise<void> {
  const query = conflict ? `?on_conflict=${encodeURIComponent(conflict)}` : ''
  const response = await supabaseRequest(`/rest/v1/${table}${query}`, {
    body: value,
    prefer: 'resolution=ignore-duplicates,return=minimal',
    timeout: 3000,
  })
  if (!response.ok) throw new Error(`Database insert returned HTTP ${response.status}`)
}

export async function verifyTurnstile(token: string): Promise<boolean> {
  const secret = process.env.TURNSTILE_SECRET_KEY
  const expectedHost = publicSiteOrigin()
  if (!secret || !expectedHost) throw new Error('Bot protection is not configured')

  const response = await fetch('https://challenges.cloudflare.com/turnstile/v0/siteverify', {
    method: 'POST',
    headers: { 'Content-Type': 'application/x-www-form-urlencoded' },
    body: new URLSearchParams({ secret, response: token }),
    signal: AbortSignal.timeout(3000),
  })
  if (!response.ok) throw new Error(`Bot verification returned HTTP ${response.status}`)
  const result: unknown = await response.json()
  if (result === null || typeof result !== 'object') return false
  const payload = result as { success?: unknown; hostname?: unknown }
  return payload.success === true && payload.hostname === new URL(expectedHost).hostname
}

export function logBackendFailure(operation: string, error: unknown): void {
  const detail = error instanceof Error ? error.message : 'unknown error'
  console.error(`${operation}: ${detail}`)
}
