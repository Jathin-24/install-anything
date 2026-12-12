import { useEffect, useRef, useState, type FormEvent } from 'react'

type Turnstile = {
  render: (
    element: HTMLElement,
    options: {
      sitekey: string
      callback: (token: string) => void
      'expired-callback': () => void
      'error-callback': () => void
    },
  ) => string
  remove: (widgetId: string) => void
}

declare global {
  interface Window {
    turnstile?: Turnstile
  }
}

type SubmissionState = { kind: 'idle' | 'pending' | 'success' | 'error'; message: string }

const siteKey = import.meta.env.VITE_TURNSTILE_SITE_KEY ?? ''
let turnstileScript: Promise<void> | undefined

function loadTurnstile(): Promise<void> {
  if (window.turnstile) return Promise.resolve()
  if (turnstileScript) return turnstileScript
  turnstileScript = new Promise((resolve, reject) => {
    const script = document.createElement('script')
    script.src = 'https://challenges.cloudflare.com/turnstile/v0/api.js?render=explicit'
    script.async = true
    script.defer = true
    script.onload = () => resolve()
    script.onerror = () => reject(new Error('Could not load the bot-protection challenge.'))
    document.head.appendChild(script)
  })
  return turnstileScript
}

function Challenge({ onToken }: { onToken: (token: string) => void }) {
  const element = useRef<HTMLDivElement>(null)
  const [error, setError] = useState('')

  useEffect(() => {
    let active = true
    let widgetId: string | undefined
    void loadTurnstile()
      .then(() => {
        if (!active || !element.current || !window.turnstile) return
        widgetId = window.turnstile.render(element.current, {
          sitekey: siteKey,
          callback: onToken,
          'expired-callback': () => onToken(''),
          'error-callback': () => {
            onToken('')
            setError('Bot check is temporarily unavailable. Refresh the page and try again.')
          },
        })
      })
      .catch((cause: unknown) => {
        if (active) setError(cause instanceof Error ? cause.message : 'Bot check could not be loaded.')
      })
    return () => {
      active = false
      if (widgetId) window.turnstile?.remove(widgetId)
    }
  }, [onToken])

  return (
    <div>
      <div ref={element} />
      {error && <span className="field-error" role="alert">{error}</span>}
    </div>
  )
}

function Honeypot() {
  return (
    <label className="bot-field" aria-hidden="true">
      Leave this field empty
      <input name="website" tabIndex={-1} autoComplete="off" />
    </label>
  )
}

async function postForm(path: string, value: Record<string, unknown>): Promise<string> {
  const response = await fetch(path, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(value),
    cache: 'no-store',
  })
  let result: { message?: string; error?: string } = {}
  try {
    result = await response.json() as { message?: string; error?: string }
  } catch {
    throw new Error(`The server returned an unexpected response (${response.status}).`)
  }
  if (!response.ok) throw new Error(result.error || `Request failed (${response.status}).`)
  if (!result.message) throw new Error('The server did not confirm the submission.')
  return result.message
}

function formError(error: unknown): string {
  return error instanceof Error ? error.message : 'The request could not be completed. Please try again later.'
}

function WaitlistForm() {
  const [name, setName] = useState('')
  const [email, setEmail] = useState('')
  const [role, setRole] = useState('')
  const [consent, setConsent] = useState(false)
  const [token, setToken] = useState('')
  const [captchaVersion, setCaptchaVersion] = useState(0)
  const [state, setState] = useState<SubmissionState>({ kind: 'idle', message: '' })
  const configured = Boolean(siteKey)

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    setState({ kind: 'pending', message: 'Submitting your request…' })
    try {
      const message = await postForm('/api/waitlist', {
        name,
        email,
        role,
        consent,
        turnstileToken: token,
        website: new FormData(event.currentTarget).get('website'),
      })
      setName('')
      setEmail('')
      setRole('')
      setConsent(false)
      setToken('')
      setCaptchaVersion((current) => current + 1)
      setState({ kind: 'success', message })
    } catch (error) {
      setState({ kind: 'error', message: formError(error) })
    }
  }

  return (
    <article className="intake-card">
      <span className="eyebrow">EARLY ACCESS</span>
      <h3>Join the launch waitlist</h3>
      <p>Get a launch update when the public recipe catalog is ready. This does not create an account.</p>
      <form className="intake-form" onSubmit={(event) => void submit(event)}>
        <Honeypot />
        <label>
          Email address
          <input type="email" autoComplete="email" required maxLength={254} value={email} onChange={(event) => setEmail(event.target.value)} />
        </label>
        <label>
          Name <span className="optional">(optional)</span>
          <input autoComplete="name" maxLength={80} value={name} onChange={(event) => setName(event.target.value)} />
        </label>
        <label>
          I am a… <span className="optional">(optional)</span>
          <select value={role} onChange={(event) => setRole(event.target.value)}>
            <option value="">Prefer not to say</option>
            <option value="student">Student</option>
            <option value="educator">Educator or mentor</option>
            <option value="maintainer">Project maintainer</option>
            <option value="other">Other</option>
          </select>
        </label>
        <label className="consent-row">
          <input type="checkbox" required checked={consent} onChange={(event) => setConsent(event.target.checked)} />
          <span>Email me about this launch and waitlist only. I can ask for deletion at any time.</span>
        </label>
        {configured
          ? <Challenge key={captchaVersion} onToken={setToken} />
          : <p className="setup-notice">Waitlist is not open yet; secure form settings have not been configured.</p>}
        <button className="button primary full-button" type="submit" disabled={!configured || !token || state.kind === 'pending'}>
          {state.kind === 'pending' ? 'Submitting…' : 'Join the waitlist'}
        </button>
        {state.message && <p className={`form-message ${state.kind}`} role={state.kind === 'error' ? 'alert' : 'status'}>{state.message}</p>}
      </form>
    </article>
  )
}

function RepositoryRequestForm() {
  const [repositoryUrl, setRepositoryUrl] = useState('')
  const [projectName, setProjectName] = useState('')
  const [description, setDescription] = useState('')
  const [contactEmail, setContactEmail] = useState('')
  const [contactConsent, setContactConsent] = useState(false)
  const [token, setToken] = useState('')
  const [captchaVersion, setCaptchaVersion] = useState(0)
  const [state, setState] = useState<SubmissionState>({ kind: 'idle', message: '' })
  const configured = Boolean(siteKey)

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    setState({ kind: 'pending', message: 'Submitting your request…' })
    try {
      const message = await postForm('/api/repository-requests', {
        repositoryUrl,
        projectName,
        description,
        contactEmail,
        contactConsent,
        turnstileToken: token,
        website: new FormData(event.currentTarget).get('website'),
      })
      setRepositoryUrl('')
      setProjectName('')
      setDescription('')
      setContactEmail('')
      setContactConsent(false)
      setToken('')
      setCaptchaVersion((current) => current + 1)
      setState({ kind: 'success', message })
    } catch (error) {
      setState({ kind: 'error', message: formError(error) })
    }
  }

  return (
    <article className="intake-card">
      <span className="eyebrow">HELP SHAPE THE CATALOG</span>
      <h3>Request a project recipe</h3>
      <p>Suggest a public GitHub project. Requests are reviewed by the maintainer; submission does not publish or install anything.</p>
      <form className="intake-form" onSubmit={(event) => void submit(event)}>
        <Honeypot />
        <label>
          GitHub repository URL
          <input type="url" required maxLength={256} placeholder="https://github.com/owner/repository" value={repositoryUrl} onChange={(event) => setRepositoryUrl(event.target.value)} />
        </label>
        <label>
          Project name
          <input required maxLength={100} value={projectName} onChange={(event) => setProjectName(event.target.value)} />
        </label>
        <label>
          What setup should the recipe simplify?
          <textarea required maxLength={1200} rows={4} value={description} onChange={(event) => setDescription(event.target.value)} />
        </label>
        <label>
          Email for a reply <span className="optional">(optional)</span>
          <input
            type="email"
            autoComplete="email"
            maxLength={254}
            value={contactEmail}
            onChange={(event) => {
              setContactEmail(event.target.value)
              if (!event.target.value) setContactConsent(false)
            }}
          />
        </label>
        {contactEmail && (
          <label className="consent-row">
            <input type="checkbox" required checked={contactConsent} onChange={(event) => setContactConsent(event.target.checked)} />
            <span>The maintainer may use this email to reply to this request only.</span>
          </label>
        )}
        {configured
          ? <Challenge key={captchaVersion} onToken={setToken} />
          : <p className="setup-notice">Project requests are not open yet; secure form settings have not been configured.</p>}
        <button className="button primary full-button" type="submit" disabled={!configured || !token || state.kind === 'pending'}>
          {state.kind === 'pending' ? 'Submitting…' : 'Send project request'}
        </button>
        {state.message && <p className={`form-message ${state.kind}`} role={state.kind === 'error' ? 'alert' : 'status'}>{state.message}</p>}
      </form>
    </article>
  )
}

export default function PublicIntake() {
  return (
    <section className="community-grid" aria-label="Community requests">
      <WaitlistForm />
      <RepositoryRequestForm />
    </section>
  )
}
