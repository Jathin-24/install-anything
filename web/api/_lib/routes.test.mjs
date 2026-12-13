import assert from 'node:assert/strict'
import test from 'node:test'
import repositoryRequests from '../repository-requests.ts'
import telemetry from '../telemetry.ts'
import waitlist from '../waitlist.ts'
import events from '../events.ts'

function responseMock() {
  return {
    code: 200,
    body: undefined,
    headers: {},
    status(code) {
      this.code = code
      return this
    },
    json(value) {
      this.body = value
    },
    end() {},
    setHeader(name, value) {
      this.headers[name] = value
    },
  }
}

function requestMock(body, overrides = {}) {
  return {
    method: 'POST',
    body,
    headers: {
      origin: 'https://launch.example',
      'content-type': 'application/json',
      'x-vercel-forwarded-for': '203.0.113.17',
      ...overrides,
    },
  }
}

function configure(t, { rateAllowed = true, challengeValid = true } = {}) {
  const keys = [
    'PUBLIC_SITE_ORIGIN',
    'SUPABASE_URL',
    'SUPABASE_SERVICE_ROLE_KEY',
    'RATE_LIMIT_SECRET',
    'TURNSTILE_SECRET_KEY',
    'BREVO_API_KEY',
    'WAITLIST_FROM_EMAIL',
  ]
  const oldValues = Object.fromEntries(keys.map((key) => [key, process.env[key]]))
  for (const [key, value] of Object.entries({
    PUBLIC_SITE_ORIGIN: 'https://launch.example',
    SUPABASE_URL: 'https://project.supabase.co',
    SUPABASE_SERVICE_ROLE_KEY: 'server-only-test-key',
    RATE_LIMIT_SECRET: 'test-secret-with-more-than-thirty-two-characters',
    TURNSTILE_SECRET_KEY: 'turnstile-server-secret',
    BREVO_API_KEY: 'xkeysib-test-key',
    WAITLIST_FROM_EMAIL: 'launch@example.org',
  })) process.env[key] = value

  const oldFetch = globalThis.fetch
  const calls = []
  globalThis.fetch = async (input, init = {}) => {
    const url = String(input)
    const payload = init.body ? String(init.body) : ''
    calls.push({ url, init, payload })
    if (url.endsWith('/siteverify')) {
      return Response.json({ success: challengeValid, hostname: 'launch.example' })
    }
    if (url.endsWith('/consume_public_rate_limit')) {
      return Response.json(rateAllowed)
    }
    if (url === 'https://api.brevo.com/v3/smtp/email') return Response.json({ messageId: '<test@example.org>' }, { status: 201 })
    if (url.includes('/rest/v1/')) {
      return init.method === 'GET' ? Response.json([]) : new Response(null, { status: 201 })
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

test('waitlist accepts same-origin consent, verifies challenge, and stores normalized data only', async (t) => {
  const calls = configure(t)
  const response = responseMock()
  await waitlist(requestMock({
    email: ' Learner@Example.org ',
    consent: true,
    turnstileToken: 'valid-challenge',
    website: '',
  }), response)

  assert.equal(response.code, 202)
  assert.equal(calls[0].url.endsWith('/consume_public_rate_limit'), true)
  assert.equal(calls[1].url.endsWith('/siteverify'), true)
  const insert = calls.find((call) => call.init.method === 'POST' && call.payload.includes('consent_version'))
  const stored = JSON.parse(insert.payload)
  assert.equal(stored.email, 'learner@example.org')
  assert.equal(stored.consent_version, 'launch-2026-01')
  assert.equal('turnstileToken' in stored, false)
  assert.match(stored.confirm_token, /^[a-f0-9]{64}$/)
  assert.match(stored.unsubscribe_token, /^[a-f0-9]{64}$/)
  assert.equal('confirmed_at' in stored, false)
  assert.equal(calls[0].payload.includes('203.0.113.17'), false)
  assert.equal(response.headers['Cache-Control'], 'no-store')
  const mail = calls.find((call) => call.url === 'https://api.brevo.com/v3/smtp/email')
  const mailBody = JSON.parse(mail.payload)
  assert.equal(mailBody.subject.includes('Confirm'), true)
  assert.equal(mailBody.textContent.includes(`/api/confirm?token=${stored.confirm_token}`), true)
})

test('waitlist rejects cross-origin submissions before contacting services', async (t) => {
  const calls = configure(t)
  const response = responseMock()
  await waitlist(requestMock({}, { origin: 'https://attacker.example' }), response)
  assert.equal(response.code, 403)
  assert.equal(calls.length, 0)
})

test('waitlist rejects malformed origin and non-JSON requests', async (t) => {
  const calls = configure(t)
  const originResponse = responseMock()
  await waitlist(requestMock({}, { origin: 'https://launch.example/path' }), originResponse)
  assert.equal(originResponse.code, 403)

  const contentTypeResponse = responseMock()
  await waitlist(requestMock({}, { 'content-type': 'application/jsonp' }), contentTypeResponse)
  assert.equal(contentTypeResponse.code, 415)
  assert.equal(calls.length, 0)
})

test('waitlist rejects honeypot submissions and reports missing server configuration', async (t) => {
  const calls = configure(t)
  const botResponse = responseMock()
  await waitlist(requestMock({ website: 'filled by bot' }), botResponse)
  assert.equal(botResponse.code, 400)
  assert.equal(calls.length, 0)

  delete process.env.SUPABASE_SERVICE_ROLE_KEY
  const missingConfigResponse = responseMock()
  await waitlist(requestMock({}), missingConfigResponse)
  assert.equal(missingConfigResponse.code, 503)
})

test('waitlist enforces database rate limits and Turnstile before insert', async (t) => {
  const calls = configure(t, { rateAllowed: false })
  const response = responseMock()
  await waitlist(requestMock({
    email: 'learner@example.org',
    consent: true,
    turnstileToken: 'valid-challenge',
  }), response)
  assert.equal(response.code, 429)
  assert.equal(calls.length, 1)

  const challengeCalls = configure(t, { challengeValid: false })
  const challengeResponse = responseMock()
  await waitlist(requestMock({
    email: 'learner@example.org',
    consent: true,
    turnstileToken: 'invalid-challenge',
  }), challengeResponse)
  assert.equal(challengeResponse.code, 400)
  assert.equal(challengeCalls.some((call) => call.url.includes('/rest/v1/waitlist_submissions')), false)
})

test('repository requests persist only validated fields after bot checks', async (t) => {
  const calls = configure(t)
  const response = responseMock()
  await repositoryRequests(requestMock({
    repositoryUrl: 'https://github.com/team/project',
    projectName: 'Project',
    description: 'Please support this setup.',
    contactEmail: 'maintainer@example.org',
    contactConsent: true,
    turnstileToken: 'valid-challenge',
  }), response)

  assert.equal(response.code, 202)
  const insert = calls.find((call) => call.url.includes('/rest/v1/repository_requests'))
  assert.ok(insert)
  const stored = JSON.parse(insert.payload)
  assert.equal(stored.repository_url, 'https://github.com/team/project')
  assert.equal(stored.contact_email, 'maintainer@example.org')
  assert.equal('turnstileToken' in stored, false)
})

test('telemetry stores only allowlisted aggregate fields', async (t) => {
  const calls = configure(t)
  const response = responseMock()
  await telemetry(requestMock({
    event_id: 'a'.repeat(32),
    cli_version: '1.2.3',
    os: 'windows',
    arch: 'amd64',
  }, { origin: undefined }), response)

  assert.equal(response.code, 204)
  const insert = calls.find((call) => call.url.includes('/rest/v1/install_events'))
  assert.ok(insert)
  assert.deepEqual(JSON.parse(insert.payload), {
    event_id: 'a'.repeat(32),
    cli_version: '1.2.3',
    os: 'windows',
    arch: 'amd64',
  })
})

test('site events store only the counter fields and reject bad input before services', async (t) => {
  const calls = configure(t)
  const good = responseMock()
  await events(requestMock({ type: 'copy_command', path: '/tools/node', tool: 'node' }), good)
  assert.equal(good.code, 204)
  const insert = calls.find((call) => call.url.includes('/rest/v1/site_events'))
  assert.ok(insert)
  assert.deepEqual(JSON.parse(insert.payload), {
    event_type: 'copy_command',
    path: '/tools/node',
    tool_name: 'node',
  })

  const badType = responseMock()
  await events(requestMock({ type: 'purchase', path: '/' }), badType)
  assert.equal(badType.code, 400)

  const badPath = responseMock()
  await events(requestMock({ type: 'page_view', path: 'no-slash' }), badPath)
  assert.equal(badPath.code, 400)

  const crossOrigin = responseMock()
  await events(requestMock({ type: 'page_view', path: '/' }, { origin: 'https://attacker.example' }), crossOrigin)
  assert.equal(crossOrigin.code, 403)
})

