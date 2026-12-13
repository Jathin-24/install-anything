import type { APIRequest, APIResponse } from './_lib/http.ts'
import tokenPage from './_lib/tokenPage.ts'

export default function handler(request: APIRequest, response: APIResponse): Promise<void> {
  return tokenPage(request, response, {
    tokenColumn: 'confirm_token',
    patchColumn: 'confirmed_at',
    messages: {
      notConfigured: {
        title: 'Not available yet',
        body: 'Email confirmation is not configured on this site yet. Try again later.',
      },
      invalid: {
        title: 'This link is not valid',
        body: 'Check that you copied the whole link from the email.',
      },
      already: {
        title: 'Already confirmed or link expired',
        body: 'This address is either already confirmed or the link is no longer valid. You can join again from the website.',
      },
      success: {
        title: 'You are on the list',
        body: 'Your address is confirmed. We will send one launch update when the catalog is ready. You can unsubscribe from that message at any time.',
      },
      failed: {
        title: 'Please try again',
        body: 'We could not confirm your address right now. Open the link again in a few minutes.',
      },
    },
  })
}
