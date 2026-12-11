import { readFileSync } from 'node:fs'
import { describe, expect, test } from 'vitest'

const WORKFLOW = readFileSync(new URL('../../.github/workflows/ci.yml', import.meta.url), 'utf8')
const HEAVY = ['unit', 'perf-signed-out', 'perf-signed-in', 'e2e-shard', 'docker']
const AGGREGATORS: [string, string[]][] = [
  ['perf', ['perf-signed-out', 'perf-signed-in']],
  ['e2e', ['e2e-shard']],
]
const DOCS_ONLY_VALUES = ['true', 'false', '']
const RESULTS = ['success', 'skipped', 'failure', 'cancelled']

type Results = Record<string, string>

/** Each top-level job's YAML block in ci.yml, keyed by job id. */
function jobs(): Record<string, string> {
  const body = WORKFLOW.slice(WORKFLOW.indexOf('\njobs:\n'))
  const parts = body.split(/^ {2}([a-z0-9-]+):\s*$/m)
  const out: Record<string, string> = {}
  for (let i = 1; i + 1 < parts.length; i += 2) {
    const [name, block] = [parts[i], parts[i + 1]]
    if (name !== undefined && block !== undefined) out[name] = block
  }
  return out
}

const JOBS = jobs()

/** One job's block, failing the test when ci.yml has no such job. */
function job(name: string): string {
  const block = JOBS[name]
  if (block === undefined) throw new Error(`ci.yml has no ${name} job`)
  return block
}

/** The job ids a job block lists under needs. */
function needsOf(block: string): string[] {
  const m = /^ {4}needs: (?:\[([^\]]*)\]|([a-z0-9-]+))\s*$/m.exec(block)
  if (!m) return []
  return (m[1] ?? m[2] ?? '').split(',').map((s) => s.trim())
}

/** The first `if:` at the given indent in a block: 4 for the job, 8 for a step. */
function ifAt(block: string, indent: number): string {
  const condition = new RegExp(`^ {${indent}}(?:- )?if: (.+)$`, 'm').exec(block)?.[1]
  if (condition === undefined) throw new Error(`no if: at indent ${indent}`)
  return condition
}

/** Splits a condition into tokens, throwing on anything outside the small grammar the workflow uses. */
function tokenize(expr: string): string[] {
  const src = expr.replace(/^\$\{\{\s*|\s*\}\}$/g, '').trim()
  const re = /\s*(\(|\)|!=|==|!|&&|\|\||'[^']*'|[a-z_][a-z0-9_.-]*(?:\(\))?)/gy
  const tokens: string[] = []
  while (re.lastIndex < src.length) {
    const token = re.exec(src)?.[1]
    if (token === undefined) throw new Error(`unsupported expression: ${expr}`)
    tokens.push(token)
  }
  return tokens
}

/** Evaluates a GitHub Actions condition over needs results, the docs_only output, always() and cancelled(). */
function evaluate(expr: string, docsOnly: string, results: Results): boolean {
  const tokens = tokenize(expr)
  let i = 0
  const peek = () => tokens[i]
  const next = () => tokens[i++]
  const truthy = (v: string | boolean) => v === true || (typeof v === 'string' && v !== '')
  const atom = (t: string): string | boolean => {
    if (t.startsWith("'")) return t.slice(1, -1)
    if (t === 'needs.changes.outputs.docs_only') return docsOnly
    if (t === 'always()') return true
    if (t === 'cancelled()') return false
    const needed = /^needs\.([a-z0-9-]+)\.result$/.exec(t)?.[1]
    const result = needed === undefined ? undefined : results[needed]
    if (result !== undefined) return result
    throw new Error(`unsupported operand ${t} in ${expr}`)
  }
  const primary = (): string | boolean => {
    const t = next()
    if (t === undefined) throw new Error(`unexpected end of ${expr}`)
    if (t !== '(') return atom(t)
    const v = or()
    if (next() !== ')') throw new Error(`unbalanced ( in ${expr}`)
    return v
  }
  const compare = (): string | boolean => {
    const left = primary()
    const op = peek()
    if (op !== '==' && op !== '!=') return left
    next()
    const equal = String(left).toLowerCase() === String(primary()).toLowerCase()
    return op === '==' ? equal : !equal
  }
  const not = (): string | boolean => {
    if (peek() !== '!') return compare()
    next()
    return !truthy(not())
  }
  const and = (): string | boolean => {
    let v = not()
    while (peek() === '&&') {
      next()
      const right = not()
      v = truthy(v) && truthy(right)
    }
    return v
  }
  function or(): string | boolean {
    let v = and()
    while (peek() === '||') {
      next()
      const right = and()
      v = truthy(v) || truthy(right)
    }
    return v
  }
  const value = or()
  if (i !== tokens.length) throw new Error(`trailing tokens in ${expr}`)
  return truthy(value)
}

/** Every assignment of results to the given jobs. */
function combinations(names: string[]): Results[] {
  return names.reduce<Results[]>((acc, name) => acc.flatMap((r) => RESULTS.map((v) => ({ ...r, [name]: v }))), [{}])
}

describe('changes job', () => {
  const block = JOBS.changes ?? ''

  test('exists and lists the pull request files from a two-commit checkout', () => {
    expect(block).toBeDefined()
    expect(block).toMatch(/fetch-depth: 2\b/)
    expect(block).toContain('git diff --name-only -z HEAD^1 HEAD | node scripts/ci-changes.mjs >> "$GITHUB_OUTPUT"')
  })

  test('classifies only pull requests and exposes the verdict as docs_only', () => {
    expect(block).toMatch(/^ {6}docs_only: \$\{\{ steps\.classify\.outputs\.docs_only \}\}$/m)
    const step = block.slice(block.indexOf('id: classify') - 40)
    expect(ifAt(step, 8)).toBe("github.event_name == 'pull_request'")
  })
})

describe('heavy jobs', () => {
  test.each(HEAVY)('%s waits for changes and runs unless docs_only is exactly true', (name) => {
    const block = job(name)
    expect(needsOf(block)).toContain('changes')
    const guard = ifAt(block, 4)
    for (const docsOnly of DOCS_ONLY_VALUES) {
      expect(evaluate(guard, docsOnly, {}), `docs_only=${JSON.stringify(docsOnly)}`).toBe(docsOnly !== 'true')
    }
  })

  test('lint runs on every pull request without waiting for changes', () => {
    expect(needsOf(job('lint'))).toEqual([])
    expect(job('lint')).not.toMatch(/^ {4}if:/m)
  })
})

describe('required aggregators', () => {
  test.each(AGGREGATORS)(
    '%s passes only when every part succeeded, or every part was skipped for a docs-only change',
    (name, parts) => {
      const block = job(name)
      expect(ifAt(block, 4)).toBe('always()')
      expect(needsOf(block)).toEqual(expect.arrayContaining(['changes', ...parts]))
      const failWhen = ifAt(block, 8)
      for (const docsOnly of DOCS_ONLY_VALUES) {
        for (const results of combinations(parts)) {
          const values = parts.map((p) => results[p])
          const pass =
            values.every((v) => v === 'success') || (docsOnly === 'true' && values.every((v) => v === 'skipped'))
          expect(!evaluate(failWhen, docsOnly, results), `${docsOnly} ${JSON.stringify(results)}`).toBe(pass)
        }
      }
    },
  )
})

const LIGHTHOUSE = JSON.parse(readFileSync(new URL('../lighthouserc.json', import.meta.url), 'utf8')) as {
  ci: { collect: { url: string[] } }
}

/** One step of a job block, from its `- name:` line to the next step. */
function step(block: string, name: string): string {
  const start = block.indexOf(`- name: ${name}`)
  if (start < 0) throw new Error(`no step named ${name}`)
  const rest = block.slice(start + 1)
  const end = rest.search(/^ {6}- /m)
  return block.slice(start, end < 0 ? undefined : start + 1 + end)
}

/** The perf-signed-out matrix legs: each leg number with the URLs its --collect.url flags name. */
function legs(): { leg: string; urls: string[] }[] {
  const block = job('perf-signed-out')
  const entries = [...block.matchAll(/^ {10}- leg: (\d+)\n {12}urls: (.+)$/gm)]
  return entries.map((m) => ({
    leg: m[1] ?? '',
    urls: [...(m[2] ?? '').matchAll(/--collect\.url=(\S+)/g)].map((u) => u[1] ?? ''),
  }))
}

describe('signed-out Lighthouse legs', () => {
  test('perf-signed-out runs two legs and lets both finish when one fails', () => {
    const block = job('perf-signed-out')
    expect(block).toMatch(/^ {6}fail-fast: false$/m)
    expect(legs().map((l) => l.leg)).toEqual(['1', '2'])
    expect(legs().every((l) => l.urls.length > 0)).toBe(true)
  })

  test('the legs cover every lighthouserc.json URL exactly once', () => {
    const covered = legs().flatMap((l) => l.urls)
    expect([...covered].sort()).toEqual([...LIGHTHOUSE.ci.collect.url].sort())
  })

  test('each leg passes its own URLs to lhci and uploads its own reports', () => {
    const block = job('perf-signed-out')
    expect(step(block, 'Lighthouse budgets')).toMatch(/run: npm run perf:lighthouse -- \$\{\{ matrix\.urls \}\}$/m)
    expect(block).toMatch(/name: lighthouse-reports-signed-out-\$\{\{ matrix\.leg \}\}$/m)
  })

  test.each(['Go read-latency budget', 'Home first-load JS budget'])('%s runs only in leg 1', (name) => {
    expect(ifAt(step(job('perf-signed-out'), name), 8)).toBe('matrix.leg == 1')
  })
})
