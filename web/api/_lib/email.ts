/** Shared email delivery for the launch message and the confirmation mail.
 *  Provider order: Brevo first (free, can send to any person), then
 *  Cloudflare Email Sending as a fallback (free plan reaches only verified
 *  destination addresses). Both use the same WAITLIST_FROM_* sender. */

export function senderAddress(value: string): string {
  const match = /<([^<>]+)>/.exec(value)
  return (match ? match[1] : value).trim()
}

function escapeHtml(value: string): string {
  return value
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;')
    .replace(/'/g, '&#39;')
}

export function escapeHtmlBody(value: string): string {
  return escapeHtml(value).replace(/\n/g, '<br>')
}

export function emailConfigured(): boolean {
  const from = process.env.WAITLIST_FROM_EMAIL
  if (!from) return false
  const cloudflareReady = Boolean(process.env.CLOUDFLARE_API_TOKEN && process.env.CLOUDFLARE_ACCOUNT_ID)
  return cloudflareReady || Boolean(process.env.BREVO_API_KEY)
}

function providerDetail(payload: unknown): string {
  if (payload === null || typeof payload !== 'object') return ''
  const record = payload as { message?: unknown; errors?: unknown }
  if (typeof record.message === 'string' && record.message) return `: ${record.message.slice(0, 120)}`
  if (Array.isArray(record.errors) && record.errors.length) {
    const first = record.errors[0] as { message?: unknown }
    if (typeof first?.message === 'string' && first.message) return `: ${first.message.slice(0, 120)}`
  }
  return ''
}

async function sendViaCloudflare(to: string, subject: string, text: string, from: string, fromName: string): Promise<void> {
  const token = process.env.CLOUDFLARE_API_TOKEN ?? ''
  const account = process.env.CLOUDFLARE_ACCOUNT_ID ?? ''
  const upstream = await fetch(
    `https://api.cloudflare.com/client/v4/accounts/${encodeURIComponent(account)}/email/sending/send`,
    {
      method: 'POST',
      headers: { Authorization: `Bearer ${token}`, 'Content-Type': 'application/json' },
      body: JSON.stringify({
        // Cloudflare sends a JSON object, not a "Name <address>" string.
        // The address domain must be the onboarded sending domain.
        from: { address: from, name: fromName },
        to: [{ address: to }],
        subject,
        text,
        html: `<div style="font-family:system-ui,sans-serif;line-height:1.6">${escapeHtmlBody(text)}</div>`,
      }),
      signal: AbortSignal.timeout(10000),
    },
  )
  if (!upstream.ok) {
    let detail = `Cloudflare email returned HTTP ${upstream.status}`
    try {
      detail += providerDetail(await upstream.json())
    } catch {
      // Keep the status-only message.
    }
    throw new Error(detail)
  }
  let payload: unknown = null
  try {
    payload = await upstream.json()
  } catch {
    payload = null
  }
  if (payload !== null && typeof payload === 'object' && (payload as { success?: unknown }).success === false) {
    throw new Error(`Cloudflare email failed${providerDetail(payload)}`)
  }
}

async function sendViaBrevo(to: string, subject: string, text: string, from: string, fromName: string): Promise<void> {
  const apiKey = process.env.BREVO_API_KEY ?? ''
  const upstream = await fetch('https://api.brevo.com/v3/smtp/email', {
    method: 'POST',
    headers: {
      'api-key': apiKey,
      Accept: 'application/json',
      'Content-Type': 'application/json',
    },
    body: JSON.stringify({
      sender: { email: from, name: fromName },
      to: [{ email: to }],
      subject,
      textContent: text,
      htmlContent: `<div style="font-family:system-ui,sans-serif;line-height:1.6">${escapeHtmlBody(text)}</div>`,
    }),
    signal: AbortSignal.timeout(10000),
  })
  if (!upstream.ok) {
    let detail = `Email provider returned HTTP ${upstream.status}`
    try {
      detail += providerDetail(await upstream.json())
    } catch {
      // Keep the status-only message.
    }
    throw new Error(detail)
  }
}

/**
 * Send one plain-text message. Brevo is tried first so any waitlist person
 * can receive mail on the free plan. Cloudflare is the fallback and reaches
 * only verified destination addresses on the free plan.
 * Throws a short, non-secret error when no provider can attempt delivery.
 */
export async function sendEmail(to: string, subject: string, text: string): Promise<void> {
  const fromRaw = process.env.WAITLIST_FROM_EMAIL
  const fromName = process.env.WAITLIST_FROM_NAME ?? 'Install Anything'
  if (!fromRaw || !emailConfigured()) throw new Error('Email delivery is not configured')
  const from = senderAddress(fromRaw)

  const errors: string[] = []
  if (process.env.BREVO_API_KEY) {
    try {
      await sendViaBrevo(to, subject, text, from, fromName)
      return
    } catch (error) {
      errors.push(error instanceof Error ? error.message : 'Brevo email failed')
    }
  }
  if (process.env.CLOUDFLARE_API_TOKEN && process.env.CLOUDFLARE_ACCOUNT_ID) {
    try {
      await sendViaCloudflare(to, subject, text, from, fromName)
      return
    } catch (error) {
      errors.push(error instanceof Error ? error.message : 'Cloudflare email failed')
    }
  }
  throw new Error(errors.join('; ') || 'Email delivery is not configured')
}
