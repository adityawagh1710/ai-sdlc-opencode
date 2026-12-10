import type { Metadata } from 'next'
import Link from 'next/link'
import { redirect } from 'next/navigation'
import { NewListForm } from '@/components/lists/NewListForm'
import { signInHref } from '@/lib/return-path'
import { listsData } from '@/lib/watchlist/server'

export const metadata: Metadata = { title: 'My lists', robots: { index: false } }

/** The signed-in user's lists with their title counts, and a "New list" form. */
export default async function ListsPage() {
  const lists = await listsData()
  if (!lists) redirect(signInHref('/lists'))
  return (
    <main className="mx-auto grid max-w-2xl gap-8 px-gutter py-10">
      <h1 className="text-3xl font-bold tracking-tight">My lists</h1>
      <section aria-labelledby="new-list" className="grid gap-3">
        <h2 id="new-list" className="text-lg font-semibold">
          New list
        </h2>
        <NewListForm />
      </section>
      <ul className="grid gap-2" aria-label="Your lists">
        {lists.map((list) => (
          <li key={list.id}>
            <Link
              href={`/lists/${list.id}`}
              className="flex items-center justify-between gap-4 rounded-lg border border-border p-4 hover:bg-muted focus-visible:outline-2 focus-visible:outline-ring"
            >
              <span className="truncate font-medium">
                {list.name}
                {list.is_default && <span className="text-xs text-muted-foreground"> (default)</span>}
              </span>
              <span className="shrink-0 text-sm text-muted-foreground">
                {list.item_count} {list.item_count === 1 ? 'title' : 'titles'}
              </span>
            </Link>
          </li>
        ))}
      </ul>
    </main>
  )
}
