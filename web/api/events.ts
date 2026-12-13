import type { APIRequest, APIResponse } from './_lib/http.ts'
import {
  backendConfigured,
  consumeRateLimit,
  hasValidOrigin,
  logBackendFailure,
  readJsonBody,
  reply,
  requirePost,
} from './_lib/http.ts'
import { supabaseRequest } from './_lib/supabase.ts'

const EVENT_TYPES = ['page_view', 'copy_command', 'add_tool'] as const
type EventType = (typeof EVENT_TYPES)[number]

const PATH_PATTERN = /^\/[A-Za-z0-9/._-]*$/
const TOOL_PATTERN = /^[a-z0-9][a-z0-9._-]{0,39}$/

/**
 * Saves one website action for the admin counter. Public use needs a valid
 * site origin and a loose rate limit. The event body is checked here, not
 * trusted from the browser. No email or free text is stored.
 */
export default async function handler(request: APIRequest, response: APIResponse): Promise<void> {
  if (!requirePost(request, response)) return
  if (!backendConfigured(false)) {
    reply(response, 503, { error: 'Tracking is not available right now.' })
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
  const type = body.value.type
  const path = body.value.path
  const tool = body.value.tool
  if (typeof type !== 'string' || !(EVENT_TYPES as readonly string[]).includes(type)) {
    reply(response, 400, { error: 'Unknown event type.' })
    return
  }
  if (typeof path !== 'string' || path.length > 120 || !PATH_PATTERN.test(path)) {
    reply(response, 400, { error: 'Invalid page path.' })
    return
  }
  if (tool !== undefined && (typeof tool !== 'string' || !TOOL_PATTERN.test(tool))) {
    reply(response, 400, { error: 'Invalid tool name.' })
    return
  }

  try {
    if (!(await consumeRateLimit(request, 'site-event', 300, 3600))) {
      reply(response, 429, { error: 'Too many events. Please try again later.' })
      return
    }
    const upstream = await supabaseRequest('/rest/v1/site_events', {
      method: 'POST',
      body: {
        event_type: type as EventType,
        path,
        tool_name: typeof tool === 'string' ? tool : null,
      },
      prefer: 'return=minimal',
      timeout: 3000,
    })
    if (!upstream.ok) throw new Error(`Database insert returned HTTP ${upstream.status}`)
    response.setHeader('Cache-Control', 'no-store')
    response.status(204).end()
  } catch (error) {
    logBackendFailure('Site event failed', error)
    reply(response, 503, { error: 'Tracking is temporarily unavailable.' })
  }
}
