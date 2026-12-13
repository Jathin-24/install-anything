/**
 * One handler for the two waitlist email links. A GET with a random token marks
 * one row, then shows a small page. No login is needed, and no other row changes.
 */

import type { APIRequest, APIResponse } from './http.ts'
import { logBackendFailure } from './http.ts'
import { supabaseBase, supabaseKey, supabaseRequest } from './supabase.ts'

export type PageText = { title: string; body: string }

export type TokenLink = {
  tokenColumn: 'confirm_token' | 'unsubscribe_token'
  patchColumn: 'confirmed_at' | 'unsubscribed_at'
  messages: {
    notConfigured: PageText
    invalid: PageText
    already: PageText
    success: PageText
    failed: PageText
  }
}

const TOKEN_PATTERN = /^[a-f0-9]{64}$/

export function isWaitlistToken(value: unknown): value is string {
  return typeof value === 'string' && TOKEN_PATTERN.test(value)
}

function sendPage(response: APIResponse, status: number, text: PageText): void {
  const site = process.env.PUBLIC_SITE_ORIGIN?.replace(/\/$/, '') ?? '/'
  const html = `<!doctype html>
<html lang="en"><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="robots" content="noindex">
<title>${text.title} — Install Anything</title>
<style>
:root{color-scheme:dark}body{margin:0;min-height:100vh;display:grid;place-items:center;background:#0b0817;color:#f3f1ff;font:16px/1.65 system-ui,sans-serif;padding:24px}
main{max-width:520px;background:#ffffff0a;border:1px solid #ffffff1f;border-radius:16px;padding:32px}
h1{margin:0 0 12px;font-size:26px;letter-spacing:-.03em}p{margin:0 0 18px;color:#c9c4e4}
a{color:#c4b5fd}
</style></head>
<body><main><h1>${text.title}</h1><p>${text.body}</p><p><a href="${site}">← Back to Install Anything</a></p></main></body></html>`
  response.setHeader('Content-Type', 'text/html; charset=utf-8')
  response.setHeader('Cache-Control', 'no-store')
  response.setHeader('X-Robots-Tag', 'noindex')
  response.setHeader('Referrer-Policy', 'no-referrer')
  response.status(status).end(html)
}

function tokenFrom(request: APIRequest): string {
  try {
    return new URL(request.url ?? '/', 'https://token.invalid').searchParams.get('token') ?? ''
  } catch {
    return ''
  }
}

export default async function tokenPage(
  request: APIRequest,
  response: APIResponse,
  link: TokenLink,
): Promise<void> {
  if (request.method !== 'GET') {
    response.setHeader('Allow', 'GET')
    sendPage(response, 405, {
      title: 'Use the link from your email',
      body: 'Open the link from the email we sent you.',
    })
    return
  }
  if (!supabaseBase() || !supabaseKey()) {
    sendPage(response, 503, link.messages.notConfigured)
    return
  }
  const token = tokenFrom(request)
  if (!isWaitlistToken(token)) {
    sendPage(response, 400, link.messages.invalid)
    return
  }

  try {
    const upstream = await supabaseRequest(
      `/rest/v1/waitlist_submissions?${link.tokenColumn}=eq.${token}&${link.patchColumn}=is.null`,
      {
        method: 'PATCH',
        body: { [link.patchColumn]: new Date().toISOString() },
        prefer: 'return=representation',
        timeout: 5000,
      },
    )
    if (!upstream.ok) throw new Error(`Database update returned HTTP ${upstream.status}`)
    const rows: unknown = await upstream.json()
    if (!Array.isArray(rows)) throw new Error('Database returned an invalid response')
    if (!rows.length) {
      sendPage(response, 409, link.messages.already)
      return
    }
    sendPage(response, 200, link.messages.success)
  } catch (error) {
    logBackendFailure(`Waitlist ${link.patchColumn} update failed`, error)
    sendPage(response, 503, link.messages.failed)
  }
}
