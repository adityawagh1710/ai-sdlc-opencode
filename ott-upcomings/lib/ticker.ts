// One shared 1-second clock for every countdown on the page. It runs only while
// something is subscribed and the tab is visible, and notifies on the next
// animation frame so updates batch with paint.

export const TICK_MS = 1000

type Listener = () => void

const listeners = new Set<Listener>()
let timer: ReturnType<typeof setInterval> | null = null
let now = Date.now()

function isHidden(): boolean {
  return typeof document !== 'undefined' && document.visibilityState === 'hidden'
}

function notify() {
  now = Date.now()
  for (const l of listeners) l()
}

function tick() {
  if (typeof requestAnimationFrame === 'function') requestAnimationFrame(notify)
  else notify()
}

function start() {
  if (timer === null && listeners.size > 0 && !isHidden()) timer = setInterval(tick, TICK_MS)
}

function stop() {
  if (timer !== null) clearInterval(timer)
  timer = null
}

function onVisibility() {
  if (isHidden()) {
    stop()
    return
  }
  notify()
  start()
}

export function subscribe(listener: Listener): () => void {
  if (listeners.size === 0 && typeof document !== 'undefined') {
    document.addEventListener('visibilitychange', onVisibility)
  }
  listeners.add(listener)
  now = Date.now()
  start()
  return () => {
    listeners.delete(listener)
    if (listeners.size > 0) return
    stop()
    if (typeof document !== 'undefined') document.removeEventListener('visibilitychange', onVisibility)
  }
}

export function getNow(): number {
  return now
}

export function isRunning(): boolean {
  return timer !== null
}
