import { useEffect, useMemo, useState } from 'react'
import './App.css'
import { LogoMark } from './Logo.tsx'
import { ToolIcon } from './ToolIcon.tsx'
import { installCommand } from './toolIcons.ts'
import { fetchToolOverrides, type ToolOverride } from './lib/tools.ts'
import { trackEvent } from './lib/track.ts'

type OperatingSystem = 'linux' | 'darwin' | 'windows'
type Method = { manager: string; packages: string[]; os?: OperatingSystem[]; cask?: boolean; notes?: string }
type Preset = { name: string; description: string; homepage?: string; tags?: string[]; methods: Method[] }
type Catalog = { repositories: { repo: string; preset: string }[] }

const osLabels: Record<OperatingSystem, string> = { windows: 'Windows', darwin: 'macOS', linux: 'Linux' }
const osOrder: OperatingSystem[] = ['windows', 'darwin', 'linux']
const managerOS: Record<string, OperatingSystem[]> = {
  apt: ['linux'], dnf: ['linux'], pacman: ['linux'], zypper: ['linux'], apk: ['linux'],
  brew: ['darwin', 'linux'], winget: ['windows'], choco: ['windows'], scoop: ['windows'],
  npm: ['linux', 'darwin', 'windows'],
}

function osForMethod(method: Method): OperatingSystem[] {
  const supported = managerOS[method.manager] ?? []
  return method.os ? supported.filter((os) => method.os?.includes(os)) : supported
}

function detectedOS(): OperatingSystem {
  const ua = navigator.userAgent
  if (/Windows/i.test(ua)) return 'windows'
  if (/Mac OS X|Macintosh/i.test(ua)) return 'darwin'
  return 'linux'
}

function ToolPage({ name }: { name: string }) {
  const [presets, setPresets] = useState<Preset[]>([])
  const [catalog, setCatalog] = useState<Catalog | null>(null)
  const [loading, setLoading] = useState(true)
  const [notice, setNotice] = useState('')
  const [os, setOs] = useState<OperatingSystem>(() => detectedOS())
  const [overrides, setOverrides] = useState<Map<string, ToolOverride>>(new Map())
  const [copied, setCopied] = useState(false)

  useEffect(() => {
    let active = true
    Promise.all([
      fetch('/data/presets.json').then((response) => response.ok ? response.json() as Promise<Preset[]> : Promise.reject(new Error('Catalog unavailable'))),
      fetch('/data/catalog.json').then((response) => response.ok ? response.json() as Promise<Catalog> : { repositories: [] }),
    ])
      .then(([loadedPresets, loadedCatalog]) => {
        if (!active) return
        setPresets(loadedPresets)
        setCatalog(loadedCatalog)
      })
      .catch(() => undefined)
      .finally(() => {
        if (active) setLoading(false)
      })
    return () => {
      active = false
    }
  }, [])

  useEffect(() => {
    let active = true
    void fetchToolOverrides().then((map) => { if (active) setOverrides(map) })
    return () => { active = false }
  }, [])

  const preset = useMemo(() => presets.find((item) => item.name === name), [presets, name])
  const repo = useMemo(
    () => catalog?.repositories.find((entry) => entry.preset === name)?.repo ?? null,
    [catalog, name],
  )
  const override = overrides.get(name)
  const isCustom = !preset && Boolean(override) && !override?.hidden
  const command = override?.command ?? installCommand(name, repo ?? undefined)
  const description = override?.description ?? preset?.description
  const supported = useMemo(
    () => preset ? osOrder.filter((item) => preset.methods.some((method) => osForMethod(method).includes(item))) : [],
    [preset],
  )
  const methodsForOS = (target: OperatingSystem) =>
    preset ? preset.methods.filter((method) => osForMethod(method).includes(target)) : []

  async function copy(value: string) {
    let done = false
    try {
      const area = document.createElement('textarea')
      area.value = value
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
        await navigator.clipboard.writeText(value)
        done = true
      } catch {
        done = false
      }
    }
    if (done) {
      setCopied(true)
      window.setTimeout(() => setCopied(false), 1200)
      setNotice('Copied — paste it in your terminal.')
      trackEvent('copy_command', name)
    } else {
      setNotice('Clipboard access is unavailable. Select and copy the command shown.')
    }
  }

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
          <a className="nav-tab" href="/#community">Community</a>
        </nav>
        <a className="github-link" href="https://github.com/Jathin-24/install-anything" target="_blank" rel="noreferrer">GitHub <span aria-hidden="true">↗</span></a>
      </header>

      <main>
        <p className="tool-breadcrumb"><a href="/">← All reviewed recipes</a></p>

        {loading && <p className="loading">Loading the recipe…</p>}

        {!loading && isCustom && override && (
          <>
            <header className="tool-header">
              <div className="tool-flag-row"><span className="eyebrow">ADDED BY MAINTAINER</span><span className="beta-chip" title="ia is in beta">Beta</span></div>
              <h1><ToolIcon name={name} imageUrl={override.image_url} large /> {name}</h1>
              <p>{override.description ?? 'A tool added by the maintainer.'}</p>
            </header>
            <div className="tool-grid">
              <section className="tool-card">
                <h2>Install it</h2>
                <p>Copy the command. ia shows the exact plan for your system before anything runs.</p>
                <div className="setup-command">
                  <code>{override.command ?? `ia install ${name}`}</code>
                  <button type="button" className="copy-feedback" onClick={() => void copy(override.command ?? `ia install ${name}`)}>{copied ? 'Copied \u2713' : 'Copy'}</button>
                </div>
              </section>
            </div>
            <p className="tool-footer-note">Missing a tool? <a href="/#community">Request a recipe</a>. Only reviewed package IDs are installable.</p>
          </>
        )}

        {!loading && !preset && !isCustom && (
          <section className="tool-missing">
            <h1>{name} is not in the catalog yet.</h1>
            <p>A tool becomes installable only after a maintainer verifies its official install sources and package IDs.</p>
            <a className="button primary" href="/#community">Request this recipe</a>
          </section>
        )}

        {preset && (
          <>
            <header className="tool-header">
              <div className="tool-flag-row"><span className="eyebrow">REVIEWED RECIPE</span><span className="beta-chip" title="ia is in beta">Beta</span></div>
              <h1><ToolIcon name={preset.name} imageUrl={override?.image_url} large /> {preset.name}</h1>
              <p>{description}</p>
              <div className="tag-row">{(preset.tags ?? []).map((tag) => <span className="tag" key={tag}>{tag}</span>)}</div>
              {repo && <a className="repo-link" href={`https://github.com/${repo}`} target="_blank" rel="noreferrer">github.com/{repo} <span aria-hidden="true">↗</span></a>}
            </header>

            <div className="tool-grid">
              <section className="tool-card">
                <h2>Install it</h2>
                <p>ia selects a method for your system and shows the exact commands before anything runs.</p>
                <div className="setup-command">
                  <code>{command}</code>
                  <button type="button" className="copy-feedback" onClick={() => void copy(command)}>{copied ? 'Copied \u2713' : 'Copy'}</button>
                </div>
                {repo && <p className="setup-note">This is a reviewed alias for github.com/{repo}. It installs the package above; it does not clone or build the repository.</p>}
              </section>

              <section className="tool-card">
                <h2>By operating system</h2>
                <div className="os-tabs" role="group" aria-label="Choose your system">
                  {osOrder.map((target) => (
                    <button
                      key={target}
                      type="button"
                      aria-pressed={os === target}
                      className={os === target ? 'os-tab active' : 'os-tab'}
                      onClick={() => setOs(target)}
                    >{osLabels[target]}</button>
                  ))}
                </div>
                {methodsForOS(os).length ? (
                  <div className="install-option-list">
                    {methodsForOS(os).map((method) => (
                      <div className="install-method" key={`${method.manager}-${method.packages.join('-')}`}>
                        <span className="install-manager">{method.manager}{method.cask ? ' · cask' : ''}</span>
                        <code className="install-packages">{method.packages.join(', ')}</code>
                        {method.notes && <p className="install-note">{method.notes}</p>}
                      </div>
                    ))}
                  </div>
                ) : (
                  <p className="setup-note">This recipe has no reviewed method for {osLabels[os]}. Use the catalog filter to see what supports your system.</p>
                )}
                <p className="setup-note">Available on {supported.map((item) => osLabels[item]).join(' · ')}</p>
              </section>
            </div>

            <p className="tool-footer-note">Missing a tool? <a href="/#community">Request a recipe</a>. Only reviewed package IDs are installable.</p>
          </>
        )}
      </main>

      <footer className="footer">
        <span className="footer-brand"><LogoMark size={24} /> <span className="brand-word">install <em>anything</em></span></span>
        <a href="/">Back to the catalog</a>
      </footer>

      {notice && <div className="notice" role="status" aria-live="polite">{notice}<button onClick={() => setNotice('')} aria-label="Dismiss notification">×</button></div>}
    </div>
  )
}

export default ToolPage
