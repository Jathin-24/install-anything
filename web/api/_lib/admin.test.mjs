import assert from 'node:assert/strict'
import test from 'node:test'
import confirm from '../confirm.ts'
import unsubscribe from '../unsubscribe.ts'
import adminHandler from '../admin/[action].ts'

const session = (req, res) => adminHandler({ ...req, url: '/api/admin/session' }, res)
const login = (req, res) => adminHandler({ ...req, url: '/api/admin/login' }, res)
const waitlistAdmin = (req, res) => adminHandler(req, res)
const exportCsv = (req, res) => adminHandler({ ...req, url: '/api/admin/export' }, res)
const removeRow = (req, res) => adminHandler({ ...req, url: '/api/admin/remove' }, res)
const testEmail = (req, res) => adminHandler({ ...req, url: '/api/admin/test' }, res)
const announce = (req, res) => adminHandler({ ...req, url: '/api/admin/announce' }, res)

const adminEmail = 'owner@example.org'

function responseMock() {
  const headers = {}
  return {
    code: 200,
    body: undefined,
    headers,
    status(code) {
      this.code = code
      return this
    },
    json(value) {
      this.body = value
    },
    end(chunk) {
      this.body = chunk
    },
    setHeader(name, value) {
      headers[name] = value
    },
  }
}

function requestMock({ url = '/api/admin/waitlist', authorization, body, origin = 'https://launch.example', contentType = 'application/json' } = {}) {
  const headers = { origin, 'x-vercel-forwarded-for': '203.0.113.17' }
  if (contentType) headers['content-type'] = contentType
  if (authorization) headers.authorization = authorization
  return { method: body === undefined ? 'GET' : 'POST', url, body, headers }
}

function configure(t, {
  userEmail = adminEmail,
  userStatus = 200,
  tokenStatus = 200,
  claimBatches = [],
  emailFails = false,
  entries = [],
  total = 0,
  rateAllowed = true,
} = {}) {
  const keys = [
    'PUBLIC_SITE_ORIGIN',
    'SUPABASE_URL',
    'SUPABASE_SERVICE_ROLE_KEY',
    'SUPABASE_ANON_KEY',
    'ADMIN_EMAILS',
    'BREVO_API_KEY',
    'WAITLIST_FROM_EMAIL',
    'WAITLIST_FROM_NAME',
    'RATE_LIMIT_SECRET',
  ]
  const oldValues = Object.fromEntries(keys.map((key) => [key, process.env[key]]))
  for (const [key, value] of Object.entries({
    PUBLIC_SITE_ORIGIN: 'https://launch.example',
    SUPABASE_URL: 'https://project.supabase.co',
    SUPABASE_SERVICE_ROLE_KEY: 'server-only-test-key',
    SUPABASE_ANON_KEY: 'public-test-anon-key',
    ADMIN_EMAILS: `other@example.org, ${adminEmail}`,
    BREVO_API_KEY: 'xkeysib-test-key',
    WAITLIST_FROM_EMAIL: 'launch@example.org',
    WAITLIST_FROM_NAME: 'Install Anything',
    RATE_LIMIT_SECRET: 'test-secret-with-more-than-thirty-two-characters',
  })) process.env[key] = value

  const oldFetch = globalThis.fetch
  const batches = [...claimBatches]
  const calls = { all: [], claims: [], finishes: [], emails: [], listUrls: [] }
  globalThis.fetch = async (input, init = {}) => {
    const url = String(input)
    const payload = init.body ? String(init.body) : ''
    calls.all.push({ url, body: payload })
    if (url.endsWith('/auth/v1/user')) {
      return userStatus === 200
        ? Response.json({ email: userEmail })
        : Response.json({ message: 'invalid token' }, { status: userStatus })
    }
    if (url.includes('/auth/v1/token')) {
      if (tokenStatus !== 200) return Response.json({ error: 'invalid_grant' }, { status: tokenStatus })
      return Response.json({ access_token: 's'.repeat(40), expires_in: 3600, user: { email: userEmail } })
    }
    if (url.endsWith('/consume_public_rate_limit')) return Response.json(rateAllowed)
    if (url.endsWith('/rpc/claim_waitlist_announcement')) {
      calls.claims.push(JSON.parse(payload))
      return Response.json(batches.shift() ?? [])
    }
    if (url.endsWith('/rpc/finish_waitlist_announcement')) {
      calls.finishes.push(JSON.parse(payload))
      return new Response(null, { status: 204 })
    }
    if (url.includes('/rest/v1/waitlist_submissions')) {
      if (init.method === 'PATCH') {
        return Response.json(/token=eq\.[a-f0-9]{64}/.test(url) ? [{ id: 'row-1' }] : [])
      }
      if (init.method === 'DELETE') return Response.json([{ id: 'row-1' }])
      calls.listUrls.push(url)
      return new Response(JSON.stringify(entries), {
        status: 200,
        headers: {
          'content-type': 'application/json',
          'content-range': entries.length ? `0-${entries.length - 1}/${total}` : `*/${total}`,
        },
      })
    }
    if (url === 'https://api.brevo.com/v3/smtp/email') {
      calls.emails.push(JSON.parse(payload))
      return emailFails
        ? Response.json({ code: 'invalid_parameter', message: 'sender not valid' }, { status: 400 })
        : Response.json({ messageId: '<email_1@example.org>' }, { status: 201 })
    }
    throw new Error(`Unexpected fetch URL: ${url}`)
  }

  t.after(() => {
    globalThis.fetch = oldFetch
    for (const key of keys) {
      if (oldValues[key] === undefined) delete process.env[key]
      else process.env[key] = oldValues[key]
    }
  })
  return calls
}

test('admin session rejects a missing access token before contacting Supabase', async (t) => {
  const calls = configure(t)
  const missing = responseMock()
  await session(requestMock(), missing)
  assert.equal(missing.code, 401)
  assert.equal(calls.all.length, 0)
})

test('admin session rejects an access token that Supabase rejects', async (t) => {
  const calls = configure(t, { userStatus: 401 })
  const invalid = responseMock()
  await session(requestMock({ authorization: `Bearer ${'x'.repeat(40)}` }), invalid)
  assert.equal(invalid.code, 401)
  assert.equal(calls.all.filter((call) => call.url.includes('/auth/v1/user')).length, 1)
})

test('admin session rejects a valid account that is not allowlisted', async (t) => {
  configure(t, { userEmail: 'stranger@example.org' })
  const response = responseMock()
  await session(requestMock({ authorization: `Bearer ${'x'.repeat(40)}` }), response)
  assert.equal(response.code, 403)
})

test('admin session accepts an allowlisted account', async (t) => {
  configure(t)
  const response = responseMock()
  await session(requestMock({ authorization: `Bearer ${'x'.repeat(40)}` }), response)
  assert.equal(response.code, 200)
  assert.deepEqual(response.body, { email: adminEmail })
})

test('admin login refuses a non-allowlisted email without contacting Supabase', async (t) => {
  const calls = configure(t)
  const response = responseMock()
  await login(requestMock({ body: { email: 'stranger@example.org', password: 'correct-horse' } }), response)
  assert.equal(response.code, 401)
  assert.equal(calls.all.length, 0)
})

test('admin login returns a session only for an allowlisted account', async (t) => {
  const calls = configure(t)
  const response = responseMock()
  await login(requestMock({ body: { email: adminEmail, password: 'correct-horse' } }), response)
  assert.equal(response.code, 200)
  assert.equal(response.body.email, adminEmail)
  assert.equal(typeof response.body.accessToken, 'string')
  assert.equal(calls.all.some((call) => call.url.includes('/auth/v1/token?grant_type=password')), true)
})

test('admin login rejects a compromised password for an allowlisted email', async (t) => {
  configure(t, { tokenStatus: 400 })
  const response = responseMock()
  await login(requestMock({ body: { email: adminEmail, password: 'wrong' } }), response)
  assert.equal(response.code, 401)
})

test('admin waitlist requires a session and returns a paginated list', async (t) => {
  const entries = [
    { id: '1', email: 'a@example.org', announcement_status: 'pending' },
    { id: '2', email: 'b@example.org', announcement_status: 'sent' },
  ]
  const calls = configure(t, { entries, total: 60 })

  const anonymous = responseMock()
  await waitlistAdmin(requestMock({ url: '/api/admin/waitlist?page=2&limit=25' }), anonymous)
  assert.equal(anonymous.code, 401)

  const response = responseMock()
  await waitlistAdmin(requestMock({
    url: '/api/admin/waitlist?page=2&limit=25',
    authorization: `Bearer ${'x'.repeat(40)}`,
  }), response)
  assert.equal(response.code, 200)
  assert.equal(response.body.page, 2)
  assert.equal(response.body.limit, 25)
  assert.equal(response.body.total, 60)
  assert.equal(response.body.hasMore, true)
  assert.equal(response.body.entries.length, 2)
  assert.equal(calls.listUrls[0].includes('offset=25'), true)
  assert.equal(calls.listUrls[0].includes('limit=25'), true)
  assert.equal(calls.listUrls.some((url) => url.includes('announcement_sent_at=gte.')), true)
})

test('admin waitlist rejects an unsafe page value', async (t) => {
  const calls = configure(t, { entries: [], total: 0 })
  const response = responseMock()
  await waitlistAdmin(requestMock({
    url: '/api/admin/waitlist?page=-4&limit=9999',
    authorization: `Bearer ${'x'.repeat(40)}`,
  }), response)
  assert.equal(response.code, 200)
  assert.equal(response.body.page, 1)
  assert.equal(response.body.limit, 25)
  assert.equal(calls.listUrls[0].includes('offset=0'), true)
})

test('announcement requires an explicit confirmation and admin session', async (t) => {
  const calls = configure(t, { claimBatches: [[{ id: '1', email: 'a@example.org' }]] })

  const anonymous = responseMock()
  await announce(requestMock({ body: { confirmation: 'send' } }), anonymous)
  assert.equal(anonymous.code, 401)

  const unconfirmed = responseMock()
  await announce(requestMock({
    body: { confirmation: 'yes' },
    authorization: `Bearer ${'x'.repeat(40)}`,
  }), unconfirmed)
  assert.equal(unconfirmed.code, 400)
  assert.equal(calls.claims.length, 0)
  assert.equal(calls.emails.length, 0)
})

test('announcement emails each claimed recipient once and records success', async (t) => {
  const calls = configure(t, {
    claimBatches: [[{ id: 'id-1', email: 'a@example.org' }], []],
  })
  const response = responseMock()
  await announce(requestMock({
    body: { confirmation: 'send', subject: 'Launch', message: 'Hello there.' },
    authorization: `Bearer ${'x'.repeat(40)}`,
  }), response)

  assert.equal(response.code, 200)
  assert.equal(response.body.claimed, 1)
  assert.equal(response.body.sent, 1)
  assert.equal(response.body.failed, 0)
  assert.equal(calls.emails.length, 1)
  assert.deepEqual(calls.emails[0].to, [{ email: 'a@example.org' }])
  assert.deepEqual(calls.emails[0].sender, { email: 'launch@example.org', name: 'Install Anything' })
  assert.equal(calls.emails[0].textContent.includes('Hello there.'), true)
  assert.equal(calls.emails[0].textContent.includes('launch waitlist'), true)
  assert.equal(calls.finishes.length, 1)
  assert.deepEqual(calls.finishes[0], { p_id: 'id-1', p_success: true, p_error: null })
})

test('announcement records a provider failure so the next run retries it', async (t) => {
  const calls = configure(t, {
    claimBatches: [[{ id: 'id-2', email: 'b@example.org' }], []],
    emailFails: true,
  })
  const response = responseMock()
  await announce(requestMock({
    body: { confirmation: 'send' },
    authorization: `Bearer ${'x'.repeat(40)}`,
  }), response)

  assert.equal(response.code, 200)
  assert.equal(response.body.sent, 0)
  assert.equal(response.body.failed, 1)
  assert.equal(response.body.errors[0].email, 'b@example.org')
  assert.equal(calls.finishes[0].p_success, false)
  assert.equal(calls.finishes[0].p_error.includes('400'), true)
})

test('announcement excludes already-attempted ids from later claims in the same run', async (t) => {
  const firstBatch = Array.from({ length: 10 }, (_, index) => ({ id: `id-${index}`, email: `user${index}@example.org` }))
  const calls = configure(t, { claimBatches: [firstBatch, []] })
  const response = responseMock()
  await announce(requestMock({
    body: { confirmation: 'send' },
    authorization: `Bearer ${'x'.repeat(40)}`,
  }), response)

  assert.equal(response.code, 200)
  assert.equal(response.body.claimed, 10)
  assert.equal(response.body.sent, 10)
  assert.equal(response.body.hasMore, false)
  assert.equal(calls.claims.length, 2)
  assert.equal(calls.claims[1].p_exclude.length, 10)
  assert.equal(calls.emails.length, 10)
})

test('announcement reports a waitlist service failure without sending', async (t) => {
  const calls = configure(t)
  globalThis.fetch = async (input) => {
    const url = String(input)
    if (url.endsWith('/auth/v1/user')) return Response.json({ email: adminEmail })
    if (url.endsWith('/rpc/claim_waitlist_announcement')) return Response.json({ message: 'bad' }, { status: 500 })
    throw new Error(`Unexpected fetch URL: ${url}`)
  }
  const response = responseMock()
  await announce(requestMock({
    body: { confirmation: 'send' },
    authorization: `Bearer ${'x'.repeat(40)}`,
  }), response)
  assert.equal(response.code, 502)
  assert.equal(response.body.sent, 0)
  assert.equal(calls.emails.length, 0)
})

test('waitlist export requires a session and escapes formula cells', async (t) => {
  const entries = [{
    email: '=cmd|calc',
    name: 'Ada',
    role: 'student',
    confirmed_at: '2026-01-02T00:00:00Z',
    announcement_status: 'pending',
    announcement_sent_at: null,
  }]
  configure(t, { entries })

  const anonymous = responseMock()
  await exportCsv(requestMock(), anonymous)
  assert.equal(anonymous.code, 401)

  const response = responseMock()
  await exportCsv(requestMock({ authorization: `Bearer ${'x'.repeat(40)}` }), response)
  assert.equal(response.code, 200)
  assert.equal(String(response.body).startsWith('email,name,role'), true)
  assert.equal(String(response.body).includes(`"'=cmd|calc"`), true)
})

test('waitlist removal needs confirmation and a valid id', async (t) => {
  configure(t)
  const authorization = `Bearer ${'x'.repeat(40)}`
  const unconfirmed = responseMock()
  await removeRow(requestMock({ authorization, body: { id: '11111111-1111-1111-1111-111111111111' } }), unconfirmed)
  assert.equal(unconfirmed.code, 400)

  const badId = responseMock()
  await removeRow(requestMock({ authorization, body: { id: 'not-a-uuid', confirmation: 'remove' } }), badId)
  assert.equal(badId.code, 400)

  const response = responseMock()
  await removeRow(requestMock({ authorization, body: { id: '11111111-1111-1111-1111-111111111111', confirmation: 'remove' } }), response)
  assert.equal(response.code, 200)
  assert.deepEqual(response.body, { removed: 1 })
})

test('test email refuses an address outside the admin allowlist', async (t) => {
  const calls = configure(t)
  const authorization = `Bearer ${'x'.repeat(40)}`

  const bad = responseMock()
  await testEmail(requestMock({ authorization, body: { to: 'stranger@example.org' } }), bad)
  assert.equal(bad.code, 400)
  assert.equal(calls.emails.length, 0)

  const good = responseMock()
  await testEmail(requestMock({ authorization, body: {} }), good)
  assert.equal(good.code, 200)
  assert.equal(calls.emails.length, 1)
  assert.deepEqual(calls.emails[0].to, [{ email: adminEmail }])
})

test('confirmation link marks the row and rejects a bad token', async (t) => {
  configure(t)
  const bad = responseMock()
  await confirm(requestMock({ url: '/api/confirm?token=abc' }), bad)
  assert.equal(bad.code, 400)

  const good = responseMock()
  await confirm(requestMock({ url: `/api/confirm?token=${'a'.repeat(64)}` }), good)
  assert.equal(good.code, 200)
  assert.equal(String(good.body).includes('You are on the list'), true)
})

test('unsubscribe link clears the row and rejects a bad token', async (t) => {
  configure(t)
  const bad = responseMock()
  await unsubscribe(requestMock({ url: '/api/unsubscribe?token=abc' }), bad)
  assert.equal(bad.code, 400)

  const good = responseMock()
  await unsubscribe(requestMock({ url: `/api/unsubscribe?token=${'b'.repeat(64)}` }), good)
  assert.equal(good.code, 200)
  assert.equal(String(good.body).includes('nsubscribed'), true)
})

const analytics = (req, res) => adminHandler({ ...req, url: '/api/admin/analytics' }, res)

test('admin analytics requires a session and returns null counts when the table is missing', async (t) => {
  configure(t, { entries: [], total: 0 })
  const anonymous = responseMock()
  await analytics(requestMock({ url: '/api/admin/analytics' }), anonymous)
  assert.equal(anonymous.code, 401)

  // The default mock returns [] for every REST read with no content-range,
  // so counts stay null and available is false. That is the safe missing-
  // table shape the admin page shows as a short note.
  const response = responseMock()
  await analytics(requestMock({
    url: '/api/admin/analytics',
    authorization: `Bearer ${'x'.repeat(40)}`,
  }), response)
  assert.equal(response.code, 200)
  assert.equal(response.body.available, false)
  assert.equal(response.body.pageViewsTotal, null)
  assert.deepEqual(response.body.topCopied, [])
})

test('admin tool reset needs confirmation and a valid name', async (t) => {
  configure(t)
  const authorization = `Bearer ${'x'.repeat(40)}`
  // A reset must use DELETE with confirmation=reset. The DELETE guard
  // below is the real check; the save path is covered by the tools tests.

  const badName = responseMock()
  await adminHandler({
    method: 'DELETE',
    url: '/api/admin/tools',
    headers: { origin: 'https://launch.example', 'content-type': 'application/json', authorization },
    body: { name: 'Bad Name!', confirmation: 'reset' },
  }, badName)
  assert.equal(badName.code, 400)

  const noConfirm = responseMock()
  await adminHandler({
    method: 'DELETE',
    url: '/api/admin/tools',
    headers: { origin: 'https://launch.example', 'content-type': 'application/json', authorization },
    body: { name: 'node' },
  }, noConfirm)
  assert.equal(noConfirm.code, 400)
})

