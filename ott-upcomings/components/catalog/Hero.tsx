import Link from 'next/link'
import type { TitleSummary } from '@/app/_preview/types'
import { earliestUpcoming } from '@/lib/catalog/group'
import { WatchlistToggle } from '../watchlist/WatchlistToggle'
import { Countdown } from './Countdown'
import { HeroBackdrop } from './HeroBackdrop'
import { DeferUntilMoved, HeroCarousel } from './HeroCarousel'
import { PlatformChip, PosterImage, ReleaseDate, seasonLabel } from './TitleCard'
import { Skeleton } from '../ui/skeleton'

const HERO_SIZES = '(max-width: 640px) 60vw, 320px'
const LABEL = 'Most anticipated this week'
const SLIDE_GRID = 'grid h-full items-end gap-6 p-6 sm:grid-cols-[minmax(0,240px)_1fr] sm:p-10'
const POSTER_PLACEHOLDER = 'aspect-[2/3] rounded-poster bg-background/40 shadow-poster'
const PANEL = 'relative isolate overflow-hidden rounded-[1.5rem] border border-border/60 bg-muted'

// Hero spotlights this week's most anticipated titles: one banner, or a carousel of slides.
// Only the first slide's image is the page's priority (LCP) image; later slides load lazily.
export function Hero({ titles, now }: { titles: readonly TitleSummary[]; now: number }) {
  if (titles.length === 0) return null
  const slides = titles.map((t, i) => <HeroSlide key={t.id} title={t} now={now} index={i} count={titles.length} />)
  if (titles.length === 1) return <section aria-label={LABEL}>{slides}</section>
  return (
    <section aria-label={LABEL} aria-roledescription="carousel">
      <HeroCarousel labels={titles.map(seasonLabel)}>{slides}</HeroCarousel>
    </section>
  )
}

interface HeroSlideProps {
  title: TitleSummary
  now: number
  index: number
  count: number
}

// HeroSlide is one full-width banner; in a carousel it is a labelled "slide N of M" group whose
// images, after the first slide's, wait for the carousel to move (a poster-sized panel holds the place).
function HeroSlide({ title, now, index, count }: HeroSlideProps) {
  const next = earliestUpcoming(title.releases, now)
  const first = index === 0
  const slide =
    count > 1 ? { role: 'group', 'aria-roledescription': 'slide', 'aria-label': `${index + 1} of ${count}` } : {}
  return (
    <div {...slide} className={`${PANEL} w-full shrink-0 basis-full snap-start`}>
      <DeferUntilMoved defer={!first}>
        <HeroBackdrop src={title.backdrop_url} priority={first} zoom={count > 1} />
      </DeferUntilMoved>
      <div className={SLIDE_GRID}>
        <div className="w-40 sm:w-full">
          <DeferUntilMoved defer={!first} fallback={<div className={POSTER_PLACEHOLDER} />}>
            <PosterImage src={title.poster_url} priority={first && !title.backdrop_url} sizes={HERO_SIZES} />
          </DeferUntilMoved>
        </div>
        <div className="grid gap-4">
          <p className="text-xs font-bold uppercase tracking-[0.2em] text-signal-ink">{LABEL}</p>
          <h2 className="line-clamp-2 text-4xl font-black leading-none tracking-tight sm:text-6xl">
            <Link
              href={`/title/${title.id}`}
              className="hover:underline focus-visible:outline-2 focus-visible:outline-ring"
            >
              {seasonLabel(title)}
            </Link>
          </h2>
          <ul className="flex flex-wrap gap-3" aria-label="Releases">
            {title.releases.map((r) => (
              <li key={r.platform} className="flex items-center gap-2 text-sm">
                <PlatformChip platform={r.platform} />
                <ReleaseDate release={r} />
              </li>
            ))}
          </ul>
          {next !== null && (
            <p className="text-2xl font-semibold">
              <Countdown target={new Date(next).toISOString()} serverNow={now} detailed />
            </p>
          )}
          <WatchlistToggle titleId={title.id} titleName={seasonLabel(title)} variant="full" className="w-fit" />
        </div>
      </div>
    </div>
  )
}

// HeroSkeleton holds the hero's place while the catalog streams in: a slide-shaped panel
// and the carousel's control row, so the rows below do not move when the hero arrives.
export function HeroSkeleton() {
  return (
    <div aria-hidden="true" className="grid gap-3">
      <div className={PANEL}>
        <div className={SLIDE_GRID}>
          <Skeleton className="aspect-[2/3] w-40 motion-reduce:animate-none sm:w-full" />
          <div className="grid gap-4">
            <Skeleton className="h-3 w-48 motion-reduce:animate-none" />
            <Skeleton className="h-12 w-3/4 motion-reduce:animate-none sm:h-16" />
            <Skeleton className="h-6 w-56 motion-reduce:animate-none" />
            <Skeleton className="h-10 w-44 rounded-full motion-reduce:animate-none" />
          </div>
        </div>
      </div>
      <div data-skeleton="hero-controls" className="h-10" />
    </div>
  )
}
