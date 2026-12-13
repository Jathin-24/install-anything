/** Brand icons for every reviewed tool.
 *  Official logos come from the Simple Icons set (CC0), self-hosted in
 *  /icons so they never depend on a CDN. jq, ripgrep and VS Code have no
 *  Simple Icons entry, so /icons holds small hand-drawn marks for them. */

export type ToolIcon = { kind: 'cdn'; url: string } | { kind: 'glyph'; label: string }

const selfHosted = (file: string): ToolIcon => ({
  kind: 'cdn',
  url: `/icons/${file}.svg`,
})

const glyph = (label: string): ToolIcon => ({ kind: 'glyph', label })

const toolIcons: Record<string, ToolIcon> = {
  node: selfHosted('node'),
  python: selfHosted('python'),
  go: selfHosted('go'),
  rust: selfHosted('rust'),
  docker: selfHosted('docker'),
  git: selfHosted('git'),
  gh: selfHosted('gh'),
  cmake: selfHosted('cmake'),
  neovim: selfHosted('neovim'),
  make: selfHosted('make'),
  jq: selfHosted('jq'),
  ripgrep: selfHosted('ripgrep'),
  vscode: selfHosted('vscode'),
}

export function toolIcon(name: string): ToolIcon {
  return toolIcons[name] ?? glyph(name.slice(0, 2).toUpperCase())
}

/** The one-line install command shown on a card. A reviewed repository alias
 *  (gh:owner/repo) wins over the built-in preset name. */
export function installCommand(name: string, repo: string | undefined): string {
  return repo ? `ia install gh:${repo}` : `ia install ${name}`
}
