'use client'

import { FilterBar } from '@/components/browse/FilterBar'
import { asBrowseState, calendarHref, withFilters, type CalendarState } from '@/lib/catalog/calendar'

/** The browse filter bar, editing the calendar's URL and keeping its month and day. */
export function CalendarFilters({ state }: { state: CalendarState }) {
  return (
    <FilterBar state={asBrowseState(state)} facetsOnly hrefFor={(next) => calendarHref(withFilters(state, next))} />
  )
}
