import { useCallback, useEffect, useState, type FormEvent } from 'react'
import './admin.css'
import { LogoMark } from './Logo.tsx'
import { ToolIcon } from './ToolIcon.tsx'
import { fetchToolOverrides, type ToolOverride } from './lib/tools.ts'

type Entry = {
  id: string
  email: string
  name: string | null
  role: string | null
  consented_at: string
  confirmed_at: string | null
  unsubscribed_at: string | null
  created_at: string
  announcement_status: 'pending' | 'sending' | 'sent' | 'failed'
  announcement_sent_at: string | null
  announcement_attempts: number
  announcement_error: string | null
}

type Page = { page: number; limit: number; total: number; hasMore: boolean; sentToday: number | null; entries: Entry[] }
type SendSummary = { claimed: number; sent: number; failed: number; hasMore: boolean; errors?: { email: string; error?: string }[] }

const tokenKey = 'ia-admin-token'

async function api<T>(path: string, token: string, init: { method?: string; body?: unknown } = {}): Promise<T> {
  const response = await fetch(path, {
    method: init.method ?? 'GET',
    headers: {
      Authorization: `Bearer ${token}`,
      ...(init.body === undefined ? {} : { 'Content-Type': 'application/json' }),
    },
    body: init.body === undefined ? undefined : JSON.stringify(init.body),
    cache: 'no-store',
  })
  let payload: unknown = null
  try {
    payload = await response.json()
  } catch {
    payload = null
  }
  if (!response.ok) {
    const message = payload !== null && typeof payload === 'object' ? (payload as { error?: unknown }).error : null
    throw new Error(typeof message === 'string' ? message : `Request failed (${response.status}).`)
  }
  return payload as T
}

function formatDate(value: string | null): string {
  if (!value) return '—'
  const date = new Date(value)
  return Number.isNaN(date.getTime()) ? '—' : date.toISOString().slice(0, 10)
}

function AdminConsole() {
  const [token, setToken] = useState(() => sessionStorage.getItem(tokenKey) ?? '')
  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')
  const [signingIn, setSigningIn] = useState(false)
  const [loginError, setLoginError] = useState('')

  const [page, setPage] = useState<Page | null>(null)
  const [pageNumber, setPageNumber] = useState(1)
  const [loading, setLoading] = useState(false)
  const [listError, setListError] = useState('')
  const [notice, setNotice] = useState('')
  const [busyRow, setBusyRow] = useState('')
  const [testing, setTesting] = useState(false)

  const [subject, setSubject] = useState('')
  const [message, setMessage] = useState('')
  const [confirmed, setConfirmed] = useState(false)
  const [sending, setSending] = useState(false)
  const [summary, setSummary] = useState<SendSummary | null>(null)
  const [sendError, setSendError] = useState('')
  const [toolName, setToolName] = useState('')
  const [toolImage, setToolImage] = useState('')
  const [toolImageName, setToolImageName] = useState('')
  const [toolDescription, setToolDescription] = useState('')
  const [toolCommand, setToolCommand] = useState('')
  const [toolHidden, setToolHidden] = useState(false)
  const [savingTool, setSavingTool] = useState(false)
  const [toolError, setToolError] = useState('')
  const [toolEdits, setToolEdits] = useState<ToolOverride[]>([])

  const loadTools = useCallback(async () => {
    try { setToolEdits([...(await fetchToolOverrides()).values()]) } catch { /* keep empty */ }
  }, [])

  const signOut = useCallback(() => {
    sessionStorage.removeItem(tokenKey)
    setToken('')
    setPage(null)
    setPassword('')
  }, [])

  const loadPage = useCallback(async (nextToken: string, nextPage: number) => {
    setLoading(true)
    setListError('')
    try {
      const result = await api<Page>(`/api/admin/waitlist?page=${nextPage}&limit=25`, nextToken)
      setPage(result)
      setPageNumber(result.page)
    } catch (error) {
      const message = error instanceof Error ? error.message : 'The waitlist could not be loaded.'
      if (/sign in|session/i.test(message)) signOut()
      else setListError(message)
    } finally {
      setLoading(false)
    }
  }, [signOut])

  useEffect(() => {
    if (!token) return
    let active = true
    void api<{ email: string }>('/api/admin/session', token)
      .then(() => {
        if (active) { void loadPage(token, 1); void loadTools() }
      })
      .catch(() => {
        if (active) signOut()
      })
    return () => {
      active = false
    }
  }, [token, loadPage, loadTools, signOut])

  async function signIn(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    setSigningIn(true)
    setLoginError('')
    try {
      const response = await fetch('/api/admin/login', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ email, password }),
        cache: 'no-store',
      })
      const payload: unknown = await response.json().catch(() => null)
      if (!response.ok) {
        const detail = payload !== null && typeof payload === 'object' ? (payload as { error?: unknown }).error : null
        throw new Error(typeof detail === 'string' ? detail : `Sign-in failed (${response.status}).`)
      }
      const result = payload as { accessToken?: unknown; email?: unknown }
      if (typeof result.accessToken !== 'string' || !result.accessToken) throw new Error('Sign-in did not return a session.')
      sessionStorage.setItem(tokenKey, result.accessToken)
      setPassword('')
      setToken(result.accessToken)
    } catch (error) {
      setLoginError(error instanceof Error ? error.message : 'Sign-in failed.')
    } finally {
      setSigningIn(false)
    }
  }

  async function exportCsv() {
    setNotice('')
    try {
      const response = await fetch('/api/admin/export', {
        headers: { Authorization: `Bearer ${token}` },
        cache: 'no-store',
      })
      if (!response.ok) {
        const payload: unknown = await response.json().catch(() => null)
        const detail = payload !== null && typeof payload === 'object' ? (payload as { error?: unknown }).error : null
        throw new Error(typeof detail === 'string' ? detail : `Export failed (${response.status}).`)
      }
      const blob = await response.blob()
      const url = URL.createObjectURL(blob)
      const anchor = document.createElement('a')
      anchor.href = url
      anchor.download = `install-anything-waitlist-${new Date().toISOString().slice(0, 10)}.csv`
      document.body.appendChild(anchor)
      anchor.click()
      anchor.remove()
      window.setTimeout(() => URL.revokeObjectURL(url), 1000)
      setNotice('CSV downloaded.')
    } catch (error) {
      setNotice(error instanceof Error ? error.message : 'The export failed.')
    }
  }

  async function sendTest() {
    setTesting(true)
    setNotice('')
    try {
      const result = await api<{ sent: number; to: string }>('/api/admin/test', token, { method: 'POST', body: {} })
      setNotice(`Test message sent to ${result.to}.`)
    } catch (error) {
      setNotice(error instanceof Error ? error.message : 'The test message failed.')
    } finally {
      setTesting(false)
    }
  }

  async function removeEntry(entry: Entry) {
    if (!window.confirm(`Remove ${entry.email} from the waitlist? This cannot be undone.`)) return
    setBusyRow(entry.id)
    setNotice('')
    try {
      await api<{ removed: number }>('/api/admin/remove', token, {
        method: 'POST',
        body: { id: entry.id, confirmation: 'remove' },
      })
      setNotice(`${entry.email} removed.`)
      await loadPage(token, pageNumber)
    } catch (error) {
      setNotice(error instanceof Error ? error.message : 'The row could not be removed.')
    } finally {
      setBusyRow('')
    }
  }

  function onToolFile(file: File | null) {
    if (!file) return
    if (file.size > 900000) { setToolError('Image is too large. Use an image under 900 KB, or paste an https link.'); return }
    const reader = new FileReader()
    reader.onload = () => { setToolImage(String(reader.result ?? '')); setToolImageName(file.name); setToolError('') }
    reader.onerror = () => setToolError('The image could not be read.')
    reader.readAsDataURL(file)
  }

  async function saveTool(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    setSavingTool(true); setToolError(''); setNotice('')
    try {
      const result = await api<{ saved: ToolOverride }>('/api/admin/tools', token, {
        method: 'POST',
        body: { name: toolName.trim().toLowerCase(), image_url: toolImage.trim() || null, description: toolDescription.trim() || null, command: toolCommand.trim() || null, hidden: toolHidden },
      })
      setNotice('Saved ' + result.saved.name + '. The website shows it now.')
      await loadTools()
    } catch (error) {
      setToolError(error instanceof Error ? error.message : 'The tool could not be saved.')
    } finally { setSavingTool(false) }
  }

  function editTool(row: ToolOverride) {
    setToolName(row.name)
    setToolImage(row.image_url ?? '')
    setToolImageName(row.image_url?.startsWith('data:') ? 'Uploaded image' : '')
    setToolDescription(row.description ?? '')
    setToolCommand(row.command ?? '')
    setToolHidden(row.hidden)
    setToolError('')
    document.getElementById('tool-editor')?.scrollIntoView({ behavior: 'smooth' })
  }

  async function sendAnnouncement() {
    if (!confirmed) return
    setSending(true)
    setSendError('')
    setSummary(null)
    try {
      const result = await api<SendSummary>('/api/admin/announce', token, {
        method: 'POST',
        body: { confirmation: 'send', subject, message },
      })
      setSummary(result)
      setConfirmed(false)
      await loadPage(token, 1)
    } catch (error) {
      const detail = error instanceof Error ? error.message : 'The announcement failed.'
      if (/sign in|session/i.test(detail)) signOut()
      else setSendError(detail)
    } finally {
      setSending(false)
    }
  }

  if (!token) {
    return (
      <div className="admin-shell admin-signin">
        <div className="admin-brand"><LogoMark size={38} /><span className="brand-word">install <em>anything</em> · admin</span></div>
        <form className="admin-card" onSubmit={(event) => void signIn(event)}>
          <h1>Sign in</h1>
          <p>This console is invite-only. Accounts are created manually by the maintainer.</p>
          <label>Email address<input type="email" autoComplete="username" required maxLength={254} value={email} onChange={(event) => setEmail(event.target.value)} /></label>
          <label>Password<input type="password" autoComplete="current-password" required maxLength={200} value={password} onChange={(event) => setPassword(event.target.value)} /></label>
          <button className="admin-button" type="submit" disabled={signingIn}>{signingIn ? 'Signing in…' : 'Sign in'}</button>
          {loginError && <p className="admin-error" role="alert">{loginError}</p>}
        </form>
        <a className="admin-back" href="/">← Back to the website</a>
      </div>
    )
  }

  return (
    <div className="admin-shell">
      <header className="admin-topbar">
        <div className="admin-brand"><LogoMark size={38} /><span className="brand-word">install <em>anything</em> · admin</span></div>
        <div className="admin-topbar-actions">
          <button type="button" onClick={() => void exportCsv()}>Export CSV</button>
          <button type="button" disabled={testing} onClick={() => void sendTest()}>{testing ? 'Sending…' : 'Send test'}</button>
          <a href="/">View site</a>
          <button type="button" onClick={signOut}>Sign out</button>
        </div>
      </header>

      <main>
        <section className="admin-section">
          <div className="admin-heading">
            <div>
              <h1>Launch waitlist</h1>
              <p>{page ? `${page.total} submissions` : 'Loading submissions…'} · newest first · 25 per page{page?.sentToday !== null && page !== null ? ` · ${page.sentToday} sent today (daily limit 300)` : ''}</p>
            </div>
            <button className="admin-button quiet" type="button" disabled={loading} onClick={() => void loadPage(token, pageNumber)}>Refresh</button>
          </div>

          {listError && <p className="admin-error" role="alert">{listError}</p>}
          {notice && <p className="admin-notice" role="status">{notice}</p>}

          <div className="admin-table-wrap">
            <table className="admin-table">
              <thead>
                <tr><th>Email</th><th>Name</th><th>Role</th><th>Joined</th><th>Confirmed</th><th>Announcement</th><th /></tr>
              </thead>
              <tbody>
                {(page?.entries ?? []).map((entry) => (
                  <tr key={entry.id}>
                    <td>{entry.email}</td>
                    <td>{entry.name ?? '—'}</td>
                    <td>{entry.role ?? '—'}</td>
                    <td>{formatDate(entry.created_at)}</td>
                    <td>
                      {entry.confirmed_at
                        ? <span className="status-chip status-sent">yes</span>
                        : <span className="status-chip status-pending">waiting</span>}
                      {entry.unsubscribed_at && <span className="admin-meta"> · unsubscribed</span>}
                    </td>
                    <td>
                      <span className={`status-chip status-${entry.announcement_status}`}>{entry.announcement_status}</span>
                      {entry.announcement_attempts > 1 && <span className="admin-meta"> · {entry.announcement_attempts} attempts</span>}
                      {entry.announcement_status === 'sent' && <span className="admin-meta"> · {formatDate(entry.announcement_sent_at)}</span>}
                      {entry.announcement_error && <span className="admin-meta admin-error-text"> · {entry.announcement_error}</span>}
                    </td>
                    <td>
                      <button
                        className="admin-button quiet admin-remove"
                        type="button"
                        disabled={busyRow === entry.id}
                        onClick={() => void removeEntry(entry)}
                      >{busyRow === entry.id ? 'Removing…' : 'Remove'}</button>
                    </td>
                  </tr>
                ))}
                {page && !page.entries.length && (
                  <tr><td colSpan={7} className="admin-empty">No waitlist submissions yet.</td></tr>
                )}
              </tbody>
            </table>
          </div>

          <div className="admin-pagination">
            <button className="admin-button quiet" type="button" disabled={loading || pageNumber <= 1} onClick={() => void loadPage(token, pageNumber - 1)}>← Previous</button>
            <span>Page {pageNumber}</span>
            <button className="admin-button quiet" type="button" disabled={loading || !page?.hasMore} onClick={() => void loadPage(token, pageNumber + 1)}>Next →</button>
          </div>
        </section>

        <section className="admin-section" id="tool-editor">
          <div className="admin-heading"><div><h2>Tools on the website</h2><p>Change one tool at a time. Upload an image file or paste an https image link. The install command is only words on the page; the real package IDs stay in the reviewed preset files and cannot be changed here.</p></div></div>
          <form className="admin-card" onSubmit={(event) => void saveTool(event)}>
            <label>Tool name<input required maxLength={40} value={toolName} onChange={(event) => setToolName(event.target.value.toLowerCase())} placeholder="node" /></label>
            <label>Image file <span className="admin-meta">(PNG, JPG, GIF, WebP or SVG, under 900 KB)</span><input type="file" accept="image/png,image/jpeg,image/gif,image/webp,image/svg+xml" onChange={(event) => onToolFile(event.target.files?.[0] ?? null)} /></label>
            {toolImageName && <p className="admin-meta">Image: {toolImageName}</p>}
            <label>Image link <span className="admin-meta">(https://)</span><input maxLength={1400000} value={toolImage.startsWith('data:') ? '' : toolImage} onChange={(event) => { setToolImage(event.target.value); setToolImageName('') }} placeholder="https://example.com/logo.svg" /></label>
            {toolImage && <div className="admin-tool-preview"><ToolIcon name={toolName || 'tool'} imageUrl={toolImage} large /><span className="admin-meta">Preview</span></div>}
            <label>Description <span className="admin-meta">(shown on the card and the tool page)</span><textarea rows={3} maxLength={500} value={toolDescription} onChange={(event) => setToolDescription(event.target.value)} placeholder="One clear sentence about the tool." /></label>
            <label>Install command <span className="admin-meta">(words shown on the page only)</span><input maxLength={300} value={toolCommand} onChange={(event) => setToolCommand(event.target.value)} placeholder="ia install node" /></label>
            <label className="admin-consent"><input type="checkbox" checked={toolHidden} onChange={(event) => setToolHidden(event.target.checked)} /><span>Hide this tool from the catalog</span></label>
            <button className="admin-button" type="submit" disabled={savingTool}>{savingTool ? 'Saving…' : 'Save tool'}</button>
            {toolError && <p className="admin-error" role="alert">{toolError}</p>}
          </form>
          {toolEdits.length > 0 && (
            <div className="admin-table-wrap admin-tools-table">
              <table className="admin-table"><thead><tr><th>Tool</th><th>Image</th><th>Description</th><th>Command shown</th><th>Hidden</th><th /></tr></thead>
              <tbody>{toolEdits.map((row) => (
                <tr key={row.name}><td><span className="admin-tool-cell"><ToolIcon name={row.name} imageUrl={row.image_url} />{row.name}</span></td>
                <td>{row.image_url ? (row.image_url.startsWith('data:') ? 'Uploaded file' : 'Link') : 'Default logo'}</td>
                <td>{row.description ?? '—'}</td><td>{row.command ?? '—'}</td><td>{row.hidden ? 'yes' : 'no'}</td>
                <td><button className="admin-button quiet" type="button" onClick={() => editTool(row)}>Edit</button></td></tr>
              ))}</tbody></table>
            </div>
          )}
        </section>

        <section className="admin-section">
          <div className="admin-heading">
            <div>
              <h2>Launch announcement</h2>
              <p>Sends one email to each confirmed waitlist member. Nothing is sent automatically. Sent recipients are never emailed twice; failed sends are retried by the next run. Unconfirmed and unsubscribed rows are never claimed.</p>
            </div>
          </div>
          <div className="admin-card">
            <label>Subject <span className="admin-meta">(optional, default provided)</span>
              <input maxLength={140} value={subject} onChange={(event) => setSubject(event.target.value)} placeholder="Install Anything launch update" />
            </label>
            <label>Message <span className="admin-meta">(optional, plain text, default provided)</span>
              <textarea rows={6} maxLength={4000} value={message} onChange={(event) => setMessage(event.target.value)} placeholder="Write the update. A deletion/consent footer is added automatically." />
            </label>
            <label className="admin-consent">
              <input type="checkbox" checked={confirmed} onChange={(event) => setConfirmed(event.target.checked)} />
              <span>I confirm this email should go to consented waitlist members now.</span>
            </label>
            <button className="admin-button" type="button" disabled={!confirmed || sending} onClick={() => void sendAnnouncement()}>
              {sending ? 'Sending…' : 'Send launch email'}
            </button>
            {sendError && <p className="admin-error" role="alert">{sendError}</p>}
            {summary && (
              <div className="admin-summary" role="status">
                <p>Claimed {summary.claimed} · sent {summary.sent} · failed {summary.failed}{summary.hasMore ? ' · more recipients remain, run again' : ''}.</p>
                {summary.errors?.length ? <ul>{summary.errors.map((item) => <li key={item.email}>{item.email}: {item.error ?? 'delivery failed'}</li>)}</ul> : null}
              </div>
            )}
          </div>
        </section>
      </main>
    </div>
  )
}

export default AdminConsole
