import type { APIRequest, APIResponse } from './_lib/http.ts'
import { logBackendFailure } from './_lib/http.ts'

function page(title: string, message: string): string {
  const site = process.env.PUBLIC_SITE_ORIGIN?.replace(/\/$/, '') ?? '/'
  return `<!doctype html>
<html lang="en"><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="robots" content="noindex">
<title>${title} — Install Anything</title>
<style>
:root{color-scheme:dark}body{margin:0;min-height:100vh;display:grid;place-items:center;background:#0b0817;color:#f3f1ff;font:16px/1.65 system-ui,sans-serif;padding:24px}
main{max-width:520px;background:#ffffff0a;border:1px solid #ffffff1f;border-radius:16px;padding:32px}
h1{margin:0 0 12px;font-size:26px;letter-spacing:-.03em}p{margin:0 0 18px;color:#c9c4e4}
a{color:#c4b5fd}
</style></head>
<body><main><h1>${title}</h1><p>${message}</p><p><a href="${site}">← Back to Install Anything</a></p></main></body></html>`
}

function html(response: APIResponse, status: number, body: string): void {
  response.setHeader('Content-Type', 'text/html; charset=utf-8')
  response.setHeader('Cache-Control', 'no-store')
  response.setHeader('X-Robots-Tag', 'noindex')
  response.setHeader('Referrer-Policy', 'no-referrer')
  response.status(status).end(body)
}

export default async function handler(request: APIRequest, response: APIResponse): Promise<void> {
  if (request.method !== 'GET') {
    response.setHeader('Allow', 'GET')
    html(response, 405, page('Use the link from your email', 'Open the confirmation link from the email we sent you.'))
    return
  }
  const endpoint = process.env.SUPABASE_URL?.replace(/\/$/, '')
  const key = process.env.SUPABASE_SERVICE_ROLE_KEY
  const token = new URL(request.url ?? '/', 'https://confirm.invalid').searchParams.get('token') ?? ''
  if (!endpoint || !key) {
    html(response, 503, page('Not available yet', 'Email confirmation is not configured on this site yet. Try again later.'))
    return
  }
  if (!/^[a-f0-9]{64}$/.test(token)) {
    html(response, 400, page('This link is not valid', 'Check that you copied the whole link from the email.'))
    return
  }

  try {
    const upstream = await fetch(
      `${endpoint}/rest/v1/waitlist_submissions?confirm_token=eq.${token}&confirmed_at=is.null`,
      {
        method: 'PATCH',
        headers: {
          apikey: key,
          Authorization: `Bearer ${key}`,
          'Content-Type': 'application/json',
          Prefer: 'return=representation',
        },
        body: JSON.stringify({ confirmed_at: new Date().toISOString() }),
        signal: AbortSignal.timeout(5000),
      },
    )
    if (!upstream.ok) throw new Error(`Database update returned HTTP ${upstream.status}`)
    const rows: unknown = await upstream.json()
    if (!Array.isArray(rows)) throw new Error('Database returned an invalid response')
    if (!rows.length) {
      html(response, 409, page('Already confirmed or link expired', 'This address is either already confirmed or the link is no longer valid. You can join again from the website.'))
      return
    }
    html(response, 200, page('You are on the list', 'Your address is confirmed. We will send one launch update when the catalog is ready. You can unsubscribe from that message at any time.'))
  } catch (error) {
    logBackendFailure('Waitlist confirmation failed', error)
    html(response, 503, page('Please try again', 'We could not confirm your address right now. Open the link again in a few minutes.'))
  }
}
