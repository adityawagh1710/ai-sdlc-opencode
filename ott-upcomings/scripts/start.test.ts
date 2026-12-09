import { expect, test } from 'vitest'
import { configProblems, MIN_SECRET_LENGTH } from './start.mjs'

const a = 'a1'.repeat(16)
const b = 'b2'.repeat(16)
const c = 'c3'.repeat(16)

test('a complete, distinct configuration has no problems', () => {
  expect(configProblems({ AUTH_SECRET: a, SYNC_TOKEN: b, JOBS_TOKEN: c })).toEqual([])
})

test('missing, short and reused secrets are named without their values', () => {
  const problems = configProblems({ AUTH_SECRET: 'tiny-value-xyz', SYNC_TOKEN: b, JOBS_TOKEN: b })
  expect(problems).toEqual([
    `AUTH_SECRET is shorter than ${MIN_SECRET_LENGTH} characters`,
    'SYNC_TOKEN and JOBS_TOKEN must differ',
  ])
  expect(problems.join(' ')).not.toContain(b)
  expect(problems.join(' ')).not.toContain('tiny-value-xyz')
  expect(configProblems({})).toEqual(['AUTH_SECRET is missing', 'SYNC_TOKEN is missing', 'JOBS_TOKEN is missing'])
})
