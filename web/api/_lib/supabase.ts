/** One place for the Supabase project URL and the service-role request helper. */

export function supabaseBase(): string | null {
  const value = process.env.SUPABASE_URL
  if (!value) return null
  try {
    const parsed = new URL(value)
    if (parsed.protocol !== 'https:' || parsed.pathname !== '/' || parsed.search || parsed.hash) return null
    if (parsed.username || parsed.password) return null
    return parsed.origin
  } catch {
    return null
  }
}

export function supabaseKey(): string | null {
  return process.env.SUPABASE_SERVICE_ROLE_KEY ?? null
}

export async function supabaseRequest(
  path: string,
  init: { method?: string; body?: unknown; prefer?: string; timeout?: number } = {},
): Promise<Response> {
  const base = supabaseBase()
  const key = supabaseKey()
  if (!base || !key) throw new Error('Supabase service is not configured')
  return fetch(`${base}${path}`, {
    method: init.method ?? 'POST',
    headers: {
      apikey: key,
      Authorization: `Bearer ${key}`,
      'Content-Type': 'application/json',
      ...(init.prefer ? { Prefer: init.prefer } : {}),
    },
    body: init.body === undefined ? undefined : JSON.stringify(init.body),
    signal: AbortSignal.timeout(init.timeout ?? 8000),
  })
}
