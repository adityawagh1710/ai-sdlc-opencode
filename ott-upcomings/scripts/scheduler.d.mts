export interface Job {
  name: string
  path: string
  tokenEnv: string
}

export interface LogEntry {
  level: 'info' | 'warn' | 'error'
  job: string
  status?: number
  error?: string
  outcome: string
  attempt: number
  duration_ms: number
}

export interface SchedulerOptions {
  baseUrl: string
  env: Record<string, string | undefined>
  fetchFn?: (url: string, init: RequestInit) => Promise<Response>
  now?: () => Date
  sleep: (ms: number) => Promise<void>
  log: (entry: LogEntry) => void
}

export interface Scheduler {
  call(job: string, path: string, tokenEnv: string, body?: unknown): Promise<{ status: number; body: unknown }>
  tick(isStartup?: boolean): Promise<void>
  run(shouldStop?: () => boolean, tickMs?: number): Promise<void>
}

export const FULL_SYNC_IST_HOUR: number
export const RETRY_DELAYS_MS: number[]
export const JOBS: Job[]
export function istHour(date: Date): number
export function msUntilNextHour(date: Date): number
export function syncMode(date: Date, isStartup: boolean): 'full' | 'if_stale'
export function createScheduler(options: SchedulerOptions): Scheduler
