import { randomBytes } from 'node:crypto'
import type { APIRequest, APIResponse } from './_lib/http.ts'
import {
  backendConfigured,
  consumeRateLimit,
  hasValidOrigin,
  insertRow,
  logBackendFailure,
  publicSiteOrigin,
  readJsonBody,
  reply,
  requirePost,
  verifyTurnstile,
} from './_lib/http.ts'
import { sendEmail } from './_lib/email.ts'
import { validateWaitlist } from './_lib/validation.ts'

type Tokens = { confirm_token: string; unsubscribe_token: string }

function newToken(): string {
  return randomBytes(32).toString('hex')
}

function tokenPattern(value: unknown): value is string {
  return typeof value === 'string' && /^[a-f0-9]{64}$/.test(value)
}

async function existingTokens(email: string): Promise<Tokens | null> {
  const endpoint = process.env.SUPABASE_URL?.replace(/\/$/, '')
  const key = process.env.SUPABASE_SERVICE_ROLE_KEY
  if (!endpoint || !key) throw new Error('Supabase service is not configured')
  const response = await fetch(
    `${endpoint}/rest/v1/waitlist_submissions?select=confirm_token,unsubscribe_token&email=eq.${encodeURIComponent(email)}&limit=1`,
    {
      method: 'GET',
      headers: { apikey: key, Authorization: `Bearer ${key}` },
      signal: AbortSignal.timeout(3000),
    },
  )
  if (!response.ok) throw new Error(`Database read returned HTTP ${response.status}`)
  const rows: unknown = await response.json()
  if (!Array.isArray(rows) || !rows.length) return null
  const row = rows[0] as { confirm_token?: unknown; unsubscribe_token?: unknown }
  if (tokenPattern(row.confirm_token) && tokenPattern(row.unsubscribe_token)) {
    return { confirm_token: row.confirm_token, unsubscribe_token: row.unsubscribe_token }
  }
  return null
}

function confirmationText(link: string): string {
  return [
    'Hello,',
    '',
    'Confirm your email address to join the Install Anything launch waitlist.',
    'Open this link to confirm:',
    link,
    '',
    'If you did not ask for this, ignore this message. No launch email is sent to an address that does not confirm.',
    '',
    '- The Install Anything maintainer',
  ].join('\n')
}

export default async function handler(request: APIRequest, response: APIResponse): Promise<void> {
  if (!requirePost(request, response)) return
  if (!backendConfigured(true)) {
    reply(response, 503, { error: 'Waitlist submissions are not configured yet. Please try again later.' })
    return
  }
  if (!hasValidOrigin(request)) {
    reply(response, 403, { error: 'This request did not come from the configured website.' })
    return
  }
  const body = readJsonBody(request)
  if (!body.ok) {
    reply(response, body.status, { error: body.error })
    return
  }
  if (typeof body.value.website === 'string' && body.value.website.trim()) {
    reply(response, 400, { error: 'Spam check failed. Please review the form and try again.' })
    return
  }
  const submission = validateWaitlist(body.value)
  if (!submission.ok) {
    reply(response, 400, { error: submission.error })
    return
  }

  try {
    if (!(await consumeRateLimit(request, 'waitlist', 3, 3600))) {
      reply(response, 429, { error: 'Too many waitlist submissions. Please try again later.' })
      return
    }
    if (!(await verifyTurnstile(submission.value.turnstileToken))) {
      reply(response, 400, { error: 'Bot check expired or failed. Complete it again and retry.' })
      return
    }

    const stored = await existingTokens(submission.value.email)
    const tokens: Tokens = stored ?? { confirm_token: newToken(), unsubscribe_token: newToken() }
    await insertRow('waitlist_submissions', {
      email: submission.value.email,
      name: submission.value.name,
      role: submission.value.role,
      consent_version: 'launch-2026-01',
      consented_at: new Date().toISOString(),
      confirm_token: tokens.confirm_token,
      unsubscribe_token: tokens.unsubscribe_token,
    }, 'email')

    if (!process.env.BREVO_API_KEY || !process.env.WAITLIST_FROM_EMAIL) {
      reply(response, 503, { error: 'Confirmation email is not configured yet. Please try again later.' })
      return
    }
    const origin = publicSiteOrigin()
    if (!origin) {
      reply(response, 503, { error: 'Confirmation email is not configured yet. Please try again later.' })
      return
    }
    const link = `${origin}/api/confirm?token=${tokens.confirm_token}`
    try {
      await sendEmail(
        submission.value.email,
        'Confirm your Install Anything waitlist email',
        confirmationText(link),
      )
    } catch (error) {
      logBackendFailure('Waitlist confirmation email failed', error)
      reply(response, 503, {
        error: 'Your request was saved, but the confirmation email could not be sent. Try again in a few minutes.',
      })
      return
    }

    reply(response, 202, {
      message: 'Check your email and open the confirmation link. We send no launch email until you confirm.',
    })
  } catch (error) {
    logBackendFailure('Waitlist submission failed', error)
    reply(response, 503, { error: 'We could not save your request right now. Please try again later.' })
  }
}
