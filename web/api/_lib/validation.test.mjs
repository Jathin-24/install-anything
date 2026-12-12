import assert from 'node:assert/strict'
import test from 'node:test'
import { validateInstallEvent, validateRepositoryRequest, validateWaitlist } from './validation.ts'

test('waitlist requires consent and normalizes email', () => {
  const valid = validateWaitlist({
    email: '  Learner@Example.org ',
    consent: true,
    turnstileToken: 'challenge-token',
  })
  assert.equal(valid.ok, true)
  if (valid.ok) assert.equal(valid.value.email, 'learner@example.org')
  assert.equal(validateWaitlist({
    email: 'learner@example.org',
    consent: false,
    turnstileToken: 'challenge-token',
  }).ok, false)
})

test('repository requests accept only a canonical public GitHub repository URL', () => {
  const valid = validateRepositoryRequest({
    repositoryUrl: 'https://github.com/Team/project',
    projectName: 'Project',
    description: 'Please add a verified setup.',
    turnstileToken: 'challenge-token',
  })
  assert.equal(valid.ok, true)
  if (valid.ok) assert.equal(valid.value.repositoryUrl, 'https://github.com/Team/project')

  for (const repositoryUrl of [
    'https://github.com/Team/project/issues',
    'https://github.com.evil.example/Team/project',
    'https://user@github.com/Team/project',
    'http://github.com/Team/project',
  ]) {
    assert.equal(validateRepositoryRequest({
      repositoryUrl,
      projectName: 'Project',
      description: 'Request',
      turnstileToken: 'challenge-token',
    }).ok, false, repositoryUrl)
  }
})

test('repository contact email requires explicit reply consent', () => {
  const request = {
    repositoryUrl: 'https://github.com/Team/project',
    projectName: 'Project',
    description: 'Request',
    contactEmail: 'maintainer@example.org',
    turnstileToken: 'challenge-token',
  }
  assert.equal(validateRepositoryRequest(request).ok, false)
  assert.equal(validateRepositoryRequest({ ...request, contactConsent: true }).ok, true)
})

test('install metrics accept only the minimal event shape', () => {
  assert.equal(validateInstallEvent({
    event_id: 'a'.repeat(32),
    cli_version: '1.2.3',
    os: 'windows',
    arch: 'amd64',
  }).ok, true)
  assert.equal(validateInstallEvent({
    event_id: 'a'.repeat(32),
    cli_version: '1.2.3',
    os: 'windows',
    arch: 'amd64',
    email: 'unexpected@example.org',
  }).ok, false)
})
