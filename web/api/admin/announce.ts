import type { APIRequest, APIResponse } from '../_lib/http.ts'
import {
  adminBackendConfigured,
  adminError,
  authenticateAdmin,
  supabaseEndpoint,
  supabaseRequest,
} from '../_lib/admin.ts'
import { sendEmail } from '../_lib/email.ts'
import { logBackendFailure, readJsonBody, reply, requirePost } from '../_lib/http.ts'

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

export function unsubscribeLink(token: string | null | undefined): string | null {
  const site = process.env.PUBLIC_SITE_ORIGIN
  if (!site || !token || !/^[a-f0-9]{32,64}$/.test(token)) return null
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

export default async function handler(request: APIRequest, response: APIResponse): Promise<void> {
  if (!requirePost(request, response)) return
  if (!adminBackendConfigured() || !supabaseEndpoint() || !process.env.BREVO_API_KEY || !process.env.WAITLIST_FROM_EMAIL) {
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
