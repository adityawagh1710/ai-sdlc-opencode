// A token bucket for one key, mirroring internal/httpx/ratelimit.go: the burst
// refills at perMinute tokens a minute, and a refused call learns its wait.

export interface BucketConfig {
  readonly perMinute: number
  readonly burst: number
}

export interface BucketState {
  readonly tokens: number
  readonly last: number
}

export interface TakeResult {
  readonly allowed: boolean
  readonly retryAfterMs: number
  readonly state: BucketState
}

/** Takes one token at nowMs, returning the new state; the given state is never changed. */
export function take(state: BucketState, nowMs: number, cfg: BucketConfig): TakeResult {
  const ratePerMs = cfg.perMinute / 60_000
  const elapsed = Math.max(0, nowMs - state.last)
  const tokens = Math.min(cfg.burst, state.tokens + elapsed * ratePerMs)
  const last = Math.max(state.last, nowMs)
  if (tokens >= 1) return { allowed: true, retryAfterMs: 0, state: { tokens: tokens - 1, last } }
  return { allowed: false, retryAfterMs: Math.ceil((1 - tokens) / ratePerMs), state: { tokens, last } }
}

export interface TokenBucket {
  take(): { allowed: boolean; retryAfterSeconds: number }
}

/** A bucket that starts full and keeps its state between calls, for one process. */
export function createTokenBucket(cfg: BucketConfig, now: () => number = Date.now): TokenBucket {
  let state: BucketState = { tokens: cfg.burst, last: now() }
  return {
    take() {
      const result = take(state, now(), cfg)
      state = result.state
      return { allowed: result.allowed, retryAfterSeconds: Math.ceil(result.retryAfterMs / 1000) }
    },
  }
}
