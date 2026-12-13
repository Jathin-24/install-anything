/** One simple launch counter. Sends one small event when a person views a
 *  page, copies a command, or adds a tool to a workspace. It sends no email,
 *  no name and no free text. Failures are silent so tracking can never
 *  break the page. */

export type SiteEvent = 'page_view' | 'copy_command' | 'add_tool'

export function trackEvent(event: SiteEvent, toolName?: string): void {
  try {
    const tool = typeof toolName === 'string' ? toolName.trim().toLowerCase() : ''
    void fetch('/api/events', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({
        type: event,
        path: window.location.pathname || '/',
        ...(tool && /^[a-z0-9][a-z0-9._-]{0,39}$/.test(tool) ? { tool } : {}),
      }),
      keepalive: true,
    }).catch(() => undefined)
  } catch {
    /* Tracking must never stop the page from working. */
  }
}

/** Send the page view once for each page load. */
export function trackPageView(): void {
  trackEvent('page_view')
}
