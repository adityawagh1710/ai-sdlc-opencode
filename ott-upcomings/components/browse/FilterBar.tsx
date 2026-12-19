'use client'

import { LayoutGrid, List, X } from 'lucide-react'
import Link from 'next/link'
import { useRouter } from 'next/navigation'
import { useOptimistic, useTransition, type ReactNode } from 'react'
import { genreLabel, languageLabel, platformLabel, SORT_LABELS, TYPE_LABELS } from '@/lib/catalog/labels'
import {
  browseHref,
  canonicalState,
  DEFAULT_STATE,
  FACETS,
  isValidWindow,
  serializeBrowseState,
  SORTS,
  type BrowseState,
  type View,
} from '@/lib/catalog/state'

const control =
  'h-10 rounded-full border border-border bg-background px-3 text-sm text-foreground focus:outline-2 focus:outline-offset-2 focus:outline-ring'

// Chrome focuses a date input's inner segments, where only :focus-within matches the host.
const dateControl = `${control} focus-within:outline-2 focus-within:outline-offset-2 focus-within:outline-ring`

export function hasFilters(s: BrowseState): boolean {
  const layoutOnly = { sort: DEFAULT_STATE.sort, view: DEFAULT_STATE.view, page: DEFAULT_STATE.page }
  return serializeBrowseState({ ...s, ...layoutOnly }).size > 0
}

// withChange applies a filter edit; any change except paging returns to page 1.
export function withChange(state: BrowseState, change: Partial<BrowseState>): BrowseState {
  return { ...state, page: 1, ...change }
}

interface FilterBarProps {
  state: BrowseState
  /** Where a filter change navigates; the calendar keeps its own month and day. Defaults to browse. */
  hrefFor?: (next: BrowseState) => string
  /** Only platform, genre, language and type; no dates, sort or view (the calendar). */
  facetsOnly?: boolean
  /** Stays under the header while the page scrolls; the calendar turns this off. Defaults to true. */
  sticky?: boolean
}

// FilterBar edits the URL, the single source of browse state. Each committed
// change is a history entry, so Back restores the previous filters.
export function FilterBar({ state, hrefFor = browseHref, facetsOnly = false, sticky = true }: FilterBarProps) {
  const router = useRouter()
  const [pending, startTransition] = useTransition()
  const [shown, setShown] = useOptimistic(state)

  function commit(change: Partial<BrowseState>) {
    const next = canonicalState(withChange(shown, change))
    startTransition(() => {
      setShown(next)
      router.push(hrefFor(next), { scroll: false })
    })
  }

  function togglePlatform(slug: string) {
    const on = shown.platform.includes(slug)
    commit({ platform: on ? shown.platform.filter((p) => p !== slug) : [...shown.platform, slug] })
  }

  return (
    <section
      aria-label="Filters"
      aria-busy={pending}
      className={`${sticky ? 'sticky top-[var(--header-h)] z-30' : ''} ${pending ? 'opacity-60' : ''} -mx-gutter grid grid-cols-[minmax(0,1fr)] gap-3 border-b border-border/60 bg-background/90 px-gutter py-3 backdrop-blur transition-opacity duration-150 motion-reduce:transition-none`}
    >
      <div role="group" aria-label="Platforms" className="flex gap-2 overflow-x-auto pb-1">
        {FACETS.platform.map((slug) => {
          const on = shown.platform.includes(slug)
          return (
            <button
              key={slug}
              type="button"
              aria-pressed={on}
              onClick={() => togglePlatform(slug)}
              className={`shrink-0 rounded-full border px-3 py-1.5 text-sm font-medium focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring ${
                on ? 'border-transparent text-zinc-950' : 'border-border text-foreground hover:bg-muted'
              }`}
              style={on ? { backgroundColor: `var(--color-platform-${slug})` } : undefined}
            >
              {platformLabel(slug)}
            </button>
          )
        })}
      </div>
      <div className="flex flex-wrap items-end gap-3">
        <Labelled label="Genre">
          <FacetSelect
            value={onlyValue(shown.genre)}
            options={FACETS.genre}
            label={genreLabel}
            onChange={(v) => commit({ genre: v ? [v] : [] })}
          />
        </Labelled>
        <Labelled label="Language">
          <FacetSelect
            value={onlyValue(shown.language)}
            options={FACETS.language}
            label={languageLabel}
            onChange={(v) => commit({ language: v ? [v] : [] })}
          />
        </Labelled>
        <Labelled label="Type">
          <FacetSelect
            value={onlyValue(shown.type)}
            options={FACETS.type}
            label={(t) => TYPE_LABELS[t] ?? t}
            onChange={(v) => commit({ type: v ? [v] : [] })}
          />
        </Labelled>
        {!facetsOnly && (
          <>
            <DateRange
              key={`${shown.from}:${shown.to}`}
              from={shown.from}
              to={shown.to}
              onApply={(from, to) => commit({ from, to })}
            />
            <Labelled label="Sort">
              <select className={control} value={shown.sort} onChange={(e) => commit({ sort: e.target.value })}>
                {SORTS.map((s) => (
                  <option key={s} value={s}>
                    {SORT_LABELS[s] ?? s}
                  </option>
                ))}
              </select>
            </Labelled>
            <ViewToggle view={shown.view} onChange={(view) => commit({ view, page: shown.page })} />
          </>
        )}
        {hasFilters(shown) && (
          <Link
            href={hrefFor({ ...DEFAULT_STATE, sort: shown.sort, view: shown.view })}
            className="inline-flex h-10 items-center gap-1 rounded-full px-3 text-sm font-medium text-muted-foreground hover:text-foreground focus-visible:outline-2 focus-visible:outline-ring"
          >
            <X aria-hidden="true" className="size-4" />
            Clear filters
          </Link>
        )}
      </div>
    </section>
  )
}

function Labelled({ label, children }: { label: string; children: ReactNode }) {
  return (
    <label className="grid gap-1 text-xs font-medium text-muted-foreground">
      {label}
      {children}
    </label>
  )
}

interface FacetSelectProps {
  value: string | undefined
  options: readonly string[]
  label: (v: string) => string
  onChange: (v: string) => void
}

/** The single selected facet value, or undefined ("All") when none or several are set. */
function onlyValue(values: readonly string[]): string | undefined {
  return values.length === 1 ? values[0] : undefined
}

function FacetSelect({ value, options, label, onChange }: FacetSelectProps) {
  return (
    <select className={control} value={value ?? ''} onChange={(e) => onChange(e.target.value)}>
      <option value="">All</option>
      {options.map((o) => (
        <option key={o} value={o}>
          {label(o)}
        </option>
      ))}
    </select>
  )
}

interface DateRangeProps {
  from: string | null
  to: string | null
  onApply: (from: string | null, to: string | null) => void
}

// DateRange commits only a complete, valid IST window (both ends, at most 62
// days); a half-filled range waits, and an invalid one explains why.
function DateRange({ from, to, onApply }: DateRangeProps) {
  function onChange(form: HTMLFormElement) {
    const data = new FormData(form)
    const f = String(data.get('from') ?? '')
    const t = String(data.get('to') ?? '')
    const hint = form.querySelector<HTMLOutputElement>('output')
    if (!f && !t) return onApply(null, null)
    if (!f || !t) return
    const valid = isValidWindow(f, t)
    if (hint) hint.value = valid ? '' : 'Choose an end date on or after the start, within 62 days.'
    if (valid) onApply(f, t)
  }
  return (
    <form
      className="flex flex-wrap items-end gap-2"
      onChange={(e) => onChange(e.currentTarget)}
      onSubmit={(e) => e.preventDefault()}
      aria-label="Release dates"
    >
      <Labelled label="From">
        <input type="date" name="from" defaultValue={from ?? ''} className={dateControl} />
      </Labelled>
      <Labelled label="To">
        <input type="date" name="to" defaultValue={to ?? ''} className={dateControl} />
      </Labelled>
      <output aria-live="polite" className="max-w-48 pb-2 text-xs text-muted-foreground" />
    </form>
  )
}

function ViewToggle({ view, onChange }: { view: View; onChange: (v: View) => void }) {
  const options: { v: View; label: string; icon: ReactNode }[] = [
    { v: 'grid', label: 'Grid view', icon: <LayoutGrid aria-hidden="true" className="size-4" /> },
    { v: 'list', label: 'List view', icon: <List aria-hidden="true" className="size-4" /> },
  ]
  return (
    <div role="group" aria-label="View" className="flex rounded-full border border-border p-0.5">
      {options.map(({ v, label, icon }) => (
        <button
          key={v}
          type="button"
          aria-pressed={view === v}
          aria-label={label}
          onClick={() => onChange(v)}
          className={`grid size-9 place-items-center rounded-full focus-visible:outline-2 focus-visible:outline-ring ${
            view === v ? 'bg-primary text-primary-foreground' : 'text-muted-foreground hover:text-foreground'
          }`}
        >
          {icon}
        </button>
      ))}
    </div>
  )
}
