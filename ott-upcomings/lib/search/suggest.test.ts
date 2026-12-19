import fc from 'fast-check'
import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest'
import {
  createSuggester,
  fetchSuggestions,
  Lru,
  normalizeQuery,
  parseSuggestions,
  SUGGEST_DELAY_MS,
  type Suggestion,
} from './suggest'

const s = (id: number, name = `T${id}`): Suggestion => ({ id, name, season: null, type: 'movie' })

beforeEach(() => vi.useFakeTimers())
afterEach(() => {
  vi.useRealTimers()
  vi.unstubAllGlobals()
})

type Fetcher = (q: string, signal: AbortSignal) => Promise<Suggestion[]>

function setup(fetcher = vi.fn<Fetcher>(async (q) => [s(q.length, q)])) {
  const onResult = vi.fn()
  return { fetcher, onResult, suggester: createSuggester({ fetcher, onResult }) }
}

describe('createSuggester', () => {
  test('typing quickly sends one request per pause, for the latest text', async () => {
    const { fetcher, onResult, suggester } = setup()
    for (const prefix of ['p', 'pa', 'pan', 'panc', 'panch']) {
      suggester.input(prefix)
      await vi.advanceTimersByTimeAsync(50)
    }
    expect(fetcher).not.toHaveBeenCalled()
    await vi.advanceTimersByTimeAsync(SUGGEST_DELAY_MS)
    expect(fetcher).toHaveBeenCalledTimes(1)
    expect(fetcher.mock.calls[0]?.[0]).toBe('panch')
    expect(onResult).toHaveBeenLastCalledWith('panch', [s(5, 'panch')])
  })

  test('a newer request aborts the stale one and only the latest result is shown', async () => {
    const signals: AbortSignal[] = []
    const resolvers: ((v: Suggestion[]) => void)[] = []
    const fetcher = vi.fn(
      (_q: string, signal: AbortSignal) =>
        new Promise<Suggestion[]>((resolve) => {
          signals.push(signal)
          resolvers.push(resolve)
        }),
    )
    const { onResult, suggester } = setup(fetcher)
    suggester.input('mon')
    await vi.advanceTimersByTimeAsync(SUGGEST_DELAY_MS)
    suggester.input('mons')
    expect(signals[0]?.aborted).toBe(true)
    await vi.advanceTimersByTimeAsync(SUGGEST_DELAY_MS)
    resolvers[0]?.([s(1, 'stale')])
    resolvers[1]?.([s(2, 'fresh')])
    await vi.runAllTimersAsync()
    expect(onResult).toHaveBeenCalledTimes(1)
    expect(onResult).toHaveBeenCalledWith('mons', [s(2, 'fresh')])
  })

  test('short input clears suggestions without a request', async () => {
    const { fetcher, onResult, suggester } = setup()
    suggester.input(' a ')
    await vi.runAllTimersAsync()
    expect(fetcher).not.toHaveBeenCalled()
    expect(onResult).toHaveBeenCalledWith('a', [])
  })

  test('repeat queries are served from the cache immediately', async () => {
    const { fetcher, onResult, suggester } = setup()
    suggester.input('code')
    await vi.advanceTimersByTimeAsync(SUGGEST_DELAY_MS)
    suggester.input('code ')
    expect(onResult).toHaveBeenCalledTimes(2)
    expect(fetcher).toHaveBeenCalledTimes(1)
  })

  test('a failed request shows no suggestions', async () => {
    const { onResult, suggester } = setup(vi.fn(async () => Promise.reject(new Error('offline'))))
    suggester.input('code')
    await vi.runAllTimersAsync()
    expect(onResult).toHaveBeenCalledWith('code', [])
  })

  test('cancel stops a pending request', async () => {
    const { fetcher, suggester } = setup()
    suggester.input('code')
    suggester.cancel()
    await vi.runAllTimersAsync()
    expect(fetcher).not.toHaveBeenCalled()
  })
})

test('LRU evicts the least recently used entry', () => {
  const lru = new Lru<number>(2)
  lru.set('a', 1)
  lru.set('b', 2)
  lru.get('a')
  lru.set('c', 3)
  expect(lru.get('b')).toBeUndefined()
  expect(lru.get('a')).toBe(1)
  expect(lru.size).toBe(2)
})

test('parseSuggestions keeps only well-formed items, at most 8', () => {
  expect(parseSuggestions(null)).toEqual([])
  expect(parseSuggestions({ items: 'x' })).toEqual([])
  const good = { id: 3, name: 'Code Saffron', season: 3, type: 'series', extra: '<b>' }
  expect(
    parseSuggestions({ items: [good, { id: '4', name: 'x' }, null, { id: 5, name: 'y', season: 1.5, type: 'movie' }] }),
  ).toEqual([{ id: 3, name: 'Code Saffron', season: 3, type: 'series' }])
  expect(parseSuggestions({ items: Array.from({ length: 12 }, (_, i) => s(i)) })).toHaveLength(8)
  fc.assert(fc.property(fc.anything(), (body) => Array.isArray(parseSuggestions(body))))
})

test('normalizeQuery trims and enforces 2 to 80 characters', () => {
  expect(normalizeQuery('  pa ')).toBe('pa')
  expect(normalizeQuery('p')).toBeNull()
  expect(normalizeQuery('x'.repeat(81))).toBeNull()
})

test('fetchSuggestions calls the same-origin endpoint and rejects on an error status', async () => {
  const fetchMock = vi.fn(async () => new Response(JSON.stringify({ items: [s(1)] })))
  vi.stubGlobal('fetch', fetchMock)
  const signal = new AbortController().signal
  expect(await fetchSuggestions('a b&c', signal)).toEqual([s(1)])
  expect(fetchMock).toHaveBeenCalledWith('/api/releases/suggest?q=a+b%26c', { signal })
  vi.stubGlobal('fetch', async () => new Response('{}', { status: 429 }))
  await expect(fetchSuggestions('ab', signal)).rejects.toThrow('HTTP 429')
})

test('a failed suggestion fetch is not cached: the same query asks again', async () => {
  const responses = [new Response('{}', { status: 429 }), new Response(JSON.stringify({ items: [s(1)] }))]
  const fetchMock = vi.fn(async () => responses.shift() ?? new Response('{}', { status: 500 }))
  vi.stubGlobal('fetch', fetchMock)
  const onResult = vi.fn()
  const suggester = createSuggester({ fetcher: fetchSuggestions, onResult })
  suggester.input('code')
  await vi.runAllTimersAsync()
  expect(onResult).toHaveBeenLastCalledWith('code', [])
  suggester.input('code')
  await vi.runAllTimersAsync()
  expect(fetchMock).toHaveBeenCalledTimes(2)
  expect(onResult).toHaveBeenLastCalledWith('code', [s(1)])
})

test('onPending toggles true while a fetch is in flight and false on resolve or cancel', async () => {
  let resolveFetch: (v: ReturnType<typeof s>[]) => void = () => {}
  const pending: boolean[] = []
  const suggester = createSuggester({
    fetcher: () =>
      new Promise((resolve) => {
        resolveFetch = resolve
      }),
    onResult: vi.fn(),
    onPending: (p) => pending.push(p),
  })
  suggester.input('code')
  await vi.advanceTimersByTimeAsync(200)
  expect(pending).toEqual([true])
  resolveFetch([s(1)])
  await Promise.resolve()
  expect(pending).toEqual([true, false])

  suggester.input('next')
  await vi.advanceTimersByTimeAsync(200)
  expect(pending).toEqual([true, false, true])
  suggester.cancel()
  expect(pending).toEqual([true, false, true, false])
})
