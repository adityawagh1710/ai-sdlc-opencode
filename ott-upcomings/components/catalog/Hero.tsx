import Link from 'next/link'
import type { TitleSummary } from '@/app/_preview/types'
import { earliestUpcoming } from '@/lib/catalog/group'
import { WatchlistToggle } from '../watchlist/WatchlistToggle'
import { Countdown } from './Countdown'
import { PlatformChip, PosterImage, ReleaseDate, seasonLabel } from './TitleCard'

const HERO_SIZES = '(max-width: 640px) 60vw, 320px'

// Hero spotlights the most anticipated title of the week. Its poster is the
// page's LCP element, so it loads with high priority and never animates in.
export function Hero({ title, now }: { title: TitleSummary; now: number }) {
  const next = earliestUpcoming(title.releases, now)
  return (
    <section
      aria-labelledby="hero-title"
      className="relative overflow-hidden rounded-[1.5rem] border border-border/60 bg-muted"
    >
      <div
        aria-hidden="true"
        className="absolute inset-0 bg-[radial-gradient(ellipse_at_top_right,var(--color-primary)_0%,transparent_55%)] opacity-20"
      />
      <div className="relative grid items-end gap-6 p-6 sm:grid-cols-[minmax(0,240px)_1fr] sm:p-10">
        <div className="w-40 sm:w-full">
          <PosterImage src={title.poster_url} priority sizes={HERO_SIZES} />
        </div>
        <div className="grid gap-4">
          <p className="text-xs font-bold uppercase tracking-[0.2em] text-signal-ink">Most anticipated this week</p>
          <h2 id="hero-title" className="text-4xl font-black leading-none tracking-tight sm:text-6xl">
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
    </section>
  )
}
