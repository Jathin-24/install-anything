import { readFile, writeFile } from 'node:fs/promises'
import { resolve } from 'node:path'
import { loadEnv } from 'vite'

const dist = resolve(process.cwd(), 'dist')
const localEnv = loadEnv('production', process.cwd(), 'VITE_')
const site = (process.env.VITE_SITE_URL || localEnv.VITE_SITE_URL)?.trim()
let html = await readFile(resolve(dist, 'index.html'), 'utf8')

if (!site) {
  if (process.env.VERCEL === '1') {
    throw new Error('VITE_SITE_URL must be set to the canonical HTTPS domain before deploying on Vercel.')
  }
  html = html.replace(/<[^>]*__IA_SITE_URL__[^>]*>\s*/g, '')
  html = html.replace('<!-- IA_JSONLD -->', '')
  console.warn('VITE_SITE_URL is unset; canonical metadata, sitemap, and robots sitemap reference were omitted.')
} else {
  const parsed = new URL(site)
  if (parsed.protocol !== 'https:' || parsed.pathname !== '/' || parsed.search || parsed.hash || parsed.username || parsed.password) {
    throw new Error('VITE_SITE_URL must be the canonical HTTPS origin, for example https://example.com.')
  }
  const origin = parsed.origin
  const schema = {
    '@context': 'https://schema.org',
    '@type': 'WebApplication',
    name: 'Install Anything',
    applicationCategory: 'DeveloperApplication',
    operatingSystem: 'Windows, macOS, and Linux',
    description: 'Discover reviewed developer setup recipes and build portable workspaces.',
    url: `${origin}/`,
  }
  html = html.replaceAll('__IA_SITE_URL__', origin)
  html = html.replace(
    '<!-- IA_JSONLD -->',
    `<script type="application/ld+json">${JSON.stringify(schema)}</script>`,
  )
  await writeFile(resolve(dist, 'robots.txt'), `User-agent: *\nAllow: /\nDisallow: /admin\nSitemap: ${origin}/sitemap.xml\n`)
  const pages = ['/', '/quickstart', '/help', '/requested', '/privacy.html']
  let toolPages = []
  try {
    const presets = JSON.parse(await readFile(resolve(dist, 'data', 'presets.json'), 'utf8'))
    toolPages = presets.map((preset) => `/tools/${preset.name}`)
  } catch {
    toolPages = []
  }
  const urls = [...pages, ...toolPages].map((page) => `  <url><loc>${origin}${page}</loc></url>\n`).join('')
  await writeFile(resolve(dist, 'sitemap.xml'), `<?xml version="1.0" encoding="UTF-8"?>\n<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">\n${urls}</urlset>\n`)
}

await writeFile(resolve(dist, 'index.html'), html)
