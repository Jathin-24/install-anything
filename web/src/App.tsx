import { useEffect, useMemo, useState } from 'react'
import PublicIntake from './PublicIntake.tsx'
import './App.css'
import { LogoMark } from './Logo.tsx'
import { ToolIcon } from './ToolIcon.tsx'
import { installCommand } from './toolIcons.ts'
import { fetchToolOverrides, type ToolOverride } from './lib/tools.ts'
import { trackEvent } from './lib/track.ts'

type Probe = { command: string[]; version_regex?: string }
type OperatingSystem = 'linux' | 'darwin' | 'windows'
type Method = { manager: string; packages: string[]; os?: OperatingSystem[]; cask?: boolean; notes?: string }
type Preset = {
  schema: number
  name: string
  description: string
  homepage?: string
  tags?: string[]
  detect: Probe[]
  methods: Method[]
}
type Catalog = {
  schema: number
  repositories: { repo: string; preset: string }[]
}
type WorkspaceTool = { name: string; version?: string }
type Workspace = { schema: 1; name: string; description: string; tools: WorkspaceTool[] }

const managers = ['apt', 'dnf', 'pacman', 'zypper', 'apk', 'brew', 'winget', 'choco', 'scoop', 'npm']
const operatingSystems: OperatingSystem[] = ['windows', 'darwin', 'linux']
const operatingSystemLabels: Record<OperatingSystem, string> = {
  windows: 'Windows',
  darwin: 'macOS',
  linux: 'Linux',
}
const managerOperatingSystems: Record<string, OperatingSystem[]> = {
  apt: ['linux'],
  dnf: ['linux'],
  pacman: ['linux'],
  zypper: ['linux'],
  apk: ['linux'],
  brew: ['darwin', 'linux'],
  winget: ['windows'],
  choco: ['windows'],
  scoop: ['windows'],
  npm: ['linux', 'darwin', 'windows'],
}
type InstallTarget = { id: 'windows' | 'darwin' | 'linux' | 'go'; label: string; command: string; note: string }
const installTargets: InstallTarget[] = [
  {
    id: 'linux',
    label: 'Linux',
    command: 'curl -fsSL https://raw.githubusercontent.com/Jathin-24/install-anything/main/scripts/install.sh | sh',
    note: 'Also works in WSL. Needs sudo when a package manager asks for it.',
  },
  {
    id: 'darwin',
    label: 'macOS',
    command: 'curl -fsSL https://raw.githubusercontent.com/Jathin-24/install-anything/main/scripts/install.sh | sh',
    note: 'Needs Homebrew for the tools ia installs later.',
  },
  {
    id: 'windows',
    label: 'Windows',
    command: 'irm https://raw.githubusercontent.com/Jathin-24/install-anything/main/scripts/install.ps1 | iex',
    note: 'Run it in PowerShell. Uses winget, or Scoop or Chocolatey.',
  },
  {
    id: 'go',
    label: 'With Go',
    command: 'go install github.com/Jathin-24/install-anything/cmd/ia@latest',
    note: 'Needs Go 1.22 or newer. Builds from source instead of a release.',
  },
]
const slugPattern = /^[a-z0-9][a-z0-9._-]{0,39}$/
const binaryPattern = /^[A-Za-z0-9][A-Za-z0-9._+-]{0,63}$/
const packagePattern = /^[A-Za-z0-9][A-Za-z0-9+._:@=/-]{0,99}$/
const versionPattern = /^[A-Za-z0-9][A-Za-z0-9._+-]{0,63}$/

function operatingSystemsForMethod(method: Method): OperatingSystem[] {
  const supported = managerOperatingSystems[method.manager] ?? []
  return method.os ? supported.filter((os) => method.os?.includes(os)) : supported
}

const featureCards: { num: string; title: string; body: string }[] = [
  {
    num: '01',
    title: 'You approve every plan',
    body: 'Before it runs a command, ia shows the exact plan. It lists the manager and the full command for your system. It waits for yes. Nothing runs without approval.',
  },
  {
    num: '02',
    title: 'Tools run one after another',
    body: 'With many tools, ia builds one plan per tool. It asks before each plan. It runs the tools in the order you pick. A tool already on your machine is skipped safely.',
  },
  {
    num: '03',
    title: 'It stops at the first error',
    body: 'If a step fails, ia stops there. It shows the last output. It exits with an error code. It does not auto-rollback. Undo with ia uninstall on that tool.',
  },
  {
    num: '04',
    title: 'No silent scripts',
    body: 'ia never runs a script from a repository. It only runs reviewed package IDs. A project slug works only if a maintainer approved a mapping for it.',
  },
  {
    num: '05',
    title: 'Dry run first',
    body: 'Add the dry-run flag to see the full plan without changing your machine. This is the safe way to check a workspace file before a real install.',
  },
  {
    num: '06',
    title: 'A log of every step',
    body: 'ia writes a JSON log with the plan, each step, and each result. A broken log file never stops an install.',
  },
  {
    num: '07',
    title: 'One command per system',
    body: 'The catalog ships with ia. Windows, macOS, and Linux each get a reviewed plan. ia picks the matching package manager for your system.',
  },
  {
    num: '08',
    title: 'Workspaces in one file',
    body: 'Pick tools, pin supported versions, download one JSON file. Share it with your team. ia workspace install runs it in order, with the same approval gate.',
  },
  {
    num: '09',
    title: 'Templates by pull request',
    body: 'Draft a preset locally. It is data only. Send it as a pull request. A maintainer checks the package IDs before it enters the released catalog.',
  },
]

type Tab = 'discover' | 'workspace' | 'author' | 'community' | 'features'

function initialTab(): Tab {
  const hash = window.location.hash.slice(1)
  return hash === 'community' || hash === 'workspace' || hash === 'author' || hash === 'features' ? hash : 'discover'
}

const tabHashes: Record<Tab, string> = {
  discover: 'discover',
  workspace: 'workspace',
  author: 'author',
  community: 'community',
  features: 'features',
}

function detectedOperatingSystem(): OperatingSystem {
  const agent = navigator.userAgent
  if (/Windows/i.test(agent)) return 'windows'
  if (/Mac OS X|Macintosh/i.test(agent)) return 'darwin'
  return 'linux'
}

function App() {
  const [installTarget, setInstallTarget] = useState<InstallTarget['id']>(() => detectedOperatingSystem())
  const [presets, setPresets] = useState<Preset[]>([])
  const [catalog, setCatalog] = useState<Catalog | null>(null)
  const [loading, setLoading] = useState(true)
  const [loadError, setLoadError] = useState('')
  const [activeTab, setActiveTab] = useState<Tab>(initialTab)
  const [query, setQuery] = useState('')
  // Start on "Any OS". Eden: the detected OS (Windows) hid make, which has
  // no Windows method, so its card — and icon — never showed on page load.
  const [osFilter, setOsFilter] = useState<OperatingSystem | 'all'>('all')
  const [workspaceName, setWorkspaceName] = useState('student-toolkit')
  const [workspaceDescription, setWorkspaceDescription] = useState('')
  const [workspaceTools, setWorkspaceTools] = useState<WorkspaceTool[]>([])
  const [presetName, setPresetName] = useState('')
  const [presetDescription, setPresetDescription] = useState('')
  const [binary, setBinary] = useState('')
  const [methods, setMethods] = useState([{ manager: 'winget', packages: '' }])
  const [notice, setNotice] = useState('')
  const [overrides, setOverrides] = useState<Map<string, ToolOverride>>(new Map())
  const [copiedCommand, setCopiedCommand] = useState('')

  useEffect(() => {
    let active = true
    Promise.all([
      fetch('/data/presets.json').then((response) => {
        if (!response.ok) throw new Error('Could not load the preset catalog.')
        return response.json() as Promise<Preset[]>
      }),
      fetch('/data/catalog.json').then((response) => {
        if (!response.ok) throw new Error('Could not load the reviewed project catalog.')
        return response.json() as Promise<Catalog>
      }),
    ])
      .then(([loadedPresets, loadedCatalog]) => {
        if (!active) return
        setPresets(loadedPresets)
        setCatalog(loadedCatalog)
        const requested = new URLSearchParams(window.location.search).get('tools')
        if (requested) {
          const names = requested.split(',').map((item) => item.trim().toLowerCase()).filter(Boolean)
          const valid = names.filter((name, index) => (
            names.indexOf(name) === index && loadedPresets.some((preset) => preset.name === name)
          )).slice(0, 50)
          if (valid.length) {
            setWorkspaceTools(valid.map((name) => ({ name })))
            setActiveTab('workspace')
          }
        }
      })
      .catch((error: unknown) => {
        if (active) setLoadError(error instanceof Error ? error.message : 'Catalog loading failed.')
      })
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

  const repositoryByPreset = useMemo(() => {
    const result = new Map<string, string>()
    for (const entry of catalog?.repositories ?? []) result.set(entry.preset, entry.repo)
    return result
  }, [catalog])

  const filteredPresets = useMemo(() => {
    const needle = query.trim().toLowerCase()
    // Tools the maintainer added in /admin are not built-in presets. Show them
    // as cards too, with the description and command saved in the admin.
    const customTools: Preset[] = [...overrides.values()]
      .filter((row) => !row.hidden && !presets.some((preset) => preset.name === row.name))
      .map((row) => ({
        schema: 1,
        name: row.name,
        description: row.description ?? '',
        tags: [],
        detect: [],
        methods: [],
      }))
    return [...presets, ...customTools]
      .filter((preset) => !overrides.get(preset.name)?.hidden)
      .filter((preset) => {
        if (!needle) return true
        const repo = repositoryByPreset.get(preset.name) ?? ''
        return `${preset.name} ${preset.description} ${(preset.tags ?? []).join(' ')} ${repo}`
          .toLowerCase()
          .includes(needle)
      })
      .filter((preset) => (
        osFilter === 'all' ||
        preset.methods.length === 0 ||
        preset.methods.some((method) => operatingSystemsForMethod(method).includes(osFilter))
      ))
      .sort((a, b) => a.name.localeCompare(b.name))
  }, [presets, query, repositoryByPreset, osFilter, overrides])

  /** Built-in presets plus the tools a maintainer added, minus hidden ones. */
  const toolCount = useMemo(() => {
    const builtIn = presets.filter((preset) => !overrides.get(preset.name)?.hidden).length
    const added = [...overrides.values()].filter(
      (row) => !row.hidden && !presets.some((preset) => preset.name === row.name),
    ).length
    return builtIn + added
  }, [presets, overrides])

  const workspace: Workspace = {
    schema: 1,
    name: workspaceName,
    description: workspaceDescription,
    tools: workspaceTools,
  }
  const workspaceJson = JSON.stringify(workspace, null, 2)

  const generatedPreset = useMemo(() => {
    const cleanMethods = methods.map((method) => ({
      manager: method.manager,
      packages: method.packages.split(',').map((item) => item.trim()).filter(Boolean),
    }))
    const selectedManagers = new Set(cleanMethods.map((method) => method.manager))
    if (
      !slugPattern.test(presetName) ||
      !presetDescription.trim() ||
      !binaryPattern.test(binary) ||
      selectedManagers.size !== cleanMethods.length ||
      cleanMethods.some((method) => method.packages.length === 0 || method.packages.some((item) => !packagePattern.test(item)))
    ) {
      return null
    }
    return {
      schema: 1,
      name: presetName,
      description: presetDescription.trim(),
      tags: ['community-draft'],
      detect: [{ command: [binary, '--version'] }],
      methods: cleanMethods,
    }
  }, [binary, methods, presetDescription, presetName])

  function updateMethod(index: number, patch: Partial<(typeof methods)[number]>) {
    setMethods((current) => current.map((method, i) => i === index ? { ...method, ...patch } : method))
  }

  function addMethod() {
    setMethods((current) => {
      const next = managers.find((candidate) => !current.some((method) => method.manager === candidate))
      return next ? [...current, { manager: next, packages: '' }] : current
    })
  }

  function removeMethod(index: number) {
    setMethods((current) => current.filter((_, i) => i !== index))
  }

  async function copy(value: string, toolName?: string) {
    // The instant select-and-copy trick runs while the click is still fresh,
    // which some browsers require. The clipboard API is the backup.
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
      setCopiedCommand(value)
      window.setTimeout(() => setCopiedCommand((current) => (current === value ? '' : current)), 1200)
      setNotice('Copied — paste it in your terminal.')
      trackEvent('copy_command', toolName)
    } else {
      setNotice('Clipboard access is unavailable. Select and copy the command shown.')
    }
  }

  function copyLabel(value: string): string {
    return copiedCommand === value ? 'Copied ✓' : 'Copy'
  }

  /** Change tab and move the screen to it. Before, only the tab changed,
   *  so a button below the fold looked like it did nothing. */
  function goToTab(tab: Tab) {
    setActiveTab(tab)
    const hash = tabHashes[tab]
    if (window.location.hash.slice(1) !== hash) {
      window.history.pushState(null, '', `#${hash}`)
    }
    // Wait for the tab to render, then scroll. Retry a few times because
    // fonts and icons can still move the page after the first try, and stop
    // as soon as the section is at the top of the screen. If the smooth
    // animation stalls (hidden tab, throttled frames), fall back to an
    // instant jump so the screen always moves. No requestAnimationFrame:
    // some preview browsers never fire it for a hidden tab.
    const reduceMotion = window.matchMedia('(prefers-reduced-motion: reduce)').matches
    const delays = [80, 250, 500, 800]
    for (const delay of delays) {
      window.setTimeout(() => {
        const el = document.getElementById('main-content')
        if (el && el.getBoundingClientRect().top > 24) {
          el.scrollIntoView({ behavior: reduceMotion ? 'instant' : 'smooth', block: 'start' })
        }
      }, delay)
    }
    window.setTimeout(() => {
      const el = document.getElementById('main-content')
      if (el && el.getBoundingClientRect().top > 120) {
        el.scrollIntoView({ behavior: 'instant', block: 'start' })
      }
    }, 1300)
  }

  function download(filename: string, value: string) {
    const url = URL.createObjectURL(new Blob([`${value}\n`], { type: 'application/json' }))
    const anchor = document.createElement('a')
    anchor.href = url
    anchor.download = filename
    document.body.appendChild(anchor)
    anchor.click()
    anchor.remove()
    window.setTimeout(() => URL.revokeObjectURL(url), 1000)
    setNotice(`${filename} downloaded.`)
  }

  function addToWorkspace(preset: Preset) {
    const name = preset.name
    if (workspaceTools.some((tool) => tool.name.toLowerCase() === name.toLowerCase())) {
      setNotice(`${preset.name} is already in this workspace.`)
      return
    }
    setWorkspaceTools((current) => [...current, { name }])
    setNotice(`Added ${preset.name} to the workspace.`)
    trackEvent('add_tool', name)
  }

  function updateWorkspaceVersion(name: string, version: string) {
    setWorkspaceTools((current) =>
      current.map((tool) => {
        if (tool.name !== name) return tool
        const updated = { ...tool }
        if (version) updated.version = version
        else delete updated.version
        return updated
      }),
    )
  }

  function removeFromWorkspace(name: string) {
    setWorkspaceTools((current) => current.filter((tool) => tool.name !== name))
  }

  const workspaceNameValid = slugPattern.test(workspaceName)
  const workspaceVersionsValid = workspaceTools.every((tool) => !tool.version || versionPattern.test(tool.version))
  const workspaceCanDownload = workspaceNameValid && workspaceTools.length > 0 && workspaceVersionsValid

  return (
    <div className="app-shell">
      <a className="skip-link" href="#main-content">Skip to content</a>
      <div className="hero-shell">
      <header className="topbar">
        <a className="brand" href="#" aria-label="Install Anything home">
          <LogoMark size={38} />
          <span className="brand-word">install <em>anything</em></span>
          <span className="beta-chip" title="ia is in beta">Beta</span>
        </a>
        <nav className="nav-tabs" aria-label="Main navigation">
          <button className={activeTab === 'discover' ? 'nav-tab active' : 'nav-tab'} onClick={() => goToTab('discover')}>Discover</button>
          <button className={activeTab === 'workspace' ? 'nav-tab active' : 'nav-tab'} onClick={() => goToTab('workspace')}>Workspaces</button>
          <button className={activeTab === 'author' ? 'nav-tab active' : 'nav-tab'} onClick={() => goToTab('author')}>Create a template</button>
          <button className={activeTab === 'features' ? 'nav-tab active' : 'nav-tab'} onClick={() => goToTab('features')}>Features</button>
          <button className={activeTab === 'community' ? 'nav-tab active' : 'nav-tab'} onClick={() => goToTab('community')}>Community</button>
        </nav>
        <a className="github-link" href="https://github.com/Jathin-24/install-anything" target="_blank" rel="noreferrer">GitHub <span aria-hidden="true">↗</span></a>
      </header>

        <section className="hero">
          <div className="hero-copy">
            <span className="hero-badge"><span className="badge-tag">Waitlist</span> Early access is open <span aria-hidden="true">→</span></span>
            <h1>Every CLI. Every OS.<br /><span>One safe install plan.</span></h1>
            <p>Install the ia CLI once. After that, ia installs any reviewed tool and shows the exact package-manager command for your OS before anything runs.</p>
            <div className="hero-actions">
              <button className="button primary" onClick={() => goToTab('community')}>Join the launch waitlist <span aria-hidden="true">→</span></button>
              <button className="button ghost" onClick={() => goToTab('discover')}>Explore the catalog <span aria-hidden="true">↓</span></button>
            </div>
            <p className="hero-platforms">Windows · macOS · Linux — one reviewed plan per OS</p>
            <div className="hero-trust">
              <span><b>{toolCount || 13}</b> tools</span>
              <span><b>3</b> systems</span>
              <span><b>0</b> silent runs</span>
              <span><b>Free</b> &amp; open source</span>
            </div>
            <div className="hero-visual" aria-hidden="true">
              <div className="hero-visual-head"><span className="dot" /> ia install — plan ready<span className="hero-visual-os">Your system</span></div>
              {presets.slice(0, 3).map((preset) => (
                <div className="hero-visual-row" key={preset.name}>
                  <ToolIcon name={preset.name} imageUrl={overrides.get(preset.name)?.image_url} />
                  <span>{preset.name}</span>
                  <code>{overrides.get(preset.name)?.command ?? installCommand(preset.name, repositoryByPreset.get(preset.name))}</code>
                </div>
              ))}
              <p className="hero-visual-foot">You see the exact commands first. Nothing runs until you say yes.</p>
            </div>
          </div>

          <aside className="hero-install" aria-label="Install the ia CLI">
            <span className="hero-install-step">Step 1 · install once</span>
            <h2>Get the ia CLI</h2>
            <p>ia is the only tool you install by hand. After that it installs any reviewed tool for you.</p>
            <div className="os-tabs" role="group" aria-label="Choose your system">
              {installTargets.map((target) => (
                <button
                  key={target.id}
                  type="button"
                  aria-pressed={installTarget === target.id}
                  className={installTarget === target.id ? 'os-tab active' : 'os-tab'}
                  onClick={() => setInstallTarget(target.id)}
                >{target.label}</button>
              ))}
            </div>
            {installTargets.filter((target) => target.id === installTarget).map((target) => (
              <div key={target.id}>
                <div className="setup-command">
                  <code>{target.command}</code>
                  <button type="button" className="copy-feedback" onClick={() => void copy(target.command)}>{copyLabel(target.command)}</button>
                </div>
                <p className="setup-note">{target.note}</p>
              </div>
            ))}
            <p className="hero-install-next">Then install anything: <code>ia install gh:nodejs/node</code></p>
            <div className="hero-flow" aria-hidden="true">
              <span className="flow-step"><b>1</b> Copy</span><span className="flow-arrow">→</span>
              <span className="flow-step"><b>2</b> Paste in terminal</span><span className="flow-arrow">→</span>
              <span className="flow-step"><b>3</b> ia shows the plan — you approve</span>
              <span className="flow-line" />
            </div>
          </aside>
        </section>
      </div>

      <main id="main-content">
        <div className="trust-strip">
          <span><b>01</b> Reviewed catalog</span>
          <span><b>02</b> Local installation</span>
          <span><b>03</b> No silent scripts</span>
          <span><b>04</b> Your workspace, your file</span>
        </div>

        {notice && <div className="notice" role="status" aria-live="polite">{notice}<button onClick={() => setNotice('')} aria-label="Dismiss notification">×</button></div>}

        {activeTab === 'discover' && (
          <section className="content-section" id="discover">
            <div className="setup-block">
              <div className="setup-copy">
                <span className="eyebrow">TWO WAYS TO INSTALL</span>
                <h2>Install ia first. Then anything.</h2>
                <p>ia is the tool you install one time. After that it installs the reviewed tools in the catalog, and any setup a maintainer adds later. It shows the plan first, and nothing runs until you say yes.</p>
              </div>
              <div className="setup-steps">
                <article className="setup-card">
                  <span className="step-number">01</span>
                  <h3>One tool at a time</h3>
                  <p>Search the catalog and copy the command from any card. ia finds the matching package manager and shows the exact package ID for your OS.</p>
                  <div className="setup-command">
                    <code>ia install gh:nodejs/node</code>
                    <button type="button" className="copy-feedback" onClick={() => void copy('ia install gh:nodejs/node', 'node')}>{copyLabel('ia install gh:nodejs/node')}</button>
                  </div>
                  <p className="setup-note">Also works for a built-in preset: <code>ia install docker</code></p>
                </article>
                <article className="setup-card">
                  <span className="step-number">02</span>
                  <h3>Or a whole workspace</h3>
                  <p>Pick several tools in Workspaces, download the file, then install them together in one reviewed plan.</p>
                  <div className="setup-command">
                    <code>ia workspace install ia.workspace.json</code>
                    <button type="button" className="copy-feedback" onClick={() => void copy('ia workspace install ia.workspace.json')}>{copyLabel('ia workspace install ia.workspace.json')}</button>
                  </div>
                  <p className="setup-note">Every step is shown first, and nothing runs until you approve it.</p>
                </article>
              </div>
            </div>

            <div className="section-heading">
              <div><span className="eyebrow">THE CATALOG</span><h2>Start with something solid.</h2><p>Search reviewed tools, filter by operating system, and inspect the package manager and package IDs used on each platform.</p></div>
              <div className="catalog-filters">
                <label className="search-box"><span aria-hidden="true">⌕</span><input value={query} onChange={(event) => setQuery(event.target.value)} placeholder="Search tools or projects" aria-label="Search catalog" /></label>
                <label className="platform-filter">Install on
                  <select value={osFilter} onChange={(event) => setOsFilter(event.target.value as OperatingSystem | 'all')} aria-label="Filter by operating system">
                    <option value="all">Any OS</option>
                    {operatingSystems.map((os) => <option key={os} value={os}>{operatingSystemLabels[os]}</option>)}
                  </select>
                </label>
              </div>
            </div>
            {loadError && <div className="error-panel" role="alert">{loadError} Run <code>npm run dev</code> from the web folder so the catalog sync step can prepare the data.</div>}
            {loading ? <div className="loading">Loading reviewed recipes…</div> : (
              <div className="recipe-grid">
                {filteredPresets.map((preset) => {
                  const repo = repositoryByPreset.get(preset.name)
                  const command = overrides.get(preset.name)?.command ?? installCommand(preset.name, repo)
                  const supportedOperatingSystems = operatingSystems.filter((os) =>
                    preset.methods.some((method) => operatingSystemsForMethod(method).includes(os)),
                  )
                  return (
                    <article className="recipe-card" key={preset.name}>
                      <div className="card-top">
                        <ToolIcon name={preset.name} imageUrl={overrides.get(preset.name)?.image_url} />
                        <div className="card-title"><h3><a href={`/tools/${preset.name}`}>{preset.name}</a></h3><span>{repo ? 'REVIEWED REPOSITORY' : preset.methods.length ? 'BUILT-IN PRESET' : 'ADDED BY MAINTAINER'}</span></div>
                        <button className="icon-button" onClick={() => addToWorkspace(preset)} aria-label={`Add ${preset.name} to workspace`} title="Add to workspace">＋</button>
                      </div>
                      <p className="card-description">{overrides.get(preset.name)?.description ?? preset.description}</p>
                      {(preset.tags ?? []).length > 0 && <div className="tag-row">{(preset.tags ?? []).slice(0, 3).map((tag) => <span className="tag" key={tag}>{tag}</span>)}</div>}
                      {repo && <a className="repo-link" href={`https://github.com/${repo}`} target="_blank" rel="noreferrer">github.com/{repo}<span aria-hidden="true">↗</span></a>}
                      {preset.methods.length > 0 && <div className="platform-summary">
                        <span>Available on</span>
                        {supportedOperatingSystems.map((os) => <span className="platform-chip" key={os}>{operatingSystemLabels[os]}</span>)}
                      </div>}
                      {preset.methods.length > 0 && <details className="install-options">
                        <summary>Show install options by OS</summary>
                        <div className="install-option-list">
                          {(osFilter === 'all' ? supportedOperatingSystems : supportedOperatingSystems.filter((os) => os === osFilter)).map((os) => {
                            const methods = preset.methods.filter((method) => operatingSystemsForMethod(method).includes(os))
                            return (
                              <section className="install-platform" key={os}>
                                <h4>{operatingSystemLabels[os]}</h4>
                                {methods.map((method) => (
                                  <div className="install-method" key={`${os}-${method.manager}-${method.packages.join('-')}`}>
                                    <span className="install-manager">{method.manager}{method.cask ? ' · cask' : ''}</span>
                                    <code className="install-packages">{method.packages.join(', ')}</code>
                                    {method.notes && <p className="install-note">{method.notes}</p>}
                                  </div>
                                ))}
                              </section>
                            )
                          })}
                        </div>
                        <p className="install-options-note">Run the command above with ia; it selects a matching method and shows the exact plan for your system before you approve.</p>
                      </details>}
                      <div className="card-command"><code>{command}</code><button className="copy-feedback" onClick={() => void copy(command, preset.name)} aria-label={`Copy ${command}`}>{copyLabel(command)}</button></div>
                    </article>
                  )
                })}
                {!filteredPresets.length && (
                  <div className="empty-state">
                    <p>No reviewed recipe matches {osFilter === 'all' ? 'that search' : `that search for ${operatingSystemLabels[osFilter]}`}.</p>
                    <p>A recipe becomes installable only after a maintainer verifies its official install sources and package IDs. Request the project and it can be reviewed for the catalog.</p>
                    <button className="button primary" onClick={() => goToTab('community')}>Request a project recipe <span aria-hidden="true">↓</span></button>
                  </div>
                )}
              </div>
            )}
            <div className="catalog-note"><span className="note-icon">i</span><p>The catalog is shipped with ia releases and reviewed through GitHub pull requests. A project slug only works if it has an approved mapping; ia never runs a repository's install script. Missing a project? <button className="text-button" onClick={() => goToTab('community')}>Request a recipe</button>.</p></div>
          </section>
        )}

        {activeTab === 'workspace' && (
          <section className="content-section workspace-layout">
            <div className="section-heading">
              <div><span className="eyebrow">REPRODUCIBLE SETUPS</span><h2>Build your workspace.</h2><p>Choose reviewed tools, pin supported versions, then download a portable file for your project.</p></div>
              <div className="workspace-count"><strong>{workspaceTools.length.toString().padStart(2, '0')}</strong><span>TOOLS SELECTED</span></div>
            </div>
            <div className="workspace-builder">
              <div className="builder-form">
                <label>Workspace name<input value={workspaceName} onChange={(event) => setWorkspaceName(event.target.value.toLowerCase())} placeholder="student-toolkit" maxLength={40} /></label>
                {!workspaceNameValid && <span className="field-error">Use lowercase letters, numbers, and hyphens; start with a letter or number.</span>}
                <label>Description <span className="optional">(optional)</span><textarea value={workspaceDescription} onChange={(event) => setWorkspaceDescription(event.target.value)} placeholder="A starter environment for the project team." maxLength={240} rows={3} /></label>
                <div className="selected-heading"><h3>Selected tools</h3><button className="text-button" onClick={() => goToTab('discover')}>＋ Add tools</button></div>
                {workspaceTools.length === 0 ? <div className="selection-empty"><span>＋</span><p>Your workspace is empty.</p><button className="text-button" onClick={() => goToTab('discover')}>Browse the catalog</button></div> : (
                  <div className="selected-list">
                    {workspaceTools.map((tool) => {
                      const preset = presets.find((item) => item.name === tool.name)
                      const repo = repositoryByPreset.get(tool.name)
                      return <div className="selected-tool" key={tool.name}>
                        <ToolIcon name={tool.name} imageUrl={overrides.get(tool.name)?.image_url} /><div><strong>{preset?.name ?? tool.name}</strong><span>{repo ? `github.com/${repo}` : 'local preset'}</span></div>
                        <input className="version-input" aria-label={`Version for ${tool.name}`} placeholder="Latest" value={tool.version ?? ''} onChange={(event) => updateWorkspaceVersion(tool.name, event.target.value.trim())} />
                        <button className="remove-button" onClick={() => removeFromWorkspace(tool.name)} aria-label={`Remove ${tool.name}`}>×</button>
                      </div>
                    })}
                  </div>
                )}
                <button className="button primary full-button" disabled={!workspaceCanDownload} onClick={() => download('ia.workspace.json', workspaceJson)}>Download workspace JSON <span aria-hidden="true">↓</span></button>
                {!workspaceTools.length && <span className="helper-text">Add at least one tool to export a workspace.</span>}
                {!workspaceVersionsValid && <span className="field-error">Version pins may contain letters, numbers, dots, plus signs, hyphens, and underscores only.</span>}
              </div>
              <div className="workspace-preview">
                <div className="preview-heading"><span><i /> ia.workspace.json</span><span className="preview-language">JSON</span></div>
                <pre><code>{workspaceJson}</code></pre>
                <div className="run-command"><span>Then run in your project:</span><code>ia workspace install ia.workspace.json</code><button className="copy-feedback" onClick={() => void copy('ia workspace install ia.workspace.json')}>{copyLabel('ia workspace install ia.workspace.json')}</button></div>
                <div className="preview-footnote">The CLI validates every tool and asks before each installation. Workspace files contain no credentials.</div>
              </div>
            </div>
          </section>
        )}

        {activeTab === 'author' && (
          <section className="content-section author-layout">
            <div className="section-heading">
              <div><span className="eyebrow">CONTRIBUTE A SETUP</span><h2>Make a reusable template.</h2><p>Create a local, data-only preset. Share it as a pull request so maintainers can review the package mapping before it enters the catalog.</p></div>
              <a className="button secondary" href="https://github.com/Jathin-24/install-anything/blob/main/docs/PRESETS.md" target="_blank" rel="noreferrer">Read the guide <span aria-hidden="true">↗</span></a>
            </div>
            <div className="author-builder">
              <div className="builder-form">
                <label>Preset name<input value={presetName} onChange={(event) => setPresetName(event.target.value.toLowerCase())} placeholder="my-tool" maxLength={40} /></label>
                <label>What does it install?<input value={presetDescription} onChange={(event) => setPresetDescription(event.target.value)} placeholder="A short, clear description" maxLength={120} /></label>
                <label>Executable to detect<input value={binary} onChange={(event) => setBinary(event.target.value)} placeholder="my-tool" maxLength={64} /></label>
                <div className="method-list-header"><strong>Install methods</strong><button className="text-button" type="button" onClick={addMethod} disabled={methods.length >= managers.length}>＋ Add platform method</button></div>
                {methods.map((method, index) => <div className="method-row" key={index}>
                  <label>Package manager<select aria-label={`Package manager ${index + 1}`} value={method.manager} onChange={(event) => updateMethod(index, { manager: event.target.value })}>{managers.map((item) => <option key={item} value={item}>{item}</option>)}</select></label>
                  <label>Package ID(s)<input aria-label={`Package IDs ${index + 1}`} value={method.packages} onChange={(event) => updateMethod(index, { packages: event.target.value })} placeholder="vendor.package (comma-separated)" /></label>
                  {methods.length > 1 && <button className="remove-button method-remove" type="button" onClick={() => removeMethod(index)} aria-label={`Remove method ${index + 1}`}>×</button>}
                </div>)}
                <span className="helper-text">Each method targets a package manager. Only plain package IDs are accepted; scripts and shell commands cannot be added here.</span>
              </div>
              <div className="workspace-preview">
                <div className="preview-heading"><span><i /> custom-preset.json</span><span className="preview-language">PREVIEW</span></div>
                <pre><code>{generatedPreset ? JSON.stringify(generatedPreset, null, 2) : '{\n  "schema": 1,\n  "name": "...",\n  "detect": [...],\n  "methods": [...]\n}'}</code></pre>
                <div className="run-command"><span>Validate and try locally:</span><code>ia presets validate custom-preset.json</code><button className="copy-feedback" onClick={() => void copy('ia presets validate custom-preset.json')}>{copyLabel('ia presets validate custom-preset.json')}</button></div>
                <button className="button primary full-button" disabled={!generatedPreset} onClick={() => generatedPreset && download(`${presetName}.json`, JSON.stringify(generatedPreset, null, 2))}>Download preset JSON <span aria-hidden="true">↓</span></button>
                <div className="preview-footnote">This is a local draft, not a published community recipe. Submit a pull request for review; do not include install scripts.</div>
              </div>
            </div>
          </section>
        )}

        {activeTab === 'features' && (
          <section className="content-section" id="features">
            <div className="section-heading">
              <div>
                <span className="eyebrow">HOW IA PROTECTS YOUR MACHINE</span>
                <h2>Safe by design, step by step.</h2>
                <p>Every install follows three rules: show the plan first, run one tool at a time in order, and stop at the first error. Nothing runs until you say yes.</p>
              </div>
              <a className="button secondary" href="/quickstart">Read the quickstart <span aria-hidden="true">↗</span></a>
            </div>
            <div className="flow-detail" role="list" aria-label="How installs run">
              <div className="flow-detail-step" role="listitem">
                <span className="flow-detail-num">1</span>
                <div>
                  <strong>You pick tools in order</strong>
                  <span>With many tools, they run in the order you pick.</span>
                </div>
              </div>
              <span className="flow-detail-arrow" aria-hidden="true">→</span>
              <div className="flow-detail-step" role="listitem">
                <span className="flow-detail-num">2</span>
                <div>
                  <strong>ia shows the exact plan</strong>
                  <span>The manager and the full command for your system.</span>
                </div>
              </div>
              <span className="flow-detail-arrow" aria-hidden="true">→</span>
              <div className="flow-detail-step" role="listitem">
                <span className="flow-detail-num">3</span>
                <div>
                  <strong>You approve — or not</strong>
                  <span>Nothing runs until you say yes.</span>
                </div>
              </div>
              <span className="flow-detail-arrow" aria-hidden="true">→</span>
              <div className="flow-detail-step warn" role="listitem">
                <span className="flow-detail-num">!</span>
                <div>
                  <strong>Stops at the first error</strong>
                  <span>ia shows the last output and stops. Installed tools stay. Undo with ia uninstall.</span>
                </div>
              </div>
            </div>
            <div className="feature-grid">
              {featureCards.map((card) => (
                <article className="feature-card" key={card.num}>
                  <span className="step-number">{card.num}</span>
                  <h3>{card.title}</h3>
                  <p>{card.body}</p>
                </article>
              ))}
            </div>
            <div className="catalog-note">
              <span className="note-icon">!</span>
              <p><strong>Please take care:</strong> ia does not auto-rollback. If a step fails, tools already installed stay installed. Remove them with <code>ia uninstall &lt;tool&gt;</code>. A repository install script is never run.</p>
            </div>
          </section>
        )}
        {activeTab === 'community' && (
          <section className="content-section">
            <div className="section-heading">
              <div>
                <span className="eyebrow">COMMUNITY, WITHOUT PUBLIC ACCOUNTS</span>
                <h2>Help choose what gets easier.</h2>
                <p>Join the launch waitlist or suggest an upstream project. The maintainer reviews every request before anything is added.</p>
              </div>
            </div>
            <div className="catalog-note community-policy">
              <span className="note-icon">i</span>
              <p>There is no public sign-up, login, or hosted recipe publishing. Templates can be drafted locally and proposed through GitHub; only reviewed changes enter the released catalog.</p>
            </div>
            <PublicIntake />
          </section>
        )}
      </main>

      <section className="launch-cta" aria-label="Start with Install Anything">
        <div className="launch-cta-mark" aria-hidden="true"><LogoMark size={56} /></div>
        <div className="launch-cta-copy">
          <span className="eyebrow">LAUNCH IS NEAR</span>
          <h2>Install once. Then install <em>anything</em>.</h2>
          <p>One small CLI. Every reviewed tool. No silent scripts, no guessing, no surprises — you approve every command before it runs.</p>
        </div>
        <div className="launch-cta-actions">
          <button className="button primary" onClick={() => goToTab('community')}>Join the launch waitlist <span aria-hidden="true">→</span></button>
          <a className="button ghost" href="/quickstart">Read the quickstart <span aria-hidden="true">↗</span></a>
        </div>
      </section>

      <footer className="footer">
        <a className="brand footer-brand" href="#"><LogoMark size={36} /><span className="brand-word">install <em>anything</em></span></a>
        <span>Open source, reviewed by people. Installed with your approval.</span>
        <a href="/quickstart">Quickstart</a>
        <a href="/help">Install help</a>
        <a href="/requested">Requested tools</a>
        <a href="/privacy.html">Privacy</a>
        <a href="https://github.com/Jathin-24/install-anything" target="_blank" rel="noreferrer">Contribute on GitHub ↗</a>
      </footer>
    </div>
  )
}

export default App
