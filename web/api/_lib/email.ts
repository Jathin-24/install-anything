/** Shared email delivery for the launch message and the confirmation mail. */

/** Accept "Name <address>" or a plain address and return the bare address. */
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

/**
 * Send one plain-text message through the Brevo email API.
 * Throws a short, non-secret error when delivery cannot be attempted.
 */
export async function sendEmail(to: string, subject: string, text: string): Promise<void> {
  const apiKey = process.env.BREVO_API_KEY
  const from = process.env.WAITLIST_FROM_EMAIL
  const fromName = process.env.WAITLIST_FROM_NAME ?? 'Install Anything'
  if (!apiKey || !from) throw new Error('Email delivery is not configured')
  const upstream = await fetch('https://api.brevo.com/v3/smtp/email', {
    method: 'POST',
    headers: {
      'api-key': apiKey,
      Accept: 'application/json',
      'Content-Type': 'application/json',
    },
    body: JSON.stringify({
      sender: { email: senderAddress(from), name: fromName },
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
      const payload: unknown = await upstream.json()
      const message = payload !== null && typeof payload === 'object'
        ? (payload as { message?: unknown }).message
        : null
      if (typeof message === 'string' && message) detail = `${detail}: ${message.slice(0, 120)}`
    } catch {
      // Keep the status-only message.
    }
    throw new Error(detail)
  }
}
