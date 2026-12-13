import type { APIRequest, APIResponse } from '../_lib/http.ts'
import { adminAllowlist, adminBackendConfigured, adminError, authenticateAdmin, queryParam, supabaseRequest } from '../_lib/admin.ts'
import { supabaseBase } from '../_lib/supabase.ts'
import { consumeRateLimit, hasValidOrigin, logBackendFailure, readJsonBody, readJsonBodySized, reply, requirePost } from '../_lib/http.ts'
import { sendEmail, emailConfigured } from '../_lib/email.ts'
import { isWaitlistToken } from '../_lib/tokenPage.ts'

// ---- action: login ----
type SupabaseSession = {
  access_token?: unknown
  expires_in?: unknown
  user?: { email?: unknown }
}

async function handle_login(request: APIRequest, response: APIResponse): Promise<void> {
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

// ---- action: session ----
async function handle_session(request: APIRequest, response: APIResponse): Promise<void> {
  if (request.method !== 'GET') {
    response.setHeader('Allow', 'GET')
    adminError(response, 405, 'Use GET for this endpoint.')
    return
  }
  const admin = await authenticateAdmin(request)
  if (!admin.ok) {
    adminError(response, admin.status, admin.error)
    return
  }
  reply(response, 200, { email: admin.identity.email })
}

// ---- action: waitlist ----
const MAX_LIMIT = 100

function positiveInteger(value: string | null, fallback: number, maximum: number): number {
  if (!value || !/^[0-9]{1,4}$/.test(value)) return fallback
  const parsed = Number(value)
  return parsed >= 1 && parsed <= maximum ? parsed : fallback
}

async function handle_waitlist(request: APIRequest, response: APIResponse): Promise<void> {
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

  /** Count the rows that match a filter. A failed read only drops the count. */
  async function countRows(query: string): Promise<number | null> {
    try {
      const upstream = await supabaseRequest(`/rest/v1/waitlist_submissions?select=id&${query}`, {
        method: 'GET',
        prefer: 'count=exact',
      })
      if (!upstream.ok) return null
      const match = /\/([0-9]+)$/.exec(upstream.headers.get('content-range') ?? '')
      return match ? Number(match[1]) : null
    } catch {
      return null
    }
  }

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

    // How many launch messages went out today, to stay under the free daily limit.
    const dayStart = new Date()
    dayStart.setUTCHours(0, 0, 0, 0)
    const sentToday = await countRows(`announcement_sent_at=gte.${encodeURIComponent(dayStart.toISOString())}`)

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

// ---- action: export ----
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

async function handle_export(request: APIRequest, response: APIResponse): Promise<void> {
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

// ---- action: remove ----
const uuidPattern = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i

async function handle_remove(request: APIRequest, response: APIResponse): Promise<void> {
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

// ---- action: test ----
const emailPattern = /^[^\s@]+@[^\s@]+\.[^\s@]+$/

function sampleText(): string {
  const site = process.env.PUBLIC_SITE_ORIGIN?.replace(/\/$/, '') ?? ''
  return [
    'Hello,',
    '',
    'This is a test of the Install Anything launch email. No waitlist member received it.',
    '',
    'The real message uses the same sender, subject line and footer, including the unsubscribe link.',
    ...(site ? ['', `Website: ${site}`] : []),
    '',
    '- The Install Anything maintainer',
  ].join('\n')
}

async function handle_test(request: APIRequest, response: APIResponse): Promise<void> {
  if (!requirePost(request, response)) return
  if (!adminBackendConfigured() || !emailConfigured()) {
    adminError(response, 503, 'Email delivery is not configured yet.')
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
  const to = typeof body.value.to === 'string' ? body.value.to.trim().toLowerCase() : admin.identity.email
  if (!emailPattern.test(to) || to.length > 254) {
    adminError(response, 400, 'Enter one valid email address for the test.')
    return
  }
  // A test may only go to an allowlisted admin address, never to a stranger.
  if (!adminAllowlist().includes(to)) {
    adminError(response, 400, 'A test message can only go to an address on the admin allowlist.')
    return
  }

  try {
    await sendEmail(to, 'Install Anything email test', sampleText())
    reply(response, 200, { sent: 1, to })
  } catch (error) {
    logBackendFailure('Admin test email failed', error)
    adminError(response, 502, 'The test message could not be sent. Check the email provider key and sender.')
  }
}

// ---- action: announce ----
const BATCH_SIZE = 10
const MAX_BATCHES_PER_RUN = 5
const DEFAULT_SUBJECT = 'Install Anything launch update'
const DEFAULT_MESSAGE = [
  'Hello,',
  '',
  'Install Anything is getting ready for launch. The reviewed catalog, project workspaces and local preset drafting are online.',
  '',
  'You receive this one message because you confirmed your address on the launch waitlist and agreed to launch updates.',
  'Use the unsubscribe link in this message, or reply to this address, to ask for deletion.',
  '',
  '- The Install Anything maintainer',
].join('\n')

type Recipient = { id: string; email: string; unsubscribe_token?: string | null }
type SendResult = { id: string; email: string; ok: boolean; error?: string }

function emailBody(message: string, unsubscribeUrl: string | null): string {
  const site = process.env.PUBLIC_SITE_ORIGIN
  const footer = [
    '---',
    'You receive this message because you confirmed your address on the Install Anything launch waitlist and agreed to launch updates.',
    unsubscribeUrl ? `Unsubscribe: ${unsubscribeUrl}` : 'Reply to this email to ask for deletion.',
    ...(site ? [`Website: ${site}`] : []),
  ].join('\n')
  return `${message}\n\n${footer}`
}

function unsubscribeLink(token: string | null | undefined): string | null {
  const site = process.env.PUBLIC_SITE_ORIGIN
  if (!site || !isWaitlistToken(token)) return null
  return `${site.replace(/\/$/, '')}/api/unsubscribe?token=${token}`
}

async function claimRecipients(exclude: string[]): Promise<Recipient[]> {
  const upstream = await supabaseRequest('/rest/v1/rpc/claim_waitlist_announcement', {
    method: 'POST',
    body: { p_limit: BATCH_SIZE, p_exclude: exclude },
  })
  if (!upstream.ok) throw new Error(`Announcement claim returned HTTP ${upstream.status}`)
  const rows: unknown = await upstream.json()
  if (!Array.isArray(rows)) throw new Error('Announcement claim returned an invalid response')
  return rows
    .filter((row): row is Recipient => (
      row !== null &&
      typeof row === 'object' &&
      typeof (row as { id?: unknown }).id === 'string' &&
      typeof (row as { email?: unknown }).email === 'string'
    ))
    .map((row) => ({
      id: row.id,
      email: row.email,
      unsubscribe_token: typeof row.unsubscribe_token === 'string' ? row.unsubscribe_token : null,
    }))
}

async function finishRecipient(id: string, error: string | null): Promise<void> {
  const upstream = await supabaseRequest('/rest/v1/rpc/finish_waitlist_announcement', {
    method: 'POST',
    body: { p_id: id, p_success: error === null, p_error: error },
  })
  if (!upstream.ok) throw new Error(`Announcement update returned HTTP ${upstream.status}`)
}

async function handle_announce(request: APIRequest, response: APIResponse): Promise<void> {
  if (!requirePost(request, response)) return
  if (!adminBackendConfigured() || !emailConfigured()) {
    adminError(response, 503, 'The announcement email is not configured yet.')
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
  if (body.value.confirmation !== 'send') {
    adminError(response, 400, 'Confirm the announcement before sending it.')
    return
  }
  const subject = body.value.subject === undefined || body.value.subject === ''
    ? DEFAULT_SUBJECT
    : typeof body.value.subject === 'string' ? body.value.subject.trim() : null
  const message = body.value.message === undefined || body.value.message === ''
    ? DEFAULT_MESSAGE
    : typeof body.value.message === 'string' ? body.value.message.trim() : null
  if (!subject || subject.length > 140 || !message || message.length > 4000) {
    adminError(response, 400, 'Check the subject and message length.')
    return
  }

  const attempted = new Set<string>()
  const failed: SendResult[] = []
  let claimed = 0
  let sent = 0
  let hasMore = false

  try {
    for (let round = 0; round < MAX_BATCHES_PER_RUN; round += 1) {
      const recipients = await claimRecipients([...attempted])
      if (!recipients.length) {
        hasMore = false
        break
      }
      hasMore = recipients.length === BATCH_SIZE
      for (const recipient of recipients) {
        claimed += 1
        attempted.add(recipient.id)
        const text = emailBody(message, unsubscribeLink(recipient.unsubscribe_token))
        let deliveryError: string | null = null
        try {
          await sendEmail(recipient.email, subject, text)
        } catch (error) {
          deliveryError = error instanceof Error ? error.message : 'Email delivery failed'
          failed.push({ id: recipient.id, email: recipient.email, ok: false, error: deliveryError })
        }
        try {
          await finishRecipient(recipient.id, deliveryError)
        } catch (error) {
          logBackendFailure('Announcement status update failed', error)
        }
        if (deliveryError === null) sent += 1
      }
      if (recipients.length < BATCH_SIZE) break
    }
  } catch (error) {
    logBackendFailure('Announcement run failed', error)
    reply(response, 502, {
      error: 'The announcement run stopped because the waitlist service failed.',
      claimed,
      sent,
      failed: failed.length,
    })
    return
  }

  reply(response, 200, {
    claimed,
    sent,
    failed: failed.length,
    hasMore,
    errors: failed.slice(0, 10).map((item) => ({ email: item.email, error: item.error })),
  })
}

const actions: Record<string, (request: APIRequest, response: APIResponse) => Promise<void>> = {
  login: handle_login,
  session: handle_session,
  waitlist: handle_waitlist,
  export: handle_export,
  remove: handle_remove,
  test: handle_test,
  announce: handle_announce,
  tools: handle_tools,
  analytics: handle_analytics,
}

export default async function handler(request: APIRequest, response: APIResponse): Promise<void> {
  const url = new URL(request.url ?? '/', 'https://admin.invalid')
  const parts = url.pathname.split('/').filter(Boolean)
  const actionName = parts[parts.length - 1] ?? ''
  const fn = actions[actionName]
  if (!fn) {
    reply(response, 404, { error: 'Unknown admin action.' })
    return
  }
  await fn(request, response)
}

async function handle_tools(request: APIRequest, response: APIResponse): Promise<void> {
  if (!adminBackendConfigured()) {
    adminError(response, 503, 'The admin console is not configured yet.')
    return
  }
  const admin = await authenticateAdmin(request)
  if (!admin.ok) {
    adminError(response, admin.status, admin.error)
    return
  }
  const namePattern = /^[a-z0-9][a-z0-9._-]{0,39}$/
  const text = (value: unknown, max: number): string | null => {
    if (value === undefined || value === null || value === '') return null
    if (typeof value !== 'string') return ''
    const trimmed = value.trim()
    return trimmed.length <= max ? trimmed || null : ''
  }
  if (request.method === 'GET') {
    try {
      const upstream = await supabaseRequest('/rest/v1/tool_overrides?select=name,image_url,description,command,hidden,updated_at,updated_by&order=name.asc', { method: 'GET' })
      if (!upstream.ok) throw new Error(`Database read returned HTTP ${upstream.status}`)
      const entries: unknown = await upstream.json()
      reply(response, 200, { entries: Array.isArray(entries) ? entries : [] })
    } catch (error) {
      logBackendFailure('Admin tools read failed', error)
      adminError(response, 503, 'The tool list could not be loaded right now.')
    }
    return
  }
  if (!['POST', 'DELETE'].includes(request.method ?? '')) {
    response.setHeader('Allow', 'POST, DELETE')
    adminError(response, 405, 'Use POST to save or DELETE to reset a tool edit.')
    return
  }
  if (request.method === 'DELETE') {
    const body = readJsonBody(request)
    if (!body.ok) {
      adminError(response, body.status, body.error)
      return
    }
    const name = typeof body.value.name === 'string' ? body.value.name.trim().toLowerCase() : ''
    if (!namePattern.test(name)) {
      adminError(response, 400, 'Enter a valid tool name.')
      return
    }
    if (body.value.confirmation !== 'reset') {
      adminError(response, 400, 'Confirm the reset before removing a tool edit.')
      return
    }
    try {
      const upstream = await supabaseRequest(`/rest/v1/tool_overrides?name=eq.${encodeURIComponent(name)}`, {
        method: 'DELETE',
        prefer: 'return=representation',
      })
      if (!upstream.ok) throw new Error(`Database delete returned HTTP ${upstream.status}`)
      const rows: unknown = await upstream.json()
      const removed = Array.isArray(rows) ? rows.length : 0
      reply(response, 200, { removed, name })
    } catch (error) {
      logBackendFailure('Admin tool reset failed', error)
      adminError(response, 503, 'The tool edit could not be removed right now.')
    }
    return
  }
  const body = readJsonBodySized(request, 1500000)
  if (!body.ok) {
    adminError(response, body.status, body.error)
    return
  }
  const name = typeof body.value.name === 'string' ? body.value.name.trim().toLowerCase() : ''
  if (!namePattern.test(name)) {
    adminError(response, 400, 'Enter a valid tool name (lowercase letters, numbers, dots, hyphens).')
    return
  }
  const imageUrl = text(body.value.image_url, 1400000)
  const description = text(body.value.description, 500)
  const command = text(body.value.command, 300)
  if (imageUrl === '' || description === '' || command === '') {
    adminError(response, 400, 'One field is too long. Shorten it and try again.')
    return
  }
  const isHttps = imageUrl !== null && /^https:\/\//i.test(imageUrl)
  const isUpload = imageUrl !== null && /^data:image\/(png|jpeg|gif|webp|svg\+xml);base64,[A-Za-z0-9+/=]+$/.test(imageUrl)
  if (imageUrl !== null && !isHttps && !isUpload) {
    adminError(response, 400, 'Use an https:// image link, or upload an image file.')
    return
  }
  const row = {
    name,
    image_url: imageUrl,
    description,
    command,
    hidden: body.value.hidden === true,
    updated_at: new Date().toISOString(),
    updated_by: admin.identity.email,
  }
  try {
    const upstream = await supabaseRequest('/rest/v1/tool_overrides?on_conflict=name', {
      method: 'POST',
      body: row,
      prefer: 'resolution=merge-duplicates,return=representation',
    })
    if (!upstream.ok) throw new Error(`Database save returned HTTP ${upstream.status}`)
    const saved: unknown = await upstream.json()
    reply(response, 200, { saved: Array.isArray(saved) ? saved[0] ?? row : row })
  } catch (error) {
    logBackendFailure('Admin tool save failed', error)
    adminError(response, 503, 'The tool could not be saved right now.')
  }
}

// ---- action: analytics ----
// Simple launch counts from site_events. No email or free text is stored.
// If the site_events table is not created yet, every count is null and the
// admin page shows a short "run the migration" note instead of an error.
async function handle_analytics(request: APIRequest, response: APIResponse): Promise<void> {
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

  async function countEvents(filter: string): Promise<number | null> {
    try {
      const upstream = await supabaseRequest(`/rest/v1/site_events?select=id&${filter}`, {
        method: 'GET',
        prefer: 'count=exact',
      })
      if (!upstream.ok) return null
      const match = /\/([0-9]+)$/.exec(upstream.headers.get('content-range') ?? '')
      return match ? Number(match[1]) : null
    } catch {
      return null
    }
  }

  async function topTools(eventType: 'copy_command' | 'add_tool'): Promise<{ name: string; count: number }[]> {
    try {
      const upstream = await supabaseRequest(
        `/rest/v1/site_events?select=tool_name&event_type=eq.${eventType}&tool_name=not.is.null&limit=500`,
        { method: 'GET' },
      )
      if (!upstream.ok) return []
      const rows: unknown = await upstream.json()
      if (!Array.isArray(rows)) return []
      const counts = new Map<string, number>()
      for (const row of rows) {
        const name = (row as { tool_name?: unknown }).tool_name
        if (typeof name === 'string' && name) counts.set(name, (counts.get(name) ?? 0) + 1)
      }
      return [...counts.entries()]
        .map(([name, count]) => ({ name, count }))
        .sort((a, b) => b.count - a.count || a.name.localeCompare(b.name))
        .slice(0, 10)
    } catch {
      return []
    }
  }

  const now = new Date()
  const dayStart = new Date(now)
  dayStart.setUTCHours(0, 0, 0, 0)
  const weekStart = new Date(now.getTime() - 7 * 24 * 60 * 60 * 1000)

  const [pageViewsToday, pageViewsWeek, pageViewsTotal, copiesWeek, addsWeek] = await Promise.all([
    countEvents(`event_type=eq.page_view&created_at=gte.${encodeURIComponent(dayStart.toISOString())}`),
    countEvents(`event_type=eq.page_view&created_at=gte.${encodeURIComponent(weekStart.toISOString())}`),
    countEvents('event_type=eq.page_view'),
    countEvents(`event_type=eq.copy_command&created_at=gte.${encodeURIComponent(weekStart.toISOString())}`),
    countEvents(`event_type=eq.add_tool&created_at=gte.${encodeURIComponent(weekStart.toISOString())}`),
  ])

  // Waitlist total is useful next to the counters.
  let waitlistCount: number | null = null
  try {
    const upstream = await supabaseRequest('/rest/v1/waitlist_submissions?select=id', {
      method: 'GET',
      prefer: 'count=exact',
    })
    if (upstream.ok) {
      const match = /\/([0-9]+)$/.exec(upstream.headers.get('content-range') ?? '')
      waitlistCount = match ? Number(match[1]) : null
    }
  } catch {
    waitlistCount = null
  }

  const [topCopied, topAdded] = await Promise.all([topTools('copy_command'), topTools('add_tool')])
  const available = pageViewsTotal !== null

  reply(response, 200, {
    available,
    pageViewsToday,
    pageViewsWeek,
    pageViewsTotal,
    copiesWeek,
    addsWeek,
    waitlistTotal: waitlistCount,
    topCopied,
    topAdded,
  })
}

