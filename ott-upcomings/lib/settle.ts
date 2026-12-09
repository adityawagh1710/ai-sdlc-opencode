export type Settled<T> = { ready: true; value: T } | { ready: false }

/**
 * Waits up to `ms` for `promise`. A page renders the value inline when it is
 * ready, which keeps the first screen in the initial HTML: React holds every
 * streamed Suspense reveal for ~300 ms after the shell paints, a delay that
 * lands directly on LCP. When the data is slow (or fails), the caller streams
 * the same promise behind a skeleton instead, so a rejection is not consumed
 * here but surfaces from that branch to the error boundary as before.
 */
export async function settleWithin<T>(promise: Promise<T>, ms: number): Promise<Settled<T>> {
  let timer: ReturnType<typeof setTimeout> | undefined
  const deadline = new Promise<Settled<T>>((resolve) => {
    timer = setTimeout(() => resolve({ ready: false }), ms)
  })
  const settled = promise.then(
    (value): Settled<T> => ({ ready: true, value }),
    (): Settled<T> => ({ ready: false }),
  )
  try {
    return await Promise.race([settled, deadline])
  } finally {
    clearTimeout(timer)
  }
}

/**
 * How long a page waits for its catalog read before streaming a skeleton. Local
 * reads take a few ms; this trades at most 100 ms of TTFB on a slow read for the
 * ~300 ms reveal delay on every fast one.
 */
export const INLINE_CONTENT_DEADLINE_MS = 100
