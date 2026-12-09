import type { TitleSummary } from '@/app/_preview/types'
import { BUCKET_TITLES, groupTitles, pickHero, type Bucket } from '@/lib/catalog/group'
import { Hero } from './Hero'
import { EmptyState } from './States'
import { CardSkeleton } from './TitleCard'
import { RowSkeleton, TitleRow } from './TitleRow'

const BUCKETS: Bucket[] = ['week', 'month', 'later']

// HomeView lays out the hero (when a title releases this week) and the
// non-empty IST rows in order; with no titles it shows the empty state.
export function HomeView({ titles, now }: { titles: readonly TitleSummary[]; now: number }) {
  if (titles.length === 0) {
    return (
      <EmptyState
        title="No upcoming releases yet"
        message="Nothing is scheduled right now. Check back after the next catalog update."
        action={{ href: '/browse', label: 'Browse the catalog' }}
      />
    )
  }
  const hero = pickHero(titles, now)
  const groups = groupTitles(titles, now)
  return (
    <>
      {hero && <Hero title={hero} now={now} />}
      {BUCKETS.filter((b) => groups[b].length > 0).map((b) => (
        <TitleRow key={b} id={`row-${b}`} heading={BUCKET_TITLES[b]} titles={groups[b]} now={now} />
      ))}
    </>
  )
}

export function HomeSkeleton() {
  return (
    <div aria-hidden="true" className="grid gap-12">
      <div className="w-full max-w-xl">
        <CardSkeleton hero />
      </div>
      <RowSkeleton />
      <RowSkeleton />
    </div>
  )
}
