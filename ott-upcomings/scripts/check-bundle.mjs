// Fails when a route's first-load JavaScript exceeds its gzipped budget.
// First-load JS = the shared runtime (build-manifest rootMainFiles) plus every
// chunk the route's segments need (layout, page, error and not-found
// boundaries) from its client reference manifest. The nomodule polyfill is
// excluded: modern browsers never download it.
//
// Usage: node scripts/check-bundle.mjs [--route /page] [--budget-kb 200] [--dir .next]
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { runInNewContext } from 'node:vm'
import { gzipSync } from 'node:zlib'

const args = Object.fromEntries(
  process.argv
    .slice(2)
    .join(' ')
    .split(/\s*--/)
    .filter(Boolean)
    .map((a) => a.split(/\s+/)),
)
const dir = args.dir ?? '.next'
const route = args.route ?? '/page'
const budgetKb = Number(args['budget-kb'] ?? 200)

function routeChunks(route) {
  const file = join(dir, 'server', 'app', `${route.replace(/^\//, '')}_client-reference-manifest.js`)
  const sandbox = { self: {}, globalThis: {} }
  sandbox.globalThis = sandbox.self
  runInNewContext(readFileSync(file, 'utf8'), sandbox)
  const manifest = sandbox.self.__RSC_MANIFEST?.[route]
  if (!manifest?.entryJSFiles) throw new Error(`check-bundle: no client manifest for ${route} in ${file}`)
  return Object.values(manifest.entryJSFiles).flat()
}

const build = JSON.parse(readFileSync(join(dir, 'build-manifest.json'), 'utf8'))
const files = [...new Set([...build.rootMainFiles, ...routeChunks(route)])].sort()
if (files.length === 0) throw new Error('check-bundle: no chunks found; is the build complete?')

const rows = files.map((f) => {
  const raw = readFileSync(join(dir, f))
  return { file: f, raw: raw.length, gzip: gzipSync(raw, { level: 9 }).length }
})
const total = rows.reduce((sum, r) => sum + r.gzip, 0)
const kb = (n) => (n / 1024).toFixed(1)

for (const r of rows.sort((a, b) => b.gzip - a.gzip)) {
  console.log(`${kb(r.gzip).padStart(7)} KB gz  ${kb(r.raw).padStart(7)} KB  ${r.file}`)
}
console.log(`check-bundle: ${route} first-load JS ${kb(total)} KB gzipped (budget ${budgetKb} KB)`)
if (total > budgetKb * 1024) {
  console.error(`check-bundle: over budget by ${kb(total - budgetKb * 1024)} KB`)
  process.exit(1)
}
