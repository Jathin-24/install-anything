/**
 * Install Anything mark — premium launch logo.
 *
 * One idea: a solid geometric arrow falling into a tray, drawn on a
 * deep-violet gradient squircle. The arrow is a filled shape (not a thin
 * stroke) so it stays crisp at 16px, and the tray reads at a glance.
 * The same mark serves the header, footer, favicon and social card.
 *
 * Geometry (64×64 grid):
 *  - Squircle: rx 16, violet gradient (#3b1d8f → #1e0f4d) with a faint
 *    inner highlight along the top edge for a pressed-glass feel.
 *  - Arrow: filled shaft + triangular head, white, centred on x=32.
 *  - Tray: lavender U-shape with rounded corners under the arrow tip.
 */
export function LogoMark({ size = 40 }: { size?: number }) {
  return (
    <svg
      width={size}
      height={size}
      viewBox="0 0 64 64"
      role="img"
      aria-label="Install Anything logo"
      style={{ display: 'block', flex: '0 0 auto' }}
    >
      <defs>
        <linearGradient id="ia-logo-bg" x1="0" y1="0" x2="1" y2="1">
          <stop offset="0%" stopColor="#4c26c9" />
          <stop offset="55%" stopColor="#2b1a63" />
          <stop offset="100%" stopColor="#180b3d" />
        </linearGradient>
        <linearGradient id="ia-logo-edge" x1="0" y1="0" x2="0" y2="1">
          <stop offset="0%" stopColor="#ffffff" stopOpacity="0.35" />
          <stop offset="45%" stopColor="#ffffff" stopOpacity="0" />
        </linearGradient>
      </defs>
      <rect width="64" height="64" rx="16" fill="url(#ia-logo-bg)" />
      <rect width="64" height="64" rx="16" fill="url(#ia-logo-edge)" />
      <rect x="0.75" y="0.75" width="62.5" height="62.5" rx="15.25" fill="none" stroke="#ffffff" strokeOpacity="0.18" strokeWidth="1.5" />
      {/* Arrow: shaft + head as one filled geometric shape */}
      <path
        d="M28.5 10h7v19.2l5.6-5.6 4.2 4.2L32 41.1 18.7 27.8l4.2-4.2 5.6 5.6V10Z"
        fill="#ffffff"
      />
      {/* Tray: the destination the arrow lands in */}
      <path
        d="M14 42h9v4.5h18V42h9v9.5A6.5 6.5 0 0 1 43.5 58h-23A6.5 6.5 0 0 1 14 51.5V42Z"
        fill="#a78bfa"
      />
    </svg>
  )
}

/**
 * Favicon: same mark, simplified for 16px. Solid shapes only —
 * the arrow head and tray merge into one white/lavender silhouette.
 */
export const faviconSvg = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 64 64"><defs><linearGradient id="g" x1="0" y1="0" x2="1" y2="1"><stop offset="0%" stop-color="#4c26c9"/><stop offset="100%" stop-color="#180b3d"/></linearGradient></defs><rect width="64" height="64" rx="16" fill="url(#g)"/><path d="M28.5 10h7v19.2l5.6-5.6 4.2 4.2L32 41.1 18.7 27.8l4.2-4.2 5.6 5.6V10Z" fill="#fff"/><path d="M14 42h9v4.5h18V42h9v9.5A6.5 6.5 0 0 1 43.5 58h-23A6.5 6.5 0 0 1 14 51.5V42Z" fill="#a78bfa"/></svg>`
