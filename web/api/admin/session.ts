import type { APIRequest, APIResponse } from '../_lib/http.ts'
import { adminError, authenticateAdmin } from '../_lib/admin.ts'
import { reply } from '../_lib/http.ts'

export default async function handler(request: APIRequest, response: APIResponse): Promise<void> {
  if (request.method !== 'GET') {
    response.setHeader('Allow', 'GET')
    adminError(response, 405, 'Use GET for this endpoint.')
    return
  }
  const admin = await authenticateAdmin(request)
  if (!admin.ok) {
    adminError(response, admin.status, admin.error)
    return
  }
  reply(response, 200, { email: admin.identity.email })
}
