import type { APIRequest, APIResponse } from '../_lib/http.ts'
import {
  adminBackendConfigured,
  adminAllowlist,
  adminError,
  authenticateAdmin,
  supabaseEndpoint,
} from '../_lib/admin.ts'
import { sendEmail } from '../_lib/email.ts'
import { logBackendFailure, readJsonBody, reply, requirePost } from '../_lib/http.ts'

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

export default async function handler(request: APIRequest, response: APIResponse): Promise<void> {
  if (!requirePost(request, response)) return
  if (
    !adminBackendConfigured() ||
    !supabaseEndpoint() ||
    !process.env.BREVO_API_KEY ||
    !process.env.WAITLIST_FROM_EMAIL
  ) {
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
    adminError(response, 502, 'The test message could not be sent. Check the Brevo key and sender.')
  }
}
