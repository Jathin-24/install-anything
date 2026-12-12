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
import { validateRepositoryRequest } from './_lib/validation.ts'

export default async function handler(request: APIRequest, response: APIResponse): Promise<void> {
  if (!requirePost(request, response)) return
  if (!backendConfigured(true)) {
    reply(response, 503, { error: 'Repository requests are not configured yet. Please try again later.' })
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
  const requestData = validateRepositoryRequest(body.value)
  if (!requestData.ok) {
    reply(response, 400, { error: requestData.error })
    return
  }

  try {
    if (!(await consumeRateLimit(request, 'repository-request', 3, 3600))) {
      reply(response, 429, { error: 'Too many repository requests. Please try again later.' })
      return
    }
    if (!(await verifyTurnstile(requestData.value.turnstileToken))) {
      reply(response, 400, { error: 'Bot check expired or failed. Complete it again and retry.' })
      return
    }
    await insertRow('repository_requests', {
      repository_url: requestData.value.repositoryUrl,
      project_name: requestData.value.projectName,
      description: requestData.value.description,
      contact_email: requestData.value.contactEmail,
      contact_consent: requestData.value.contactConsent,
    })
    reply(response, 202, { message: 'Your repository request has been received.' })
  } catch (error) {
    logBackendFailure('Repository request submission failed', error)
    reply(response, 503, { error: 'We could not save your request right now. Please try again later.' })
  }
}
