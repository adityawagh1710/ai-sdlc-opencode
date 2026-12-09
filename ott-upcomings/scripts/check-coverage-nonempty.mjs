// Fails when the TypeScript coverage run measured no statements. Vitest's
// thresholds treat 0/0 as passing, which would let the 80% gate pass on nothing.
import { readFileSync } from 'node:fs'

const summaryPath = 'coverage/coverage-summary.json'

let total
try {
  total = JSON.parse(readFileSync(summaryPath, 'utf8')).total
} catch (err) {
  console.error(`check-coverage-nonempty: cannot read ${summaryPath}: ${err.message}`)
  process.exit(1)
}

const statements = total?.statements?.total ?? 0
if (statements === 0) {
  console.error(
    'check-coverage-nonempty: coverage measured 0 statements; the coverage include patterns match no tested source',
  )
  process.exit(1)
}
console.log(`check-coverage-nonempty: ${statements} statements measured`)
