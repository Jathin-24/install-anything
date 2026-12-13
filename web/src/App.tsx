import { useEffect, useMemo, useState } from 'react'
import PublicIntake from './PublicIntake.tsx'
import './App.css'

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

const managers = ['apt', 'dnf', 'pacman', 'zypper', 'apk', 'brew', 'winget', 'choco', 'scoop']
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
}
const slugPattern = /^[a-z0-9][a-z0-9._-]{0,39}$/
const binaryPattern = /^[A-Za-z0-9][A-Za-z0-9._+-]{0,63}$/
const packagePattern = /^[A-Za-z0-9][A-Za-z0-9+._:@=/-]{0,99}$/
const versionPattern = /^[A-Za-z0-9][A-Za-z0-9._+-]{0,63}$/

function operatingSystemsForMethod(method: Method): OperatingSystem[] {
  const supported = managerOperatingSystems[method.manager] ?? []
  return method.os ? supported.filter((os) => method.os?.includes(os)) : supported
}

function App() {
  const [presets, setPresets] = useState<Preset[]>([])
  const [catalog, setCatalog] = useState<Catalog | null>(null)
  const [loading, setLoading] = useState(true)
  const [loadError, setLoadError] = useState('')
  const [activeTab, setActiveTab] = useState<'discover' | 'workspace' | 'author' | 'community'>('discover')
  const [query, setQuery] = useState('')
  const [osFilter, setOsFilter] = useState<OperatingSystem | 'all'>('all')
  const [workspaceName, setWorkspaceName] = useState('student-toolkit')
  const [workspaceDescription, setWorkspaceDescription] = useState('')
  const [workspaceTools, setWorkspaceTools] = useState<WorkspaceTool[]>([])
  const [presetName, setPresetName] = useState('')
  const [presetDescription, setPresetDescription] = useState('')
  const [binary, setBinary] = useState('')
  const [methods, setMethods] = useState([{ manager: 'winget', packages: '' }])
  const [notice, setNotice] = useState('')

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

  const repositoryByPreset = useMemo(() => {
    const result = new Map<string, string>()
    for (const entry of catalog?.repositories ?? []) result.set(entry.preset, entry.repo)
    return result
  }, [catalog])

  const filteredPresets = useMemo(() => {
    const needle = query.trim().toLowerCase()
    return [...presets]
      .filter((preset) => {
        if (!needle) return true
        const repo = repositoryByPreset.get(preset.name) ?? ''
        return `${preset.name} ${preset.description} ${(preset.tags ?? []).join(' ')} ${repo}`
          .toLowerCase()
          .includes(needle)
      })
      .filter((preset) => (
        osFilter === 'all' ||
        preset.methods.some((method) => operatingSystemsForMethod(method).includes(osFilter))
      ))
      .sort((a, b) => a.name.localeCompare(b.name))
  }, [presets, query, repositoryByPreset, osFilter])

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

  async function copy(value: string) {
    try {
      await navigator.clipboard.writeText(value)
      setNotice('Copied to clipboard.')
    } catch {
      setNotice('Clipboard access is unavailable. Select and copy the command shown.')
    }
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
      <header className="topbar">
        <a className="brand" href="#" aria-label="Install Anything home">
          <span className="brand-mark">ia</span>
          <span>install anything</span>
        </a>
        <nav className="nav-tabs" aria-label="Main navigation">
          <button className={activeTab === 'discover' ? 'nav-tab active' : 'nav-tab'} onClick={() => setActiveTab('discover')}>Discover</button>
          <button className={activeTab === 'workspace' ? 'nav-tab active' : 'nav-tab'} onClick={() => setActiveTab('workspace')}>Workspaces</button>
          <button className={activeTab === 'author' ? 'nav-tab active' : 'nav-tab'} onClick={() => setActiveTab('author')}>Create a template</button>
          <button className={activeTab === 'community' ? 'nav-tab active' : 'nav-tab'} onClick={() => setActiveTab('community')}>Community</button>
        </nav>
        <a className="github-link" href="https://github.com/Jathin-24/install-anything" target="_blank" rel="noreferrer">GitHub <span aria-hidden="true">↗</span></a>
      </header>

      <main>
        <section className="hero">
          <div className="hero-copy">
            <span className="eyebrow"><span className="status-dot" /> REVIEWED RECIPES · OPEN SOURCE</span>
            <h1>One setup.<br /><span>Any environment.</span></h1>
            <p>Find trusted developer tools, compose a project workspace, and let the ia CLI show exactly what it will install before you approve.</p>
            <div className="hero-actions">
              <button className="button primary" onClick={() => setActiveTab('discover')}>Explore the catalog <span aria-hidden="true">↓</span></button>
              <button className="button secondary" onClick={() => setActiveTab('workspace')}>Build a workspace</button>
            </div>
          </div>
          <div className="terminal-card" aria-label="Example installation command">
            <div className="terminal-top"><span /><span /><span /><b>ia — safe by design</b></div>
            <div className="terminal-body">
              <p><span className="terminal-muted">$</span> ia install gh:nodejs/node</p>
              <p className="terminal-success">Plan: install node (via winget)</p>
              <p className="terminal-muted">  1. winget install OpenJS.NodeJS.LTS</p>
              <p className="terminal-question">Proceed? [y/N] <i>_</i></p>
              <div className="terminal-rule" />
              <p className="terminal-caption">Preview first. Nothing runs without your approval.</p>
            </div>
          </div>
          <div className="hero-orb orb-one" />
          <div className="hero-orb orb-two" />
        </section>

        <div className="trust-strip">
          <span><b>01</b> Reviewed catalog</span>
          <span><b>02</b> Local installation</span>
          <span><b>03</b> No silent scripts</span>
          <span><b>04</b> Your workspace, your file</span>
        </div>

        {notice && <div className="notice" role="status">{notice}<button onClick={() => setNotice('')} aria-label="Dismiss notification">×</button></div>}

        {activeTab === 'discover' && (
          <section className="content-section" id="discover">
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
                  const command = repo ? `ia install gh:${repo}` : `ia install ${preset.name}`
                  const supportedOperatingSystems = operatingSystems.filter((os) =>
                    preset.methods.some((method) => operatingSystemsForMethod(method).includes(os)),
                  )
                  return (
                    <article className="recipe-card" key={preset.name}>
                      <div className="card-top">
                        <div className={`tool-icon icon-${preset.name.slice(0, 1)}`}>{preset.name.slice(0, 1).toUpperCase()}</div>
                        <div className="card-title"><h3>{preset.name}</h3><span>{repo ? 'REVIEWED REPOSITORY' : 'BUILT-IN PRESET'}</span></div>
                        <button className="icon-button" onClick={() => addToWorkspace(preset)} aria-label={`Add ${preset.name} to workspace`} title="Add to workspace">＋</button>
                      </div>
                      <p className="card-description">{preset.description}</p>
                      <div className="tag-row">{(preset.tags ?? []).slice(0, 3).map((tag) => <span className="tag" key={tag}>{tag}</span>)}</div>
                      {repo && <a className="repo-link" href={`https://github.com/${repo}`} target="_blank" rel="noreferrer">github.com/{repo}<span aria-hidden="true">↗</span></a>}
                      <div className="platform-summary">
                        <span>Available on</span>
                        {supportedOperatingSystems.map((os) => <span className="platform-chip" key={os}>{operatingSystemLabels[os]}</span>)}
                      </div>
                      <details className="install-options">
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
                      </details>
                      <div className="card-command"><code>{command}</code><button onClick={() => void copy(command)} aria-label={`Copy ${command}`}>Copy</button></div>
                    </article>
                  )
                })}
                {!filteredPresets.length && (
                  <div className="empty-state">
                    <p>No reviewed recipe matches {osFilter === 'all' ? 'that search' : `that search for ${operatingSystemLabels[osFilter]}`}.</p>
                    <p>A recipe becomes installable only after a maintainer verifies its official install sources and package IDs. Request the project and it can be reviewed for the catalog.</p>
                    <button className="button primary" onClick={() => setActiveTab('community')}>Request a project recipe <span aria-hidden="true">↓</span></button>
                  </div>
                )}
              </div>
            )}
            <div className="catalog-note"><span className="note-icon">i</span><p>The catalog is shipped with ia releases and reviewed through GitHub pull requests. A project slug only works if it has an approved mapping; ia never runs a repository's install script. Missing a project? <button className="text-button" onClick={() => setActiveTab('community')}>Request a recipe</button>.</p></div>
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
                <div className="selected-heading"><h3>Selected tools</h3><button className="text-button" onClick={() => setActiveTab('discover')}>＋ Add tools</button></div>
                {workspaceTools.length === 0 ? <div className="selection-empty"><span>＋</span><p>Your workspace is empty.</p><button className="text-button" onClick={() => setActiveTab('discover')}>Browse the catalog</button></div> : (
                  <div className="selected-list">
                    {workspaceTools.map((tool) => {
                      const preset = presets.find((item) => item.name === tool.name)
                      const repo = repositoryByPreset.get(tool.name)
                      return <div className="selected-tool" key={tool.name}>
                        <div><strong>{preset?.name ?? tool.name}</strong><span>{repo ? `github.com/${repo}` : 'local preset'}</span></div>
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
                <div className="run-command"><span>Then run in your project:</span><code>ia workspace install ia.workspace.json</code><button onClick={() => void copy('ia workspace install ia.workspace.json')}>Copy</button></div>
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
                <div className="run-command"><span>Validate and try locally:</span><code>ia presets validate custom-preset.json</code><button onClick={() => void copy('ia presets validate custom-preset.json')}>Copy</button></div>
                <button className="button primary full-button" disabled={!generatedPreset} onClick={() => generatedPreset && download(`${presetName}.json`, JSON.stringify(generatedPreset, null, 2))}>Download preset JSON <span aria-hidden="true">↓</span></button>
                <div className="preview-footnote">This is a local draft, not a published community recipe. Submit a pull request for review; do not include install scripts.</div>
              </div>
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

      <footer className="footer">
        <a className="brand footer-brand" href="#"><span className="brand-mark">ia</span><span>install anything</span></a>
        <span>Open source, reviewed by people. Installed with your approval.</span>
        <a href="/privacy.html">Privacy</a>
        <a href="https://github.com/Jathin-24/install-anything" target="_blank" rel="noreferrer">Contribute on GitHub ↗</a>
      </footer>
    </div>
  )
}

export default App
