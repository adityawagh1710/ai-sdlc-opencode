import { connection } from 'next/server'
import { Suspense } from 'react'
import { HomeSkeleton, HomeView } from '@/components/catalog/HomeView'
import { PersonalRows } from '@/components/watchlist/PersonalRows'
import { listReleases } from '@/lib/catalog/api'
import { INLINE_CONTENT_DEADLINE_MS, settleWithin } from '@/lib/settle'

const HOME_PAGE_SIZE = '50'

type HomeData = { titles: Awaited<ReturnType<typeof listReleases>>['items']; now: number }

async function loadHome(): Promise<HomeData> {
  await connection()
  const catalog = await listReleases(new URLSearchParams({ page_size: HOME_PAGE_SIZE }))
  return { titles: catalog.items, now: Date.now() }
}

async function HomeContent({ data }: { data: Promise<HomeData> }) {
  const { titles, now } = await data
  return <HomeView titles={titles} now={now} />
}

export default async function HomePage() {
  const data = loadHome()
  const early = await settleWithin(data, INLINE_CONTENT_DEADLINE_MS)
  return (
    <main className="mx-auto grid max-w-screen-2xl gap-12 px-gutter py-8">
      <h1 className="sr-only">Upcoming OTT releases in India</h1>
      {early.ready ? (
        <HomeView titles={early.value.titles} now={early.value.now} />
      ) : (
        <Suspense fallback={<HomeSkeleton />}>
          <HomeContent data={data} />
        </Suspense>
      )}
      {/* Per-user rows stream in after the catalog and never hold it back. */}
      <Suspense fallback={null}>
        <PersonalRows />
      </Suspense>
    </main>
  )
}
