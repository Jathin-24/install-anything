import type { APIRequest, APIResponse } from './_lib/http.ts'
import { logBackendFailure, reply } from './_lib/http.ts'
import { supabaseBase, supabaseKey, supabaseRequest } from './_lib/supabase.ts'

const LIMIT = 50

/**
 * Public list of requested tools. Contact details, descriptions and anything a
 * person typed stay in the database; this endpoint returns the project name,
 * its GitHub link, the review status and the date only.
 */
export default async function handler(request: APIRequest, response: APIResponse): Promise<void> {
  if (request.method !== 'GET') {
    response.setHeader('Allow', 'GET')
    reply(response, 405, { error: 'Use GET for this endpoint.' })
    return
  }
  if (!supabaseBase() || !supabaseKey()) {
    reply(response, 503, { error: 'The requested-tools list is not available yet.' })
    return
  }

  try {
    const upstream = await supabaseRequest(
      `/rest/v1/repository_requests?select=project_name,repository_url,status,created_at&status=neq.declined&order=created_at.desc&limit=${LIMIT}`,
      { method: 'GET', timeout: 6000 },
    )
    if (!upstream.ok) throw new Error(`Database read returned HTTP ${upstream.status}`)
    const rows: unknown = await upstream.json()
    if (!Array.isArray(rows)) throw new Error('Database returned an invalid request list')
    response.setHeader('Cache-Control', 'public, s-maxage=300, stale-while-revalidate=900')
    reply(response, 200, { requests: rows })
  } catch (error) {
    logBackendFailure('Public request list read failed', error)
    reply(response, 503, { error: 'The requested-tools list could not be loaded right now.' })
  }
}
