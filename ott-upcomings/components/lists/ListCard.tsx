import { Film } from 'lucide-react'
import Image from 'next/image'
import Link from 'next/link'
import { formatRelease, type Precision } from '@/app/_preview/types'
import type { ListInfo } from '@/lib/watchlist/types'

const POSTER_OFFSETS = ['z-30', 'z-20 -ml-10', 'z-10 -ml-10']

/** Up to 3 overlapping thumbnails of the list's soonest titles, or a placeholder when it has none. */
function Collage({ preview }: { preview: readonly string[] }) {
  if (preview.length === 0)
    return (
      <div aria-hidden="true" className="grid h-30 w-20 place-items-center rounded-md bg-muted text-muted-foreground">
        <Film className="size-6" />
      </div>
    )
  return (
    <div aria-hidden="true" className="flex">
      {preview.slice(0, 3).map((src, i) => (
        <div
          key={src}
          className={`relative h-30 w-20 shrink-0 overflow-hidden rounded-md bg-muted shadow-poster ring-2 ring-background ${POSTER_OFFSETS[i]}`}
        >
          <Image alt="" src={src} fill sizes="80px" loading="lazy" className="object-cover" />
        </div>
      ))}
    </div>
  )
}

/** A list on /lists: posters, name, "Default" badge, title count and next release, linking to the list. */
export function ListCard({ list }: { list: ListInfo }) {
  const next = list.next_release
  return (
    <Link
      href={`/lists/${list.id}`}
      className="flex items-center gap-4 rounded-lg border border-border p-4 hover:bg-muted focus-visible:outline-2 focus-visible:outline-ring"
    >
      <Collage preview={list.preview ?? []} />
      <div className="grid min-w-0 gap-1">
        <span className="flex min-w-0 items-center gap-2">
          <span className="truncate font-semibold">{list.name}</span>
          {list.is_default && (
            <span className="shrink-0 rounded-full border border-border px-2 py-0.5 text-xs text-muted-foreground">
              Default
            </span>
          )}
        </span>
        <span className="text-sm text-muted-foreground">
          {list.item_count} {list.item_count === 1 ? 'title' : 'titles'}
        </span>
        {next && (
          <span className="truncate text-sm">
            Next: <span className="font-medium">{next.name}</span> ·{' '}
            {formatRelease({
              platform: '',
              source: '',
              status: 'upcoming',
              release_date: next.date,
              date_precision: next.date_precision as Precision,
            })}
          </span>
        )}
      </div>
    </Link>
  )
}
