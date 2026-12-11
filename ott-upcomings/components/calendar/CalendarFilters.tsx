'use client'

import { SlidersHorizontal } from 'lucide-react'
import { useId, useState } from 'react'
import { FilterBar } from '@/components/browse/FilterBar'
import { asBrowseState, calendarHref, withFilters, type CalendarState } from '@/lib/catalog/calendar'

/** How many filters are on: each selected platform, plus genre, language and type when set. */
function activeCount(s: CalendarState): number {
  return s.platform.length + [s.genre, s.language, s.type].filter((v) => v.length > 0).length
}

/**
 * The browse filter bar, editing the calendar's URL and keeping its month and
 * day. Below 640 px it is folded behind a "Filters (n)" button; it never
 * sticks, so the grid and the week strip can.
 */
export function CalendarFilters({ state }: { state: CalendarState }) {
  const [open, setOpen] = useState(false)
  const panelId = useId()
  const n = activeCount(state)
  return (
    <div className="grid gap-3">
      <button
        type="button"
        aria-expanded={open}
        aria-controls={panelId}
        onClick={() => setOpen((o) => !o)}
        className="inline-flex h-10 w-fit items-center gap-2 rounded-full border border-border px-4 text-sm font-medium hover:bg-muted focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring sm:hidden"
      >
        <SlidersHorizontal aria-hidden="true" className="size-4" />
        {n > 0 ? `Filters (${n})` : 'Filters'}
      </button>
      <div id={panelId} className={`${open ? '' : 'hidden'} sm:block`}>
        <FilterBar
          state={asBrowseState(state)}
          facetsOnly
          sticky={false}
          hrefFor={(next) => calendarHref(withFilters(state, next))}
        />
      </div>
    </div>
  )
}
