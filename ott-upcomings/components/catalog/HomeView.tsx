import type { TitleSummary } from '@/app/_preview/types'
import { BUCKET_TITLES, groupTitles, pickHeroes, type Bucket } from '@/lib/catalog/group'
import { Hero, HeroSkeleton } from './Hero'
import { EmptyState } from './States'
import { RowSkeleton, TitleRow } from './TitleRow'

const BUCKETS: Bucket[] = ['week', 'month', 'later']
const HERO_LIMIT = 5

// HomeView lays out the hero carousel (when titles release this week) and the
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
  const heroes = pickHeroes(titles, now, HERO_LIMIT)
  const groups = groupTitles(titles, now)
  return (
    <>
      <Hero titles={heroes} now={now} />
      {BUCKETS.filter((b) => groups[b].length > 0).map((b) => (
        <TitleRow key={b} id={`row-${b}`} heading={BUCKET_TITLES[b]} titles={groups[b]} now={now} />
      ))}
    </>
  )
}

export function HomeSkeleton() {
  return (
    <div aria-hidden="true" className="grid gap-12">
      <HeroSkeleton />
      <RowSkeleton />
      <RowSkeleton />
    </div>
  )
}
