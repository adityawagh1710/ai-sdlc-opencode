import type { Metadata } from 'next'
import Link from 'next/link'
import { notFound, redirect } from 'next/navigation'
import { TitleCard, seasonLabel } from '@/components/catalog/TitleCard'
import { ListActions, RemoveFromList } from '@/components/lists/ListActions'
import { NotFoundError } from '@/lib/auth/server'
import { signInHref } from '@/lib/return-path'
import { listData } from '@/lib/watchlist/server'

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

/** One of the user's lists: its titles, soonest release first, with rename, delete and remove. */
export default async function ListPage({ params }: PageProps<'/lists/[id]'>) {
  const raw = (await params).id
  const id = /^[1-9]\d{0,15}$/.test(raw) ? Number(raw) : null
  if (id === null) notFound()
  const data = await load(id)
  if (!data) redirect(signInHref(`/lists/${raw}`))
  const { list, entries, now } = data
  return (
    <main className="mx-auto grid max-w-6xl gap-8 px-gutter py-10">
      <div className="grid gap-2">
        <Link href="/lists" className="text-sm text-muted-foreground hover:text-foreground">
          &larr; My lists
        </Link>
        <h1 className="truncate text-3xl font-bold tracking-tight">{list.name}</h1>
        <p className="text-sm text-muted-foreground">
          {list.item_count} {list.item_count === 1 ? 'title' : 'titles'}
        </p>
      </div>
      <section aria-label="List settings" className="max-w-md">
        <ListActions list={list} />
      </section>
      {entries.length === 0 ? (
        <p className="text-muted-foreground">No titles yet. Use &ldquo;Save to list&rdquo; on any title to add it.</p>
      ) : (
        <ul className="grid grid-cols-2 gap-4 sm:grid-cols-3 lg:grid-cols-5" aria-label={`Titles in ${list.name}`}>
          {entries.map(
            (e) =>
              e.title && (
                <li key={e.title_id} className="grid content-start gap-2">
                  <TitleCard title={e.title} now={now} />
                  <RemoveFromList listId={list.id} titleId={e.title_id} titleName={seasonLabel(e.title)} />
                </li>
              ),
          )}
        </ul>
      )}
    </main>
  )
}
