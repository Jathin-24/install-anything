import type { APIRequest, APIResponse } from '../_lib/http.ts'
import {
  adminBackendConfigured,
  adminError,
  authenticateAdmin,
  supabaseRequest,
} from '../_lib/admin.ts'
import { logBackendFailure } from '../_lib/http.ts'

const PAGE = 1000
const MAX_ROWS = 5000

type Row = {
  email?: unknown
  name?: unknown
  role?: unknown
  confirmed_at?: unknown
  announcement_status?: unknown
  announcement_sent_at?: unknown
}

/** Keep spreadsheet software from running a cell as a formula. */
function cell(value: unknown): string {
  const raw = typeof value === 'string' ? value.trim() : value === null || value === undefined ? '' : String(value)
  const safe = /^[=+\-@\t\r]/.test(raw) ? `'${raw}` : raw
  return `"${safe.replace(/"/g, '""')}"`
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

  try {
    const rows: Row[] = []
    for (let offset = 0; offset < MAX_ROWS; offset += PAGE) {
      const upstream = await supabaseRequest(
        `/rest/v1/waitlist_submissions?select=email,name,role,confirmed_at,announcement_status,announcement_sent_at&confirmed_at=not.is.null&unsubscribed_at=is.null&order=confirmed_at.asc&offset=${offset}&limit=${PAGE}`,
        { method: 'GET' },
      )
      if (!upstream.ok) throw new Error(`Database read returned HTTP ${upstream.status}`)
      const page: unknown = await upstream.json()
      if (!Array.isArray(page)) throw new Error('Database returned an invalid page')
      rows.push(...page as Row[])
      if (page.length < PAGE) break
    }

    const header = ['email', 'name', 'role', 'confirmed_at', 'announcement_status', 'announcement_sent_at']
    const lines = [header.join(','), ...rows.map((row) => header.map((key) => cell(row[key as keyof Row])).join(','))]
    const stamp = new Date().toISOString().slice(0, 10)

    response.setHeader('Content-Type', 'text/csv; charset=utf-8')
    response.setHeader('Content-Disposition', `attachment; filename="install-anything-waitlist-${stamp}.csv"`)
    response.setHeader('Cache-Control', 'no-store')
    response.status(200).end(`${lines.join('\r\n')}\r\n`)
  } catch (error) {
    logBackendFailure('Admin waitlist export failed', error)
    adminError(response, 503, 'The waitlist could not be exported right now.')
  }
}
