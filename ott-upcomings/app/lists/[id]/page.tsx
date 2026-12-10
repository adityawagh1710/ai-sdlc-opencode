import type { Metadata } from 'next'
import Link from 'next/link'
import { notFound, redirect } from 'next/navigation'
import { TitleCard, seasonLabel } from '@/components/catalog/TitleCard'
import { ListHeader } from '@/components/lists/ListHeader'
import { ListSummary, RemovableItem, RemovableSection, RemovalsProvider } from '@/components/lists/ListRemovals'
import { RemoveTitleButton } from '@/components/lists/RemoveTitleButton'
import { NotFoundError } from '@/lib/auth/server'
import { signInHref } from '@/lib/return-path'
import { groupEntries } from '@/lib/watchlist/group'
import { listData } from '@/lib/watchlist/server'
import type { ListInfo, WatchlistEntry } from '@/lib/watchlist/types'

export const metadata: Metadata = { title: 'List', robots: { index: false } }

/** Reads the list, or null when signed out; a missing or foreign list renders not found. */
async function load(id: number) {
  try {
    const data = await listData(id)
    return data && { ...data, now: Date.now() }
  } catch (error) {
    if (error instanceof NotFoundError) notFound()
    throw error
  }
}

interface GroupProps {
  heading: string
  entries: WatchlistEntry[]
  list: ListInfo
  now: number
}

/** One titled group of cards, each with its remove control. */
function TitleGroup({ heading, entries, list, now }: GroupProps) {
  if (entries.length === 0) return null
  return (
    <RemovableSection ids={entries.map((e) => e.title_id)}>
      <section className="grid gap-4" aria-label={heading}>
        <h2 className="text-lg font-semibold">{heading}</h2>
        <ul className="grid grid-cols-2 items-start gap-4 sm:grid-cols-3 lg:grid-cols-5">
          {entries.map(
            (e) =>
              e.title && (
                <RemovableItem key={e.title_id} titleId={e.title_id}>
                  <TitleCard
                    title={e.title}
                    now={now}
                    headingLevel="h3"
                    actions={
                      <RemoveTitleButton titleId={e.title_id} titleName={seasonLabel(e.title)} listName={list.name} />
                    }
                  />
                </RemovableItem>
              ),
          )}
        </ul>
      </section>
    </RemovableSection>
  )
}

/** One of the user's lists: coming and released titles, with rename, delete and remove with undo. */
export default async function ListPage({ params }: PageProps<'/lists/[id]'>) {
  const raw = (await params).id
  const id = /^[1-9]\d{0,15}$/.test(raw) ? Number(raw) : null
  if (id === null) notFound()
  const data = await load(id)
  if (!data) redirect(signInHref(`/lists/${raw}`))
  const { list, entries, now } = data
  const { comingUp, outNow, next } = groupEntries(entries, now)
  const nextUp = next?.entry.title
    ? { titleId: next.entry.title_id, name: seasonLabel(next.entry.title), when: next.when }
    : null
  return (
    <RemovalsProvider listId={list.id}>
      <main className="mx-auto grid max-w-6xl gap-8 px-gutter py-10">
        <div className="grid gap-2">
          <Link href="/lists" className="text-sm text-muted-foreground hover:text-foreground">
            &larr; My lists
          </Link>
          <ListHeader list={list} />
          <ListSummary ids={entries.filter((e) => e.title).map((e) => e.title_id)} next={nextUp} />
        </div>
        {comingUp.length + outNow.length === 0 ? (
          <p className="text-muted-foreground">No titles yet. Use &ldquo;Save to list&rdquo; on any title to add it.</p>
        ) : (
          <>
            <TitleGroup heading="Coming up" entries={comingUp} list={list} now={now} />
            <TitleGroup heading="Out now" entries={outNow} list={list} now={now} />
          </>
        )}
      </main>
    </RemovalsProvider>
  )
}
