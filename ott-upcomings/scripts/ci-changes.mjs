// CI change classifier: reads the pull request's changed files from stdin as
// NUL-separated repo-root paths and prints docs_only=true only when every one
// is documentation. Anything else, including no input, prints docs_only=false.
import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'

const APP = 'ott-upcomings/'

/** True for openspec/ files and for Markdown outside the app, at its top level or under its docs/. */
export function isDocsPath(path) {
  if (path.startsWith('openspec/')) return true
  if (!path.endsWith('.md')) return false
  if (!path.startsWith(APP)) return true
  const inApp = path.slice(APP.length)
  return !inApp.includes('/') || inApp.startsWith('docs/')
}

/** True when the list is non-empty and every path is documentation. */
export function isDocsOnly(paths) {
  return paths.length > 0 && paths.every(isDocsPath)
}

/** The GITHUB_OUTPUT line for NUL-separated paths; it never echoes a path. */
export function classify(input) {
  const paths = input.split('\0').filter((p) => p !== '')
  return isDocsOnly(paths) ? 'docs_only=true' : 'docs_only=false'
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  process.stdout.write(`${classify(readFileSync(0, 'utf8'))}\n`)
}
