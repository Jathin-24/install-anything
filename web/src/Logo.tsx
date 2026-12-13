/**
 * Install Anything mark — premium launch logo (second version).
 *
 * One idea: the letter i drops like a package into an open tray, drawn on
 * a deep-violet gradient squircle. The stem and dot are filled shapes
 * (not thin strokes) so the mark stays crisp at 16px. The tray is open at
 * the top, so it reads as "install" at a glance. This replaces the first
 * launch version, whose arrow shape looked like a plain download icon.
 * The same mark serves the header, footer, favicon and social card.
 *
 * Geometry (64x64 grid):
 *  - Squircle: rx 16, violet gradient (#5b2ee0 -> #180b3d), inner highlight.
 *  - Stem: white rounded bar, x 28-36, y 26-50.
 *  - Dot: white circle at (32, 17), radius 5.
 *  - Tray: lavender open box under the stem, y 40-55.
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
        <linearGradient id="ia-logo-edge" x1="0" y1="0" x2="0" y2="1">
          <stop offset="0%" stopColor="#ffffff" stopOpacity="0.35" />
          <stop offset="45%" stopColor="#ffffff" stopOpacity="0" />
        </linearGradient>
      </defs>
      <rect width="64" height="64" rx="16" fill="url(#ia-logo-bg)" />
      <rect width="64" height="64" rx="16" fill="url(#ia-logo-edge)" />
      <rect x="0.75" y="0.75" width="62.5" height="62.5" rx="15.25" fill="none" stroke="#ffffff" strokeOpacity="0.18" strokeWidth="1.5" />
      <circle cx="32" cy="17" r="5" fill="#ffffff" />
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
export const faviconSvg = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 64 64"><defs><linearGradient id="g" x1="0" y1="0" x2="1" y2="1"><stop offset="0%" stop-color="#5b2ee0"/><stop offset="100%" stop-color="#180b3d"/></linearGradient></defs><rect width="64" height="64" rx="16" fill="url(#g)"/><circle cx="32" cy="17" r="5" fill="#fff"/><rect x="28" y="26" width="8" height="20" rx="3" fill="#fff"/><path d="M12 40h8v6h24v-6h8v8.5A6.5 6.5 0 0 1 45.5 55h-27A6.5 6.5 0 0 1 12 48.5V40Z" fill="#a78bfa"/></svg>`
