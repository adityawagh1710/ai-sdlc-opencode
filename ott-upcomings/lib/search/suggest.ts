export interface Suggestion {
  id: number
  name: string
  season: number | null
  type: string
}

export const SUGGEST_DELAY_MS = 200
export const SUGGEST_MIN_CHARS = 2
export const SUGGEST_MAX = 8
const CACHE_SIZE = 20

export class Lru<V> {
  private readonly map = new Map<string, V>()
  constructor(private readonly max: number) {}

  get(key: string): V | undefined {
    const v = this.map.get(key)
    if (v === undefined) return undefined
    this.map.delete(key)
    this.map.set(key, v)
    return v
  }

  set(key: string, value: V): void {
    this.map.delete(key)
    this.map.set(key, value)
    if (this.map.size > this.max) this.map.delete(this.map.keys().next().value as string)
  }

  get size(): number {
    return this.map.size
  }
}

// parseSuggestions keeps only well-formed items from an untrusted response.
export function parseSuggestions(body: unknown): Suggestion[] {
  const items = (body as { items?: unknown } | null)?.items
  if (!Array.isArray(items)) return []
  return items
    .filter(
      (x): x is Suggestion =>
        typeof x === 'object' &&
        x !== null &&
        Number.isSafeInteger((x as Suggestion).id) &&
        typeof (x as Suggestion).name === 'string' &&
        ((x as Suggestion).season === null || Number.isSafeInteger((x as Suggestion).season)) &&
        typeof (x as Suggestion).type === 'string',
    )
    .slice(0, SUGGEST_MAX)
    .map(({ id, name, season, type }) => ({ id, name, season, type }))
}

/** Fetches suggestions for q; a non-OK response rejects, so the suggester shows none and caches nothing. */
export async function fetchSuggestions(q: string, signal: AbortSignal): Promise<Suggestion[]> {
  const res = await fetch(`/api/releases/suggest?${new URLSearchParams({ q })}`, { signal })
  if (!res.ok) throw new Error(`suggest: HTTP ${res.status}`)
  return parseSuggestions(await res.json())
}

export function normalizeQuery(raw: string): string | null {
  const q = raw.trim()
  const n = [...q].length
  return n >= SUGGEST_MIN_CHARS && n <= 80 ? q : null
}

interface SuggesterOptions {
  fetcher: (q: string, signal: AbortSignal) => Promise<Suggestion[]>
  onResult: (q: string, items: Suggestion[]) => void
  onPending?: (pending: boolean) => void
  delayMs?: number
}

export interface Suggester {
  input(raw: string): void
  cancel(): void
}

// createSuggester debounces typing, aborts any in-flight request when a newer
// one starts, serves repeats from a small LRU and reports only the latest
// query's result.
export function createSuggester({
  fetcher,
  onResult,
  onPending,
  delayMs = SUGGEST_DELAY_MS,
}: SuggesterOptions): Suggester {
  const cache = new Lru<Suggestion[]>(CACHE_SIZE)
  let timer: ReturnType<typeof setTimeout> | null = null
  let inflight: AbortController | null = null

  function cancel() {
    if (timer !== null) clearTimeout(timer)
    timer = null
    if (inflight !== null) {
      inflight.abort()
      inflight = null
      onPending?.(false)
    }
  }

  async function run(q: string) {
    const controller = new AbortController()
    inflight = controller
    onPending?.(true)
    try {
      const items = await fetcher(q, controller.signal)
      cache.set(q, items)
      if (!controller.signal.aborted) onResult(q, items)
    } catch {
      if (!controller.signal.aborted) onResult(q, [])
    } finally {
      if (inflight === controller) {
        inflight = null
        onPending?.(false)
      }
    }
  }

  return {
    input(raw) {
      cancel()
      const q = normalizeQuery(raw)
      if (q === null) return onResult(raw.trim(), [])
      const hit = cache.get(q)
      if (hit) return onResult(q, hit)
      timer = setTimeout(() => {
        timer = null
        void run(q)
      }, delayMs)
    },
    cancel,
  }
}
