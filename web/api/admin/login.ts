import type { APIRequest, APIResponse } from '../_lib/http.ts'
import { adminAllowlist, adminBackendConfigured, adminError } from '../_lib/admin.ts'
import { supabaseBase } from '../_lib/supabase.ts'
import {
  consumeRateLimit,
  hasValidOrigin,
  logBackendFailure,
  readJsonBody,
  reply,
  requirePost,
} from '../_lib/http.ts'

type SupabaseSession = {
  access_token?: unknown
  expires_in?: unknown
  user?: { email?: unknown }
}

export default async function handler(request: APIRequest, response: APIResponse): Promise<void> {
  if (!requirePost(request, response)) return
  const endpoint = supabaseBase()
  if (!adminBackendConfigured() || !endpoint || !process.env.RATE_LIMIT_SECRET) {
    adminError(response, 503, 'The admin console is not configured yet.')
    return
  }
  if (!hasValidOrigin(request)) {
    adminError(response, 403, 'This request did not come from the configured website.')
    return
  }
  const body = readJsonBody(request)
  if (!body.ok) {
    adminError(response, body.status, body.error)
    return
  }
  const email = typeof body.value.email === 'string' ? body.value.email.trim().toLowerCase() : ''
  const password = typeof body.value.password === 'string' ? body.value.password : ''
  if (!email || email.length > 254 || !password || password.length > 200) {
    adminError(response, 400, 'Enter the admin email address and password.')
    return
  }
  if (!adminAllowlist().includes(email)) {
    adminError(response, 401, 'Email address or password is not correct.')
    return
  }

  const anonKey = process.env.SUPABASE_ANON_KEY
  if (!anonKey) {
    adminError(response, 503, 'The admin console is not configured yet.')
    return
  }

  try {
    if (!(await consumeRateLimit(request, 'admin-login', 10, 3600))) {
      adminError(response, 429, 'Too many sign-in attempts. Try again later.')
      return
    }
  } catch (error) {
    logBackendFailure('Admin login rate limit failed', error)
    adminError(response, 503, 'Sign-in is temporarily unavailable. Try again later.')
    return
  }

  let session: SupabaseSession
  try {
    const upstream = await fetch(`${endpoint}/auth/v1/token?grant_type=password`, {
      method: 'POST',
      headers: { apikey: anonKey, 'Content-Type': 'application/json' },
      body: JSON.stringify({ email, password }),
      signal: AbortSignal.timeout(5000),
    })
    if (upstream.status === 400 || upstream.status === 401) {
      adminError(response, 401, 'Email address or password is not correct.')
      return
    }
    if (!upstream.ok) throw new Error(`Sign-in service returned HTTP ${upstream.status}`)
    session = await upstream.json() as SupabaseSession
  } catch (error) {
    logBackendFailure('Admin login failed', error)
    adminError(response, 503, 'Sign-in is temporarily unavailable. Try again later.')
    return
  }

  const signedInEmail = typeof session.user?.email === 'string' ? session.user.email.trim().toLowerCase() : ''
  if (!signedInEmail || !adminAllowlist().includes(signedInEmail)) {
    adminError(response, 403, 'This account is not allowed to use the admin console.')
    return
  }
  if (typeof session.access_token !== 'string' || !session.access_token) {
    adminError(response, 503, 'Sign-in is temporarily unavailable. Try again later.')
    return
  }

  reply(response, 200, {
    accessToken: session.access_token,
    expiresIn: typeof session.expires_in === 'number' ? session.expires_in : 3600,
    email: signedInEmail,
  })
}
