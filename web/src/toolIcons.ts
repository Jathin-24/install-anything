/** Brand icons for every reviewed tool.
 *  Official logos come from the Simple Icons set (CC0) on the jsDelivr CDN.
 *  Three tools have no Simple Icons entry (jq, ripgrep, VS Code) and draw a
 *  clean fallback glyph instead (see ToolIcon in App.tsx). */

export type ToolIcon = { kind: 'cdn'; url: string } | { kind: 'glyph'; label: string }

export const iconCdn = (slug: string): ToolIcon => ({
  kind: 'cdn',
  url: `https://cdn.jsdelivr.net/npm/simple-icons@14/icons/${slug}.svg`,
})

const glyph = (label: string): ToolIcon => ({ kind: 'glyph', label })

const toolIcons: Record<string, ToolIcon> = {
  node: iconCdn('nodedotjs'),
  python: iconCdn('python'),
  go: iconCdn('go'),
  rust: iconCdn('rust'),
  docker: iconCdn('docker'),
  git: iconCdn('git'),
  gh: iconCdn('github'),
  cmake: iconCdn('cmake'),
  neovim: iconCdn('neovim'),
  make: iconCdn('gnu'),
  jq: glyph('jq'),
  ripgrep: glyph('rg'),
  vscode: glyph('VS'),
}

export function toolIcon(name: string): ToolIcon {
  return toolIcons[name] ?? glyph(name.slice(0, 2).toUpperCase())
}

/** The one-line install command shown on a card. A reviewed repository alias
 *  (gh:owner/repo) wins over the built-in preset name. */
export function installCommand(name: string, repo: string | undefined): string {
  return repo ? `ia install gh:${repo}` : `ia install ${name}`
}
