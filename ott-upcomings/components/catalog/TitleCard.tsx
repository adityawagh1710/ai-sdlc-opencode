import Image from 'next/image'
import Link from 'next/link'
import type { ReactNode } from 'react'
import { formatRelease, platformInfo, PLATFORMS, type Release, type TitleSummary } from '../../app/_preview/types'
import { earliestUpcoming } from '../../lib/catalog/group'
import { Skeleton } from '../ui/skeleton'
import { WatchlistToggle } from '../watchlist/WatchlistToggle'
import { Countdown } from './Countdown'

const neutralBlur =
  'data:image/svg+xml;base64,PHN2ZyB4bWxucz0iaHR0cDovL3d3dy53My5vcmcvMjAwMC9zdmciPjxyZWN0IHdpZHRoPSIxMDAlIiBoZWlnaHQ9IjEwMCUiIGZpbGw9IiMyMDI1MjkiLz48L3N2Zz4='

const CARD_SIZES = '(max-width: 640px) 45vw, (max-width: 1024px) 30vw, 240px'

interface PosterImageProps {
  src: string | null
  priority?: boolean
  sizes?: string
}

export function PosterImage({ src, priority = false, sizes = CARD_SIZES }: PosterImageProps) {
  return (
    <div className="relative aspect-[2/3] overflow-hidden rounded-poster bg-muted shadow-poster">
      <Image
        alt=""
        fill
        src={src ?? '/poster-fallback.svg'}
        unoptimized={!src}
        sizes={sizes}
        className="object-cover"
        placeholder="blur"
        blurDataURL={neutralBlur}
        priority={priority}
        fetchPriority={priority ? 'high' : undefined}
      />
    </div>
  )
}

export function ReleaseDate({ release }: { release: Release }) {
  const label = formatRelease(release)
  return release.release_date ? <time dateTime={release.release_date}>{label}</time> : <span>{label}</span>
}

export function PlatformChip({ platform }: { platform: string }) {
  const slug = PLATFORMS.some((p) => p.slug === platform) ? platform : 'others'
  return (
    <span
      className="rounded-full px-2 py-1 text-xs font-semibold text-zinc-950"
      style={{ backgroundColor: `var(--color-platform-${slug})` }}
    >
      {platformInfo(platform).label}
    </span>
  )
}

export function seasonLabel(title: Pick<TitleSummary, 'name' | 'season'>): string {
  return title.season ? `${title.name} · Season ${title.season}` : title.name
}

interface TitleCardProps {
  title: TitleSummary
  /** Server time; when given, the card counts down to its next exact release. */
  now?: number
  headingLevel?: 'h2' | 'h3'
  /** Load the poster eagerly at high priority; for cards in the first visible row. */
  priority?: boolean
  /** Extra controls on the poster's top-left corner, set apart from the watchlist controls; list pages only. */
  actions?: ReactNode
}

export function TitleCard({ title, now, headingLevel: Heading = 'h2', priority = false, actions }: TitleCardProps) {
  const next = now === undefined ? null : earliestUpcoming(title.releases, now)
  return (
    <article className="relative grid content-start gap-2">
      <Link
        href={`/title/${title.id}`}
        className="group grid gap-3 rounded-poster focus-visible:outline-2 focus-visible:outline-offset-4 focus-visible:outline-ring"
      >
        <PosterImage src={title.poster_url} priority={priority} />
        <Heading className="text-base font-semibold leading-tight group-hover:text-signal-ink">
          {seasonLabel(title)}
        </Heading>
      </Link>
      <WatchlistToggle titleId={title.id} titleName={seasonLabel(title)} className="absolute top-2 right-2" />
      {actions && <div className="absolute top-2 left-2 flex gap-2">{actions}</div>}
      <ul className="grid gap-2">
        {title.releases.map((release) => (
          <li className="flex flex-wrap items-center gap-2 text-sm" key={release.platform}>
            <PlatformChip platform={release.platform} />
            <ReleaseDate release={release} />
          </li>
        ))}
      </ul>
      {next !== null && now !== undefined && <Countdown target={new Date(next).toISOString()} serverNow={now} />}
    </article>
  )
}

export function CardSkeleton({ hero = false }: { hero?: boolean }) {
  return (
    <div aria-hidden="true" className="grid gap-3">
      <Skeleton
        className={hero ? 'aspect-video motion-reduce:animate-none' : 'aspect-[2/3] motion-reduce:animate-none'}
      />
      <Skeleton className="h-5 w-3/4 motion-reduce:animate-none" />
    </div>
  )
}
