import { mkdir, readFile, readdir, writeFile } from 'node:fs/promises'
import { dirname, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'

const scriptDir = dirname(fileURLToPath(import.meta.url))
const repoRoot = resolve(scriptDir, '../..')
const builtinDir = resolve(repoRoot, 'internal/preset/builtin')
const catalogPath = resolve(repoRoot, 'internal/catalog/index.json')
const outputDir = resolve(scriptDir, '../public/data')

const files = (await readdir(builtinDir)).filter((file) => file.endsWith('.json')).sort()
const presets = await Promise.all(
  files.map(async (file) => JSON.parse(await readFile(resolve(builtinDir, file), 'utf8'))),
)
const catalog = JSON.parse(await readFile(catalogPath, 'utf8'))
if (catalog.schema !== 1 || !Array.isArray(catalog.repositories)) {
  throw new Error('Unsupported or invalid community catalog schema')
}
const presetNames = new Set(presets.map((preset) => preset.name))
for (const entry of catalog.repositories) {
  if (!presetNames.has(entry.preset)) {
    throw new Error(`Catalog entry ${entry.repo} refers to missing preset ${entry.preset}`)
  }
}

await mkdir(outputDir, { recursive: true })
await writeFile(resolve(outputDir, 'presets.json'), `${JSON.stringify(presets)}\n`)
await writeFile(resolve(outputDir, 'catalog.json'), `${JSON.stringify(catalog)}\n`)
