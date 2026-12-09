import { Play } from 'lucide-react'
import Image from 'next/image'
import type { ReactNode } from 'react'
import type { Release, TitleDetail } from '@/app/_preview/types'
import { genreLabel, languageLabel } from '@/lib/catalog/labels'
import { WatchlistButton } from '../watchlist/WatchlistButton'
import { Countdown } from './Countdown'
import { ExternalLink } from './ExternalLink'
import { SourceLabel } from './SourceLabel'
import { PlatformChip, PosterImage, ReleaseDate, seasonLabel } from './TitleCard'

const STATUS_NOTE: Partial<Record<Release['status'], string>> = {
  released: 'Out now',
  stale: 'No longer listed by any source',
}

// showsCountdown is true only for an exact date that is still ahead.
export function showsCountdown(r: Release, now: number): boolean {
  return r.date_precision === 'day' && r.status === 'upcoming' && !!r.release_date && Date.parse(r.release_date) > now
}

interface TitleDetailViewProps {
  title: TitleDetail
  now: number
  /** Per-user controls (the reminder picker), streamed in after the catalog content. */
  reminders?: ReactNode
}

export function TitleDetailView({ title, now, reminders }: TitleDetailViewProps) {
  const facts = [
    title.type === 'movie' ? 'Movie' : 'Series',
    ...title.languages.map(languageLabel),
    ...title.genres.map(genreLabel),
  ]
  return (
    <article className="grid gap-10">
      <header className="relative isolate overflow-hidden rounded-[1.5rem] border border-border/60 bg-muted">
        {title.backdrop_url && (
          <Image
            src={title.backdrop_url}
            alt=""
            fill
            priority
            sizes="100vw"
            className="-z-10 object-cover opacity-40"
          />
        )}
        <div className="absolute inset-0 -z-10 bg-gradient-to-t from-background via-background/80 to-background/30" />
        <div className="grid items-end gap-6 p-6 sm:grid-cols-[minmax(0,220px)_1fr] sm:p-10">
          <div className="w-36 sm:w-full">
            <PosterImage src={title.poster_url} priority={!title.backdrop_url} sizes="(max-width: 640px) 40vw, 220px" />
          </div>
          <div className="grid gap-4">
            <h1 className="text-4xl font-black leading-none tracking-tight sm:text-6xl">{seasonLabel(title)}</h1>
            <ul aria-label="About" className="flex flex-wrap gap-2 text-sm">
              {facts.map((f) => (
                <li key={f} className="rounded-full border border-border px-3 py-1">
                  {f}
                </li>
              ))}
            </ul>
            <ExternalLink
              href={title.trailer_url}
              kind="trailer"
              className="inline-flex w-fit items-center gap-2 rounded-full bg-primary px-5 py-2 font-semibold text-primary-foreground hover:opacity-90 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
            >
              <Play aria-hidden="true" className="size-4" />
              Watch trailer
              <span className="sr-only">(opens in a new tab)</span>
            </ExternalLink>
            <WatchlistButton
              titleId={title.id}
              titleName={seasonLabel(title)}
              preferredPlatform={title.releases.length === 1 ? title.releases[0]?.platform : undefined}
              variant="full"
              className="w-fit"
            />
          </div>
        </div>
      </header>

      <div className="grid gap-10 lg:grid-cols-[2fr_1fr]">
        <section aria-labelledby="where-when" className="grid content-start gap-4">
          <h2 id="where-when" className="text-2xl font-bold tracking-tight">
            Where and when
          </h2>
          <ul className="grid gap-3">
            {title.releases.map((r) => (
              <li key={r.platform} className="grid gap-2 rounded-poster border border-border/60 p-4">
                <div className="flex flex-wrap items-center gap-3">
                  <PlatformChip platform={r.platform} />
                  <span className="font-semibold">
                    <ReleaseDate release={r} />
                  </span>
                  {showsCountdown(r, now) && r.release_date && (
                    <Countdown target={r.release_date} serverNow={now} detailed />
                  )}
                  {STATUS_NOTE[r.status] && (
                    <span className="text-sm text-muted-foreground">{STATUS_NOTE[r.status]}</span>
                  )}
                </div>
                <SourceLabel release={r} />
              </li>
            ))}
          </ul>
          {reminders}
        </section>
        <aside className="grid content-start gap-6">
          {title.synopsis && (
            <section aria-labelledby="synopsis" className="grid gap-2">
              <h2 id="synopsis" className="text-lg font-bold">
                Synopsis
              </h2>
              <p className="leading-relaxed text-muted-foreground">{title.synopsis}</p>
            </section>
          )}
          {title.cast.length > 0 && (
            <section aria-labelledby="cast" className="grid gap-2">
              <h2 id="cast" className="text-lg font-bold">
                Cast
              </h2>
              <ul className="flex flex-wrap gap-2 text-sm">
                {title.cast.map((c) => (
                  <li key={c} className="rounded-full bg-muted px-3 py-1">
                    {c}
                  </li>
                ))}
              </ul>
            </section>
          )}
        </aside>
      </div>
    </article>
  )
}
