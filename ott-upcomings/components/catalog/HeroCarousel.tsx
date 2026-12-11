'use client'

import { ChevronLeft, ChevronRight, Pause, Play } from 'lucide-react'
import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useRef,
  useState,
  useSyncExternalStore,
  type CSSProperties,
  type FocusEvent,
  type ReactNode,
} from 'react'

export const ADVANCE_MS = 2000
const VISIBLE_RATIO = 0.6
const CONTROL =
  'grid size-10 place-items-center rounded-full border border-border bg-background/85 text-foreground hover:border-primary focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring'

const REDUCED_MOTION = '(prefers-reduced-motion: reduce)'

// subscribeReducedMotion reports changes to the reduced-motion preference.
function subscribeReducedMotion(onChange: () => void) {
  const query = window.matchMedia(REDUCED_MOTION)
  query.addEventListener('change', onChange)
  return () => query.removeEventListener('change', onChange)
}

// subscribeVisibility reports the page being hidden or shown.
function subscribeVisibility(onChange: () => void) {
  document.addEventListener('visibilitychange', onChange)
  return () => document.removeEventListener('visibilitychange', onChange)
}

const MovedContext = createContext(true)

export type Segment = 'done' | 'current' | 'next'
type Rotation = 'running' | 'paused' | 'stopped'

// segmentState places a slide's progress segment relative to the current slide.
export function segmentState(index: number, active: number): Segment {
  if (index < active) return 'done'
  return index === active ? 'current' : 'next'
}

interface DeferUntilMovedProps {
  defer: boolean
  fallback?: ReactNode
  children: ReactNode
}

// DeferUntilMoved shows its fallback inside a carousel that has not moved yet, so later slides
// request no images on first load; outside a carousel, or once it moves, it shows its children.
export function DeferUntilMoved({ defer, fallback = null, children }: DeferUntilMovedProps) {
  const moved = useContext(MovedContext)
  return defer && !moved ? fallback : children
}

// HeroCarousel turns server-rendered slides into a WAI-ARIA carousel: previous, next and
// slide buttons, swiping, and a 2 s rotation that pauses on hover, focus and hidden pages
// and stops after any interaction (or from the start under reduced motion) until play.
// data-rotation and data-cycle drive the CSS fill and zoom; the cycle flips on resume (D3).
export function HeroCarousel({ labels, children }: { labels: readonly string[]; children: ReactNode }) {
  const track = useRef<HTMLDivElement>(null)
  const [active, setActive] = useState(0)
  const [userStopped, setStopped] = useState<boolean | null>(null)
  const [hovered, setHovered] = useState(false)
  const [focused, setFocused] = useState(false)
  const [moved, setMoved] = useState(false)
  const reduced = useSyncExternalStore(
    subscribeReducedMotion,
    () => window.matchMedia(REDUCED_MOTION).matches,
    () => false,
  )
  const hidden = useSyncExternalStore(
    subscribeVisibility,
    () => document.visibilityState === 'hidden',
    () => false,
  )
  const stopped = userStopped ?? reduced
  const count = labels.length
  const rotating = !stopped && !hovered && !focused && !hidden
  const rotation: Rotation = stopped ? 'stopped' : rotating ? 'running' : 'paused'
  const [lastRotation, setLastRotation] = useState(rotation)
  const [cycle, setCycle] = useState<'a' | 'b'>('a')
  if (rotation !== lastRotation) {
    setLastRotation(rotation)
    if (rotation === 'running') setCycle(cycle === 'a' ? 'b' : 'a')
  }

  const show = useCallback(
    (index: number) => {
      const next = (index + count) % count
      setMoved(true)
      setActive(next)
      const el = track.current
      el?.scrollTo({ left: next * el.clientWidth, behavior: reduced ? 'auto' : 'smooth' })
    },
    [count, reduced],
  )
  const interrupt = () => {
    setStopped(true)
    setMoved(true)
  }
  const stopAndShow = (index: number) => {
    setStopped(true)
    show(index)
  }

  useEffect(() => {
    const slides = Array.from(track.current?.children ?? [])
    const observer = new IntersectionObserver(
      (entries) => {
        for (const e of entries) {
          if (!e.isIntersecting || e.intersectionRatio < VISIBLE_RATIO) continue
          const index = slides.indexOf(e.target)
          if (index > 0) setMoved(true)
          setActive(index)
        }
      },
      { root: track.current, threshold: VISIBLE_RATIO },
    )
    slides.forEach((s) => observer.observe(s))
    return () => observer.disconnect()
  }, [])

  useEffect(() => {
    Array.from(track.current?.children ?? []).forEach((s, i) => s.toggleAttribute('inert', i !== active))
  }, [active])

  useEffect(() => {
    if (!rotating) return
    const timer = setTimeout(() => show(active + 1), ADVANCE_MS)
    return () => clearTimeout(timer)
  }, [rotating, active, show])

  const onBlur = (e: FocusEvent<HTMLDivElement>) => {
    if (!e.currentTarget.contains(e.relatedTarget as Node | null)) setFocused(false)
  }

  return (
    <div
      className="grid gap-3"
      data-rotation={rotation}
      data-cycle={cycle}
      style={{ '--hero-advance': `${ADVANCE_MS}ms` } as CSSProperties}
      onPointerEnter={(e) => e.pointerType === 'mouse' && setHovered(true)}
      onPointerLeave={(e) => e.pointerType === 'mouse' && setHovered(false)}
      onFocus={() => setFocused(true)}
      onBlur={onBlur}
    >
      <div
        ref={track}
        aria-live={rotating ? 'off' : 'polite'}
        className="flex snap-x snap-mandatory overflow-x-auto overscroll-x-contain [scrollbar-width:none] [&::-webkit-scrollbar]:hidden"
        onPointerDown={interrupt}
        onWheel={interrupt}
        onTouchStart={interrupt}
      >
        <MovedContext.Provider value={moved}>{children}</MovedContext.Provider>
      </div>
      <div className="flex items-center justify-end gap-2">
        <button
          type="button"
          className={CONTROL}
          aria-label={stopped ? 'Play slideshow' : 'Pause slideshow'}
          onClick={() => setStopped(!stopped)}
        >
          {stopped ? <Play aria-hidden="true" className="size-4" /> : <Pause aria-hidden="true" className="size-4" />}
        </button>
        <button type="button" className={CONTROL} aria-label="Previous slide" onClick={() => stopAndShow(active - 1)}>
          <ChevronLeft aria-hidden="true" className="size-4" />
        </button>
        <ul className="flex items-center" aria-label="Slides">
          {labels.map((label, i) => (
            <li key={label + i}>
              <button
                type="button"
                aria-label={`Show slide ${i + 1}: ${label}`}
                aria-current={i === active ? 'true' : undefined}
                onClick={() => stopAndShow(i)}
                className="group grid h-10 w-7 place-items-center px-0.5 focus-visible:outline-2 focus-visible:outline-ring"
              >
                <span
                  data-segment={segmentState(i, active)}
                  className="block h-1.5 w-full overflow-hidden rounded-full ring-1 ring-muted-foreground/70 ring-inset group-hover:ring-foreground"
                >
                  <span className="hero-segment-fill block h-full w-full bg-signal-ink" />
                </span>
              </button>
            </li>
          ))}
        </ul>
        <button type="button" className={CONTROL} aria-label="Next slide" onClick={() => stopAndShow(active + 1)}>
          <ChevronRight aria-hidden="true" className="size-4" />
        </button>
      </div>
    </div>
  )
}
