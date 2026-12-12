import type { APIRequest, APIResponse } from './_lib/http.ts'
import {
  backendConfigured,
  consumeRateLimit,
  hasValidOrigin,
  insertRow,
  logBackendFailure,
  readJsonBody,
  reply,
  requirePost,
  verifyTurnstile,
} from './_lib/http.ts'
import { validateWaitlist } from './_lib/validation.ts'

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
    await insertRow('waitlist_submissions', {
      email: submission.value.email,
      name: submission.value.name,
      role: submission.value.role,
      consent_version: 'launch-2026-01',
      consented_at: new Date().toISOString(),
    }, 'email')
    reply(response, 202, { message: 'Your waitlist request has been received.' })
  } catch (error) {
    logBackendFailure('Waitlist submission failed', error)
    reply(response, 503, { error: 'We could not save your request right now. Please try again later.' })
  }
}
