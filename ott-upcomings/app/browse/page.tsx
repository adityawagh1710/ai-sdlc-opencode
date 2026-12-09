import type { Metadata } from 'next'
import { connection } from 'next/server'
import { Suspense } from 'react'
import { BROWSE_PAGE_SIZE, BrowseSkeleton, BrowseView } from '@/components/browse/BrowseView'
import { FilterBar } from '@/components/browse/FilterBar'
import { listReleases } from '@/lib/catalog/api'
import { parseBrowseParams, serializeBrowseState, toApiParams, type BrowseState } from '@/lib/catalog/params'
import { INLINE_CONTENT_DEADLINE_MS, settleWithin } from '@/lib/settle'

export const metadata: Metadata = { title: 'Browse' }

type BrowseData = { catalog: Awaited<ReturnType<typeof listReleases>>; now: number }

async function loadBrowse(state: BrowseState): Promise<BrowseData> {
  await connection()
  const params = toApiParams(state)
  params.set('page_size', String(BROWSE_PAGE_SIZE))
  const catalog = await listReleases(params)
  return { catalog, now: Date.now() }
}

async function BrowseResults({ state, data }: { state: BrowseState; data: Promise<BrowseData> }) {
  const { catalog, now } = await data
  return <BrowseView catalog={catalog} state={state} now={now} />
}

export default async function BrowsePage({ searchParams }: PageProps<'/browse'>) {
  const state = parseBrowseParams(await searchParams)
  const data = loadBrowse(state)
  const early = await settleWithin(data, INLINE_CONTENT_DEADLINE_MS)
  return (
    <main className="mx-auto grid max-w-screen-2xl gap-6 px-gutter py-6">
      <h1 className="text-3xl font-black tracking-tight">Browse releases</h1>
      <FilterBar state={state} />
      {early.ready ? (
        <BrowseView catalog={early.value.catalog} state={state} now={early.value.now} />
      ) : (
        <Suspense key={serializeBrowseState(state).toString()} fallback={<BrowseSkeleton view={state.view} />}>
          <BrowseResults state={state} data={data} />
        </Suspense>
      )}
    </main>
  )
}
