/** Classic Install Anything mark: a bold download arrow into a tray.
 *  One file serves the header, the footer, the favicon and paint variations. */
export function LogoMark({ size = 40 }: { size?: number }) {
  return (
    <svg width={size} height={size} viewBox="0 0 64 64" role="img" aria-label="Install Anything logo">
      <rect width="64" height="64" rx="15" fill="#2b1a63" />
      <path d="M32 11v22m0 0-8-8m8 8 8-8" fill="none" stroke="#fff" strokeWidth="5" strokeLinecap="round" strokeLinejoin="round" />
      <path d="M16 43h8v5h16v-5h8v9a5 5 0 0 1-5 5H21a5 5 0 0 1-5-5v-9Z" fill="#a78bfa" />
    </svg>
  )
}

/** Favicon: the same mark at tiny size, kept simple so it reads at 16px. */
export const faviconSvg = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 64 64"><rect width="64" height="64" rx="14" fill="#2b1a63"/><path d="M32 12v20m0 0-8-8m8 8 8-8" fill="none" stroke="#fff" stroke-width="5.5" stroke-linecap="round" stroke-linejoin="round"/><path d="M15 42h9v6h16v-6h9v10a6 6 0 0 1-6 6H21a6 6 0 0 1-6-6V42Z" fill="#a78bfa"/></svg>`
