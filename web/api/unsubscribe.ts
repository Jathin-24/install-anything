import type { APIRequest, APIResponse } from './_lib/http.ts'
import tokenPage from './_lib/tokenPage.ts'

export default function handler(request: APIRequest, response: APIResponse): Promise<void> {
  return tokenPage(request, response, {
    tokenColumn: 'unsubscribe_token',
    patchColumn: 'unsubscribed_at',
    messages: {
      notConfigured: {
        title: 'Not available yet',
        body: 'This site cannot change email settings right now. Try again later.',
      },
      invalid: {
        title: 'This link is not valid',
        body: 'Check that you copied the whole link from the email.',
      },
      already: {
        title: 'This link is no longer active',
        body: 'The address is already unsubscribed, or the link is not valid.',
      },
      success: {
        title: 'You are unsubscribed',
        body: 'We will not send you launch email. Your waitlist row is kept only so the maintainer can finish removing it.',
      },
      failed: {
        title: 'Please try again',
        body: 'We could not update your setting right now. Open the link again in a few minutes.',
      },
    },
  })
}
