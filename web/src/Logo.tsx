/**
 * Install Anything mark — third version.
 *
 * One idea: the letter "i" drops like a package into an open tray.
 * The stem is a solid white bar. The dot is a small violet-to-white
 * circle above it, like a package falling in. The tray is a simple
 * open box under the stem. Solid shapes only, so the mark stays clear
 * at 16px. The same mark serves the header, footer, favicon and social card.
 *
 * Geometry (64x64 grid):
 *  - Squircle: rx 16, deep violet gradient (#5b2ee0 -> #180b3d).
 *  - Dot: bright lavender-white circle at (32, 16), radius 5.5.
 *  - Stem: white rounded bar, x 28-36, y 26-46.
 *  - Tray: lavender open box, y 40-56, walls at x 12-20 and x 44-52.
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
          <stop offset="0%" stopColor="#5b2ee0" />
          <stop offset="55%" stopColor="#2b1a63" />
          <stop offset="100%" stopColor="#180b3d" />
        </linearGradient>
      </defs>
      <rect width="64" height="64" rx="16" fill="url(#ia-logo-bg)" />
      <rect x="0.75" y="0.75" width="62.5" height="62.5" rx="15.25" fill="none" stroke="#ffffff" strokeOpacity="0.18" strokeWidth="1.5" />
      <circle cx="32" cy="16" r="5.5" fill="#ffffff" />
      <rect x="28" y="26" width="8" height="20" rx="3" fill="#ffffff" />
      <path
        d="M12 40h8v6h24v-6h8v8.5A6.5 6.5 0 0 1 45.5 55h-27A6.5 6.5 0 0 1 12 48.5V40Z"
        fill="#a78bfa"
      />
    </svg>
  )
}

/**
 * Favicon: same mark, simplified for 16px. Solid shapes only.
 */
export const faviconSvg = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 64 64"><defs><linearGradient id="g" x1="0" y1="0" x2="1" y2="1"><stop offset="0%" stop-color="#5b2ee0"/><stop offset="100%" stop-color="#180b3d"/></linearGradient></defs><rect width="64" height="64" rx="16" fill="url(#g)"/><circle cx="32" cy="16" r="5.5" fill="#fff"/><rect x="28" y="26" width="8" height="20" rx="3" fill="#fff"/><path d="M12 40h8v6h24v-6h8v8.5A6.5 6.5 0 0 1 45.5 55h-27A6.5 6.5 0 0 1 12 48.5V40Z" fill="#a78bfa"/></svg>`
