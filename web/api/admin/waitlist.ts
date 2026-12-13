import type { APIRequest, APIResponse } from '../_lib/http.ts'
import {
  adminBackendConfigured,
  adminError,
  authenticateAdmin,
  queryParam,
  supabaseRequest,
} from '../_lib/admin.ts'
import { logBackendFailure, reply } from '../_lib/http.ts'

const MAX_LIMIT = 100

function positiveInteger(value: string | null, fallback: number, maximum: number): number {
  if (!value || !/^[0-9]{1,4}$/.test(value)) return fallback
  const parsed = Number(value)
  return parsed >= 1 && parsed <= maximum ? parsed : fallback
}

export default async function handler(request: APIRequest, response: APIResponse): Promise<void> {
  if (request.method !== 'GET') {
    response.setHeader('Allow', 'GET')
    adminError(response, 405, 'Use GET for this endpoint.')
    return
  }
  if (!adminBackendConfigured()) {
    adminError(response, 503, 'The admin console is not configured yet.')
    return
  }
  const admin = await authenticateAdmin(request)
  if (!admin.ok) {
    adminError(response, admin.status, admin.error)
    return
  }

  const page = positiveInteger(queryParam(request, 'page'), 1, 1000)
  const limit = positiveInteger(queryParam(request, 'limit'), 25, MAX_LIMIT)
  const offset = (page - 1) * limit

  try {
    const upstream = await supabaseRequest(
      `/rest/v1/waitlist_submissions?select=id,email,name,role,consented_at,confirmed_at,unsubscribed_at,created_at,announcement_status,announcement_sent_at,announcement_attempts,announcement_error&order=created_at.desc&offset=${offset}&limit=${limit}`,
      { method: 'GET', prefer: 'count=exact' },
    )
    if (!upstream.ok) throw new Error(`Database read returned HTTP ${upstream.status}`)
    const entries: unknown = await upstream.json()
    if (!Array.isArray(entries)) throw new Error('Database returned an invalid waitlist page')
    const contentRange = upstream.headers.get('content-range') ?? ''
    const totalMatch = /\/([0-9]+)$/.exec(contentRange)
    const total = totalMatch ? Number(totalMatch[1]) : entries.length

    // How many launch messages went out today, so the sender can stay under the
    // free-plan daily limit. A failed read only drops the counter.
    const dayStart = new Date()
    dayStart.setUTCHours(0, 0, 0, 0)
    let sentToday: number | null = null
    try {
      const sent = await supabaseRequest(
        `/rest/v1/waitlist_submissions?select=id&announcement_sent_at=gte.${encodeURIComponent(dayStart.toISOString())}`,
        { method: 'GET', prefer: 'count=exact' },
      )
      if (sent.ok) {
        const range = sent.headers.get('content-range') ?? ''
        const match = /\/([0-9]+)$/.exec(range)
        sentToday = match ? Number(match[1]) : null
      }
    } catch {
      sentToday = null
    }

    reply(response, 200, {
      page,
      limit,
      total,
      hasMore: offset + entries.length < total,
      sentToday,
      entries,
    })
  } catch (error) {
    logBackendFailure('Admin waitlist read failed', error)
    adminError(response, 503, 'The waitlist could not be loaded right now.')
  }
}
