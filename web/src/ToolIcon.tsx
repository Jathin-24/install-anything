import { useState } from 'react'
import { toolIcon } from './toolIcons.ts'

/** A tool logo: uploaded image first, then the official brand icon, then a
 *  clean letter tile. A broken image falls back to the letter tile. */
export function ToolIcon({ name, imageUrl, large = false }: { name: string; imageUrl?: string | null; large?: boolean }) {
  const [failed, setFailed] = useState(false)
  const icon = toolIcon(name)
  const isUpload = Boolean(imageUrl)
  const src = isUpload && !failed ? imageUrl : icon.kind === 'cdn' ? icon.url : null
  // Small icons load at once (no lazy): they are tiny, and lazy loading
  // leaves empty tiles in browsers that pause off-screen images. Uploaded
  // images get lazy loading instead, since they can be much larger.
  // Uploaded pictures keep their own colour (see index.css for why).
  const uploaded = isUpload && src === imageUrl
  return (
    <span className={large ? 'tool-icon tool-icon-lg' : 'tool-icon'} aria-hidden="true">
      {src ? (
        <img src={src} alt="" className={uploaded ? 'tool-icon-upload' : undefined} loading={uploaded ? 'lazy' : 'eager'} referrerPolicy="no-referrer" onError={() => setFailed(true)} />
      ) : (
        <span className="tool-icon-letters">{name.slice(0, 2).toUpperCase()}</span>
      )}
    </span>
  )
}
