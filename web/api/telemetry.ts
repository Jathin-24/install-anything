import type { APIRequest, APIResponse } from './_lib/http.ts'
import {
  backendConfigured,
  consumeRateLimit,
  insertRow,
  logBackendFailure,
  readJsonBody,
  reply,
  requirePost,
} from './_lib/http.ts'
import { validateInstallEvent } from './_lib/validation.ts'

export default async function handler(request: APIRequest, response: APIResponse): Promise<void> {
  if (!requirePost(request, response)) return
  if (!backendConfigured(false)) {
    reply(response, 503, { error: 'Install metrics are not configured.' })
    return
  }
  const body = readJsonBody(request)
  if (!body.ok) {
    reply(response, body.status, { error: body.error })
    return
  }
  const event = validateInstallEvent(body.value)
  if (!event.ok) {
    reply(response, 400, { error: event.error })
    return
  }

  try {
    if (!(await consumeRateLimit(request, 'install-event', 120, 3600))) {
      reply(response, 429, { error: 'Install event rate limit exceeded.' })
      return
    }
    await insertRow('install_events', {
      event_id: event.value.eventId,
      cli_version: event.value.cliVersion,
      os: event.value.os,
      arch: event.value.arch,
    }, 'event_id')
    response.setHeader('Cache-Control', 'no-store')
    response.status(204).end()
  } catch (error) {
    logBackendFailure('Install event submission failed', error)
    reply(response, 503, { error: 'Install metrics are temporarily unavailable.' })
  }
}
