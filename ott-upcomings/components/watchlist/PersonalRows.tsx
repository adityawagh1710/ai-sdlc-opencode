import Link from 'next/link'
import type { TitleSummary } from '@/app/_preview/types'
import { TitleRow } from '@/components/catalog/TitleRow'
import { listReleases } from '@/lib/catalog/api'
import { groupEntries } from '@/lib/watchlist/group'
import { personalRowsData } from '@/lib/watchlist/server'

const ROW_SIZE = '20'

/**
 * "My watchlist" (saved titles still to come, soonest first) and "New on your
 * platforms" for a signed-in user, or a prompt to choose platforms. Signed-out
 * visitors see nothing. The home page renders this in its own Suspense boundary
 * after the catalog rows.
 */
export async function PersonalRows() {
  let data: Awaited<ReturnType<typeof personalRowsData>> = null
  try {
    data = await personalRowsData()
  } catch {
    return null
  }
  if (!data) return null
  const { now } = data
  const watched = groupEntries(data.entries, now)
    .comingUp.map((e) => e.title)
    .filter((t): t is TitleSummary => t !== null)
  let onPlatforms: readonly TitleSummary[] = []
  if (data.platforms.length > 0) {
    const params = new URLSearchParams([['page_size', ROW_SIZE], ...data.platforms.map((p) => ['platform', p])])
    try {
      onPlatforms = (await listReleases(params)).items
    } catch {
      onPlatforms = []
    }
  }
  return (
    <>
      {watched.length > 0 && (
        <TitleRow id="row-watchlist" heading="My watchlist" titles={watched} now={now} seeAllHref="/lists" />
      )}
      {data.platforms.length === 0 ? (
        <section aria-labelledby="row-platforms" className="grid gap-2 rounded-lg border border-border p-5">
          <h2 id="row-platforms" className="text-2xl font-bold tracking-tight">
            New on your platforms
          </h2>
          <p className="text-sm">
            <Link href="/account#platforms" className="font-medium text-signal-ink underline underline-offset-4">
              Choose your platforms
            </Link>{' '}
            to see what&apos;s coming to the services you use.
          </p>
        </section>
      ) : (
        onPlatforms.length > 0 && (
          <TitleRow
            id="row-platforms"
            heading="New on your platforms"
            titles={onPlatforms}
            now={now}
            seeAllHref={`/browse?${data.platforms.map((p) => `platform=${encodeURIComponent(p)}`).join('&')}`}
          />
        )
      )}
    </>
  )
}
