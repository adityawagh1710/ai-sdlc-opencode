import type { Metadata } from 'next'
import { redirect } from 'next/navigation'
import { ListCard } from '@/components/lists/ListCard'
import { NewListForm } from '@/components/lists/NewListForm'
import { signInHref } from '@/lib/return-path'
import { listsData } from '@/lib/watchlist/server'

export const metadata: Metadata = { title: 'My lists', robots: { index: false } }

/** The signed-in user's lists as cards with posters, counts and next releases, and a "New list" form. */
export default async function ListsPage() {
  const lists = await listsData()
  if (!lists) redirect(signInHref('/lists'))
  return (
    <main className="mx-auto grid max-w-6xl gap-8 px-gutter py-10">
      <h1 className="text-3xl font-bold tracking-tight">My lists</h1>
      <section aria-labelledby="new-list" className="grid max-w-md gap-3">
        <h2 id="new-list" className="text-lg font-semibold">
          New list
        </h2>
        <NewListForm />
      </section>
      <ul className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3" aria-label="Your lists">
        {lists.map((list) => (
          <li key={list.id}>
            <ListCard list={list} />
          </li>
        ))}
      </ul>
    </main>
  )
}
