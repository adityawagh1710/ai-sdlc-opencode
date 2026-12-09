import Link from 'next/link'
import type { ListResponse, TitleSummary } from '@/app/_preview/types'
import { EmptyState } from '@/components/catalog/States'
import {
  CardSkeleton,
  PlatformChip,
  PosterImage,
  ReleaseDate,
  seasonLabel,
  TitleCard,
} from '@/components/catalog/TitleCard'
import { StaggerItem, StaggerList } from '@/components/motion/Stagger'
import { browseHref, DEFAULT_STATE, type BrowseState } from '@/lib/catalog/params'

export const BROWSE_PAGE_SIZE = 24
// Posters in the first visible row (two columns on phones, up to four above the fold
// on wider grids) load eagerly; the LCP element is one of them.
const EAGER_POSTERS = 4
const GRID = 'grid grid-cols-2 gap-x-5 gap-y-8 sm:grid-cols-3 lg:grid-cols-4 xl:grid-cols-6'

interface BrowseViewProps {
  catalog: ListResponse
  state: BrowseState
  now: number
}

export function BrowseView({ catalog, state, now }: BrowseViewProps) {
  if (catalog.items.length === 0) {
    return (
      <EmptyState
        title="No titles match"
        message="Try fewer filters or a different search."
        action={{ href: '/browse', label: 'Clear filters' }}
      />
    )
  }
  const pages = Math.max(1, Math.ceil(catalog.total / catalog.page_size))
  return (
    <div className="grid gap-6">
      <p className="text-sm text-muted-foreground" aria-live="polite">
        {catalog.total} {catalog.total === 1 ? 'title' : 'titles'}
        {state.q ? ` for "${state.q}"` : ''}
      </p>
      {state.view === 'list' ? (
        <ul className="grid gap-3">
          {catalog.items.map((t, i) => (
            <li key={t.id}>
              <TitleListRow title={t} priority={i < EAGER_POSTERS} />
            </li>
          ))}
        </ul>
      ) : (
        <StaggerList className={GRID}>
          {catalog.items.map((t, i) => (
            <StaggerItem key={t.id} index={i}>
              <TitleCard title={t} now={now} priority={i < EAGER_POSTERS} />
            </StaggerItem>
          ))}
        </StaggerList>
      )}
      <Pagination state={state} page={catalog.page} pages={pages} />
    </div>
  )
}

function TitleListRow({ title, priority }: { title: TitleSummary; priority: boolean }) {
  return (
    <article className="grid grid-cols-[4rem_1fr] items-center gap-4 rounded-poster border border-border/60 p-3 hover:bg-muted">
      <PosterImage src={title.poster_url} sizes="64px" priority={priority} />
      <div className="grid gap-2">
        <h2 className="font-semibold">
          <Link
            href={`/title/${title.id}`}
            className="hover:underline focus-visible:outline-2 focus-visible:outline-ring"
          >
            {seasonLabel(title)}
          </Link>
        </h2>
        <ul className="flex flex-wrap gap-x-4 gap-y-2 text-sm">
          {title.releases.map((r) => (
            <li key={r.platform} className="flex items-center gap-2">
              <PlatformChip platform={r.platform} />
              <ReleaseDate release={r} />
            </li>
          ))}
        </ul>
      </div>
    </article>
  )
}

const pageLink =
  'rounded-full border border-border px-4 py-2 text-sm font-medium hover:bg-muted focus-visible:outline-2 focus-visible:outline-ring'

function Pagination({ state, page, pages }: { state: BrowseState; page: number; pages: number }) {
  if (pages <= 1) return null
  return (
    <nav aria-label="Pagination" className="flex items-center justify-center gap-4">
      {page > 1 && (
        <Link href={browseHref({ ...state, page: page - 1 })} className={pageLink} rel="prev">
          Previous
        </Link>
      )}
      <span className="text-sm text-muted-foreground" aria-current="page">
        Page {page} of {pages}
      </span>
      {page < pages && (
        <Link href={browseHref({ ...state, page: page + 1 })} className={pageLink} rel="next">
          Next
        </Link>
      )}
    </nav>
  )
}

export function BrowseSkeleton({ view = DEFAULT_STATE.view }: { view?: BrowseState['view'] }) {
  return (
    <div aria-hidden="true" className={view === 'list' ? 'grid gap-3' : GRID}>
      {Array.from({ length: 12 }, (_, i) => (
        <CardSkeleton key={i} />
      ))}
    </div>
  )
}
