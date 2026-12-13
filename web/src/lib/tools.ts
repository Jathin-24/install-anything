/** Shared tool-display data for App, ToolPage and Admin.
 *  The public endpoint returns admin edits; an empty or failed answer simply
 *  means "show the built-in preset data". */

export type ToolOverride = {
  name: string
  image_url: string | null
  description: string | null
  command: string | null
  hidden: boolean
  updated_at?: string | null
  updated_by?: string | null
}

export type ToolOverrideRow = ToolOverride & { updated_at?: string | null; updated_by?: string | null }

export async function fetchToolOverrides(): Promise<Map<string, ToolOverride>> {
  try {
    const response = await fetch('/api/repository-requests?tools=1')
    if (!response.ok) return new Map()
    const payload: unknown = await response.json()
    const rows = payload !== null && typeof payload === 'object'
      ? (payload as { tools?: unknown }).tools
      : null
    if (!Array.isArray(rows)) return new Map()
    const map = new Map<string, ToolOverride>()
    for (const row of rows as ToolOverride[]) {
      if (row && typeof row.name === 'string') map.set(row.name, row)
    }
    return map
  } catch {
    return new Map()
  }
}
