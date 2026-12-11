import { spawnSync } from 'node:child_process'
import { fileURLToPath } from 'node:url'
import fc from 'fast-check'
import { describe, expect, test } from 'vitest'
import { classify, isDocsOnly, isDocsPath } from './ci-changes.mjs'

const SCRIPT = fileURLToPath(new URL('./ci-changes.mjs', import.meta.url))

const DOCS = [
  'openspec/specs/release-calendar/spec.md',
  'openspec/changes/archive/2026-12-11-polish-calendar-ui/.openspec.yaml',
  'README.md',
  '.agents/skills/openspec-apply-change/SKILL.md',
  '.github/pull_request_template.md',
  'ott-upcomings/AGENTS.md',
  'ott-upcomings/docs/quality.md',
  'ott-upcomings/docs/nested/notes.md',
]

const CODE = [
  'ott-upcomings/app/notes.md',
  'ott-upcomings/internal/x.md',
  'ott-upcomings/public/readme.md',
  'ott-upcomings/e2e/plan.md',
  'ott-upcomings/docs/diagram.png',
  'ott-upcomings/components/calendar/CalendarGrid.tsx',
  '.github/workflows/ci.yml',
  '.agents/skills/.openspec-target',
  'README.MD',
  'notes.md.bak',
  'ott-upcomings/openspec/x.md.ts',
]

describe('isDocsPath', () => {
  test.each(DOCS)('%s is documentation', (path) => {
    expect(isDocsPath(path)).toBe(true)
  })

  test.each(CODE)('%s is not documentation', (path) => {
    expect(isDocsPath(path)).toBe(false)
  })
})

describe('isDocsOnly', () => {
  test('an empty list is not docs-only', () => {
    expect(isDocsOnly([])).toBe(false)
  })

  test('a list of documentation paths is docs-only', () => {
    expect(isDocsOnly(DOCS)).toBe(true)
  })

  test('one non-documentation path makes any list not docs-only', () => {
    fc.assert(
      fc.property(fc.array(fc.constantFrom(...DOCS)), fc.constantFrom(...CODE), fc.nat(), (docs, code, at) => {
        const paths = [...docs]
        paths.splice(at % (docs.length + 1), 0, code)
        return !isDocsOnly(paths)
      }),
    )
  })
})

describe('classify', () => {
  test('reads NUL-separated names and prints only the verdict', () => {
    expect(classify('README.md\0openspec/a.md\0')).toBe('docs_only=true')
    expect(classify('README.md\0ott-upcomings/app/page.tsx\0')).toBe('docs_only=false')
    expect(classify('')).toBe('docs_only=false')
  })

  test('the output never contains anything from a file name', () => {
    fc.assert(
      fc.property(fc.array(fc.string({ unit: 'binary' })), (names) => {
        const out = classify(names.map((n) => `${n}\0`).join(''))
        return out === 'docs_only=true' || out === 'docs_only=false'
      }),
    )
  })
})

describe('CLI', () => {
  const run = (input: string) => spawnSync(process.execPath, [SCRIPT], { input, encoding: 'utf8' })

  test('a docs-only list with hostile names prints docs_only=true and nothing else', () => {
    const result = run('openspec/$(touch pwned).md\0openspec/"quote\nnewline".md\0README.md\0')
    expect(result.status).toBe(0)
    expect(result.stdout).toBe('docs_only=true\n')
  })

  test('a list with code prints docs_only=false', () => {
    const result = run('README.md\0ott-upcomings/lib/catalog/ist.ts\0')
    expect(result.stdout).toBe('docs_only=false\n')
  })

  test('empty input prints docs_only=false', () => {
    expect(run('').stdout).toBe('docs_only=false\n')
  })
})
