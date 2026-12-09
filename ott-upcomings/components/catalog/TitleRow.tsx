import Link from 'next/link'
import type { TitleSummary } from '@/app/_preview/types'
import { StaggerItem, StaggerList } from '@/components/motion/Stagger'
import { CardSkeleton, TitleCard } from './TitleCard'

const ROW_ITEM = 'w-40 shrink-0 snap-start sm:w-48'
const ROW_LIST = 'flex snap-x gap-5 overflow-x-auto pb-4'

interface TitleRowProps {
  id: string
  heading: string
  titles: readonly TitleSummary[]
  now: number
  seeAllHref?: string
}

export function TitleRow({ id, heading, titles, now, seeAllHref = '/browse' }: TitleRowProps) {
  return (
    <section aria-labelledby={id} className="grid gap-4">
      <div className="flex items-baseline justify-between gap-4">
        <h2 id={id} className="text-2xl font-bold tracking-tight">
          {heading}
        </h2>
        <Link
          href={seeAllHref}
          className="text-sm font-medium text-muted-foreground hover:text-foreground focus-visible:outline-2 focus-visible:outline-ring"
        >
          See all<span className="sr-only"> {heading.toLowerCase()}</span>
        </Link>
      </div>
      <StaggerList className={ROW_LIST}>
        {titles.map((t, i) => (
          <StaggerItem key={t.id} index={i} className={ROW_ITEM}>
            <TitleCard title={t} now={now} headingLevel="h3" />
          </StaggerItem>
        ))}
      </StaggerList>
    </section>
  )
}

export function RowSkeleton() {
  return (
    <div aria-hidden="true" className="grid gap-4">
      <div className="h-7 w-48 animate-pulse rounded bg-muted motion-reduce:animate-none" />
      <div className={ROW_LIST}>
        {Array.from({ length: 6 }, (_, i) => (
          <div key={i} className={ROW_ITEM}>
            <CardSkeleton />
          </div>
        ))}
      </div>
    </div>
  )
}
