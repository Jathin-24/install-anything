import { access, mkdir, readFile, readdir, writeFile } from 'node:fs/promises'
import { dirname, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'

const scriptDir = dirname(fileURLToPath(import.meta.url))
const repoRoot = resolve(scriptDir, '../..')
const builtinDir = resolve(repoRoot, 'internal/preset/builtin')
const catalogPath = resolve(repoRoot, 'internal/catalog/index.json')
const outputDir = resolve(scriptDir, '../public/data')

async function exists(path) {
  try {
    await access(path)
    return true
  } catch (error) {
    if (error.code === 'ENOENT') return false
    throw error
  }
}

const sourceAvailability = await Promise.all([exists(builtinDir), exists(catalogPath)])
if (sourceAvailability[0] !== sourceAvailability[1]) {
  throw new Error('Preset and catalog source files must both be available.')
}

let presets
let catalog
if (sourceAvailability[0]) {
  const files = (await readdir(builtinDir)).filter((file) => file.endsWith('.json')).sort()
  presets = await Promise.all(
    files.map(async (file) => JSON.parse(await readFile(resolve(builtinDir, file), 'utf8'))),
  )
  catalog = JSON.parse(await readFile(catalogPath, 'utf8'))
} else {
  const presetSnapshot = resolve(outputDir, 'presets.json')
  const catalogSnapshot = resolve(outputDir, 'catalog.json')
  if (!(await exists(presetSnapshot)) || !(await exists(catalogSnapshot))) {
    throw new Error('Repository catalog sources and committed web/public/data snapshots are both missing.')
  }
  presets = JSON.parse(await readFile(presetSnapshot, 'utf8'))
  catalog = JSON.parse(await readFile(catalogSnapshot, 'utf8'))
  console.info('Repository catalog sources are unavailable; validating committed web/public/data snapshots.')
}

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
