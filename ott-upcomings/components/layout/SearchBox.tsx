'use client'

import { Search } from 'lucide-react'
import { useRouter } from 'next/navigation'
import { useEffect, useId, useRef, useState, type KeyboardEvent } from 'react'
import { createSuggester, fetchSuggestions, normalizeQuery, type Suggestion } from '@/lib/search/suggest'
import { Spinner } from '../ui/spinner'

export function suggestionLabel(s: Suggestion): string {
  return s.season ? `${s.name} · Season ${s.season}` : s.name
}

// moveActive cycles through -1 (the input itself) and options 0..count-1.
export function moveActive(current: number, step: 1 | -1, count: number): number {
  if (count === 0) return -1
  const slots = count + 1
  return ((current + 1 + step + slots) % slots) - 1
}

// SearchBox follows the ARIA combobox pattern: focus stays in the input, the
// active option is announced through aria-activedescendant. Without JS the
// form still submits to /browse?q=.
export function SearchBox() {
  const router = useRouter()
  const listId = useId()
  const [value, setValue] = useState('')
  const [items, setItems] = useState<Suggestion[]>([])
  const [active, setActive] = useState(-1)
  const [open, setOpen] = useState(false)
  const [pending, setPending] = useState(false)
  const suggester = useRef<ReturnType<typeof createSuggester> | null>(null)

  useEffect(() => {
    const s = createSuggester({
      fetcher: fetchSuggestions,
      onResult: (_q, next) => {
        setItems(next)
        setActive(-1)
      },
      onPending: setPending,
    })
    suggester.current = s
    return () => s.cancel()
  }, [])

  const expanded = open && items.length > 0

  function close() {
    setOpen(false)
    setActive(-1)
  }

  function go(href: string) {
    suggester.current?.cancel()
    close()
    router.push(href)
  }

  function submit() {
    const chosen = active >= 0 ? items[active] : undefined
    if (chosen) return go(`/title/${chosen.id}`)
    const q = normalizeQuery(value)
    // Same canonical URL as browseHref({ ...DEFAULT_STATE, q }), without pulling zod into every page.
    if (q) go(`/browse?${new URLSearchParams({ q })}`)
  }

  function onKeyDown(e: KeyboardEvent<HTMLInputElement>) {
    if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
      if (items.length === 0) return
      e.preventDefault()
      setOpen(true)
      setActive((i) => moveActive(i, e.key === 'ArrowDown' ? 1 : -1, items.length))
    } else if (e.key === 'Escape') {
      close()
    }
  }

  return (
    <form
      role="search"
      action="/browse"
      method="get"
      className="relative w-full sm:w-72"
      onSubmit={(e) => {
        e.preventDefault()
        submit()
      }}
    >
      <label htmlFor={`${listId}-input`} className="sr-only">
        Search titles
      </label>
      <Search
        aria-hidden="true"
        className="pointer-events-none absolute left-3 top-1/2 size-4 -translate-y-1/2 text-muted-foreground"
      />
      <input
        id={`${listId}-input`}
        name="q"
        type="search"
        role="combobox"
        autoComplete="off"
        placeholder="Search titles"
        aria-autocomplete="list"
        aria-expanded={expanded}
        aria-controls={listId}
        aria-activedescendant={expanded && active >= 0 ? `${listId}-${active}` : undefined}
        value={value}
        maxLength={80}
        onChange={(e) => {
          setValue(e.target.value)
          setOpen(true)
          suggester.current?.input(e.target.value)
        }}
        onKeyDown={onKeyDown}
        onFocus={() => setOpen(true)}
        onBlur={close}
        aria-busy={pending}
        className="h-10 w-full rounded-full border border-border bg-muted pl-9 pr-9 text-sm text-foreground placeholder:text-muted-foreground focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
      />
      {pending && (
        <span className="pointer-events-none absolute right-3 top-1/2 -translate-y-1/2 text-muted-foreground">
          <Spinner />
        </span>
      )}
      <ul
        id={listId}
        role="listbox"
        aria-label="Suggestions"
        hidden={!expanded}
        className="absolute left-0 right-0 top-12 z-50 grid gap-1 rounded-2xl border border-border bg-popover p-1 shadow-poster"
      >
        {items.map((s, i) => (
          <li
            key={s.id}
            id={`${listId}-${i}`}
            role="option"
            aria-selected={i === active}
            onMouseDown={(e) => {
              e.preventDefault()
              go(`/title/${s.id}`)
            }}
            className={`cursor-pointer rounded-xl px-3 py-2 text-sm ${i === active ? 'bg-primary text-primary-foreground' : 'hover:bg-muted'}`}
          >
            {suggestionLabel(s)}
            <span className="sr-only">, {s.type}</span>
          </li>
        ))}
      </ul>
    </form>
  )
}
