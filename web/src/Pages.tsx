import { useEffect, useState } from 'react'
import './App.css'
import './pages.css'
import { LogoMark } from './Logo.tsx'

type PageProps = { children: React.ReactNode }

function PageShell({ children }: PageProps) {
  return (
    <div className="app-shell tool-page">
      <header className="topbar">
        <a className="brand" href="/" aria-label="Install Anything home">
          <LogoMark size={38} />
          <span className="brand-word">install <em>anything</em></span>
          <span className="beta-chip" title="ia is in beta">Beta</span>
        </a>
        <nav className="nav-tabs" aria-label="Main navigation">
          <a className="nav-tab" href="/">Catalog</a>
          <a className="nav-tab" href="/quickstart">Quickstart</a>
          <a className="nav-tab" href="/requested">Requested</a>
        </nav>
        <a className="github-link" href="https://github.com/Jathin-24/install-anything" target="_blank" rel="noreferrer">GitHub <span aria-hidden="true">↗</span></a>
      </header>
      <main>{children}</main>
      <footer className="footer">
        <span className="footer-brand"><LogoMark size={24} /> <span className="brand-word">install <em>anything</em></span></span>
        <span className="footer-links"><a href="/help">Install help</a><a href="/requested">Requested tools</a><a href="/">Back to the catalog</a></span>
      </footer>
    </div>
  )
}

function CopyCommand({ command }: { command: string }) {
  const [copied, setCopied] = useState(false)
  async function copy() {
    let done = false
    try {
      const area = document.createElement('textarea')
      area.value = command
      area.style.position = 'fixed'
      area.style.opacity = '0'
      document.body.appendChild(area)
      area.focus()
      area.select()
      done = document.execCommand('copy')
      area.remove()
    } catch {
      done = false
    }
    if (!done) {
      try {
        await navigator.clipboard.writeText(command)
        done = true
      } catch {
        done = false
      }
    }
    setCopied(done)
    if (done) window.setTimeout(() => setCopied(false), 1200)
  }
  return (
    <div className="setup-command">
      <code>{command}</code>
      <button type="button" className="copy-feedback" onClick={() => void copy()}>{copied ? 'Copied \u2713' : 'Copy'}</button>
    </div>
  )
}

const quickstartSteps = [
  {
    title: '1. Install ia',
    text: 'Pick the command for your system. The installer checks the download against the published checksum.',
    commands: {
      macOS: 'curl -fsSL https://raw.githubusercontent.com/Jathin-24/install-anything/main/scripts/install.sh | sh',
      Linux: 'curl -fsSL https://raw.githubusercontent.com/Jathin-24/install-anything/main/scripts/install.sh | sh',
      Windows: 'irm https://raw.githubusercontent.com/Jathin-24/install-anything/main/scripts/install.ps1 | iex',
    },
  },
  {
    title: '2. Check the machine',
    text: 'ia setup reads your system and shows what it found. It changes nothing.',
    commands: { macOS: 'ia setup', Linux: 'ia setup', Windows: 'ia setup' },
  },
  {
    title: '3. Install a tool',
    text: 'ia prints the exact package command and waits for your approval before it runs anything.',
    commands: { macOS: 'ia install node', Linux: 'ia install node', Windows: 'ia install node' },
  },
  {
    title: '4. Manage what you installed',
    text: 'ia list shows the tools it manages. ia upgrade moves them to the newest version. ia doctor prints a report you can send with a bug report.',
    commands: {
      macOS: 'ia list\nia upgrade --all\nia doctor',
      Linux: 'ia list\nia upgrade --all\nia doctor',
      Windows: 'ia list\nia upgrade --all\nia doctor',
    },
  },
]

function Quickstart() {
  const [os, setOs] = useState<'macOS' | 'Linux' | 'Windows'>(() => {
    const ua = navigator.userAgent
    if (/Windows/i.test(ua)) return 'Windows'
    if (/Mac OS X|Macintosh/i.test(ua)) return 'macOS'
    return 'Linux'
  })
  return (
    <PageShell>
      <p className="tool-breadcrumb"><a href="/">← Back to the catalog</a></p>
      <header className="tool-header">
        <span className="eyebrow">QUICKSTART</span>
        <h1>Install ia, then install tools.</h1>
        <p>ia is one small command. It reads reviewed recipes, picks a method for your system, and shows the exact commands before anything runs. You approve each plan.</p>
      </header>

      <div className="os-tabs" role="group" aria-label="Choose your system">
        {(['macOS', 'Linux', 'Windows'] as const).map((target) => (
          <button
            key={target}
            type="button"
            aria-pressed={os === target}
            className={os === target ? 'os-tab active' : 'os-tab'}
            onClick={() => setOs(target)}
          >{target}</button>
        ))}
      </div>

      <div className="doc-steps">
        {quickstartSteps.map((step) => (
          <section className="tool-card" key={step.title}>
            <h2>{step.title}</h2>
            <p>{step.text}</p>
            <CopyCommand command={step.commands[os]} />
          </section>
        ))}
      </div>

      <div className="doc-note">
        <p>You need one supported package manager for the tools you choose. macOS uses Homebrew, Windows uses winget, Chocolatey or Scoop, and Linux uses apt, dnf, pacman, zypper or apk.</p>
        <p>Only reviewed package IDs are installable. If a tool is missing, <a href="/#community">ask for the recipe</a> and see the <a href="/requested">list of requested tools</a>.</p>
      </div>
    </PageShell>
  )
}

type RequestRow = {
  project_name: string
  repository_url: string
  status: 'submitted' | 'reviewing' | 'accepted' | 'declined'
  created_at: string
}

const statusLabels: Record<RequestRow['status'], string> = {
  submitted: 'Waiting for review',
  reviewing: 'Under review',
  accepted: 'Recipe added',
  declined: 'Not suitable',
}

function Requested() {
  const [rows, setRows] = useState<RequestRow[] | null>(null)
  const [error, setError] = useState('')

  useEffect(() => {
    let active = true
    fetch('/api/repository-requests')
      .then(async (response) => {
        const body = await response.json().catch(() => ({}))
        if (!response.ok) throw new Error(typeof body.error === 'string' ? body.error : 'The list could not be loaded.')
        return (body.requests ?? []) as RequestRow[]
      })
      .then((requests) => {
        if (active) setRows(requests)
      })
      .catch((reason: unknown) => {
        if (active) setError(reason instanceof Error ? reason.message : 'The list could not be loaded.')
      })
    return () => {
      active = false
    }
  }, [])

  return (
    <PageShell>
      <p className="tool-breadcrumb"><a href="/">← Back to the catalog</a></p>
      <header className="tool-header">
        <span className="eyebrow">REQUESTED TOOLS</span>
        <h1>What people asked for.</h1>
        <p>Every tool below came from a community request. A recipe appears in the catalog only after a maintainer checks the official sources and the package IDs.</p>
      </header>

      {error && <p className="error-panel doc-error" role="status">{error} You can still <a href="/#community">ask for a tool</a>.</p>}
      {!error && rows === null && <p className="loading">Loading the list…</p>}
      {rows && rows.length === 0 && (
        <div className="doc-note">
          <p>No public requests yet. <a href="/#community">Ask for the first one</a>.</p>
        </div>
      )}
      {rows && rows.length > 0 && (
        <ul className="request-list">
          {rows.map((row) => (
            <li key={`${row.repository_url}-${row.created_at}`}>
              <div>
                <a className="request-name" href={row.repository_url} target="_blank" rel="noreferrer">{row.project_name}</a>
                <span className="request-repo">{row.repository_url.replace('https://github.com/', 'github.com/')}</span>
              </div>
              <span className={`request-status status-${row.status}`}>{statusLabels[row.status]}</span>
            </li>
          ))}
        </ul>
      )}

      <p className="tool-footer-note">Missing a tool? <a href="/#community">Request a recipe</a>. Requests show the project and its review status only. Contact details stay private.</p>
    </PageShell>
  )
}

const problems = [
  {
    title: '“ia: command not found”',
    body: 'The folder that holds ia is not on your PATH. On macOS and Linux add ~/.local/bin to PATH, then open a new terminal. On Windows the installer adds %LOCALAPPDATA%\\ia\\bin; open a new terminal.',
  },
  {
    title: '“permission denied” or a password prompt',
    body: 'System package managers need administrator rights. ia asks for sudo on macOS and Linux or an elevated prompt on Windows. It shows the command before it runs.',
  },
  {
    title: '“checksum mismatch” during install',
    body: 'The download was changed on the way. Run the installer again. If it keeps failing, your network proxy may rewrite files. Do not skip the check.',
  },
  {
    title: '“no reviewed method for your system”',
    body: 'The recipe has no verified package ID for your OS. ia will not guess one. Check the tool page for the systems it supports, or ask for a recipe.',
  },
  {
    title: 'A tool is installed but not on PATH',
    body: 'Open a new terminal so it reads the new PATH. Then run ia list to confirm ia recorded the tool.',
  },
  {
    title: 'The plan is not what you expected',
    body: 'Stop before you approve. ia install prints every command first. Use ia install <tool> --dry-run to see the plan without running it.',
  },
]

function Help() {
  return (
    <PageShell>
      <p className="tool-breadcrumb"><a href="/">← Back to the catalog</a></p>
      <header className="tool-header">
        <span className="eyebrow">INSTALL HELP</span>
        <h1>When an install fails.</h1>
        <p>Most failures come from a missing package manager, a PATH that needs a new terminal, or missing administrator rights. Check the list below first.</p>
      </header>

      <div className="doc-steps">
        {problems.map((problem) => (
          <section className="tool-card" key={problem.title}>
            <h2>{problem.title}</h2>
            <p>{problem.body}</p>
          </section>
        ))}
      </div>

      <div className="doc-note">
        <p>Still stuck? Run <code>ia doctor --json</code> and <code>ia version</code>. Send both with a short description of what you tried. The report has no secrets and no personal files.</p>
        <p><a href="https://github.com/Jathin-24/install-anything/issues" target="_blank" rel="noreferrer">Open an issue on GitHub ↗</a> · <a href="/quickstart">Back to the quickstart</a></p>
      </div>
    </PageShell>
  )
}

export { Help, Quickstart, Requested }
