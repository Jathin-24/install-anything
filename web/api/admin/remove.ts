import type { APIRequest, APIResponse } from '../_lib/http.ts'
import {
  adminBackendConfigured,
  adminError,
  authenticateAdmin,
  supabaseRequest,
} from '../_lib/admin.ts'
import { logBackendFailure, readJsonBody, reply, requirePost } from '../_lib/http.ts'

const uuidPattern = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i

export default async function handler(request: APIRequest, response: APIResponse): Promise<void> {
  if (!requirePost(request, response)) return
  if (!adminBackendConfigured()) {
    adminError(response, 503, 'The admin console is not configured yet.')
    return
  }
  const admin = await authenticateAdmin(request)
  if (!admin.ok) {
    adminError(response, admin.status, admin.error)
    return
  }
  const body = readJsonBody(request)
  if (!body.ok) {
    adminError(response, body.status, body.error)
    return
  }
  const id = typeof body.value.id === 'string' ? body.value.id.trim() : ''
  if (!uuidPattern.test(id)) {
    adminError(response, 400, 'Choose a waitlist row to remove.')
    return
  }
  if (body.value.confirmation !== 'remove') {
    adminError(response, 400, 'Confirm the removal before deleting a waitlist row.')
    return
  }

  try {
    const upstream = await supabaseRequest(`/rest/v1/waitlist_submissions?id=eq.${id}`, {
      method: 'DELETE',
      prefer: 'return=representation',
    })
    if (!upstream.ok) throw new Error(`Database delete returned HTTP ${upstream.status}`)
    const rows: unknown = await upstream.json()
    if (!Array.isArray(rows)) throw new Error('Database returned an invalid response')
    if (!rows.length) {
      adminError(response, 404, 'That waitlist row no longer exists.')
      return
    }
    reply(response, 200, { removed: 1 })
  } catch (error) {
    logBackendFailure('Admin waitlist removal failed', error)
    adminError(response, 503, 'The waitlist row could not be removed right now.')
  }
}
