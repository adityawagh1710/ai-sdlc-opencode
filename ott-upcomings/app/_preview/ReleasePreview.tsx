'use client'

// Temporary visual preview of the catalog API, for inspecting data before the
// web UI change (add-tracker-web-ui) builds the real interface.

import { useEffect, useMemo, useState } from 'react'
import {
  formatRelease,
  platformInfo,
  PLATFORMS,
  SOURCE_LABEL,
  type ListResponse,
  type TitleDetail,
  type TitleSummary,
} from './types'

const SORTS = [
  { value: 'date_asc', label: 'Releasing soonest' },
  { value: 'date_desc', label: 'Releasing latest' },
  { value: 'popularity', label: 'Most popular' },
  { value: 'title_asc', label: 'Title A–Z' },
]

function useDebounced<T>(value: T, ms: number): T {
  const [v, setV] = useState(value)
  useEffect(() => {
    const id = setTimeout(() => setV(value), ms)
    return () => clearTimeout(id)
  }, [value, ms])
  return v
}

function initials(name: string) {
  return name
    .split(' ')
    .slice(0, 2)
    .map((w) => w[0])
    .join('')
    .toUpperCase()
}

function Poster({ title }: { title: TitleSummary }) {
  const hue = (title.id * 47) % 360
  return (
    <div
      className="flex aspect-[2/3] w-full items-end rounded-lg p-3"
      style={{ background: `linear-gradient(160deg, hsl(${hue} 55% 35%), hsl(${(hue + 60) % 360} 45% 12%))` }}
      aria-hidden="true"
    >
      <span className="text-4xl font-bold text-white/80">{initials(title.name)}</span>
    </div>
  )
}

function Chip({ slug }: { slug: string }) {
  const p = platformInfo(slug)
  return <span className={`rounded px-1.5 py-0.5 text-[11px] font-medium text-white ${p.color}`}>{p.label}</span>
}

function Card({ title, onOpen }: { title: TitleSummary; onOpen: (id: number) => void }) {
  return (
    <button
      type="button"
      onClick={() => onOpen(title.id)}
      className="group flex flex-col gap-2 rounded-xl bg-zinc-900 p-2 text-left ring-1 ring-zinc-800 transition-transform hover:-translate-y-1 hover:ring-zinc-600 focus-visible:outline-2 focus-visible:outline-amber-400"
    >
      <Poster title={title} />
      <div className="px-1 pb-1">
        <p className="font-semibold leading-tight text-zinc-50">
          {title.name}
          {title.season ? <span className="text-zinc-400"> · S{title.season}</span> : null}
        </p>
        <p className="mt-0.5 text-xs text-zinc-400">
          {title.type === 'series' ? 'Series' : 'Movie'} · {title.languages.join(', ').toUpperCase()}
        </p>
        <ul className="mt-2 flex flex-col gap-1">
          {title.releases.map((r) => (
            <li key={r.platform} className="flex items-center justify-between gap-2 text-xs text-zinc-300">
              <Chip slug={r.platform} />
              <span>{formatRelease(r)}</span>
            </li>
          ))}
        </ul>
      </div>
    </button>
  )
}

function DetailPanel({ id, onClose }: { id: number; onClose: () => void }) {
  const [detail, setDetail] = useState<TitleDetail | null>(null)
  const [error, setError] = useState(false)
  useEffect(() => {
    let cancelled = false
    fetch(`/api/releases/${id}`)
      .then((r) => (r.ok ? r.json() : Promise.reject(new Error(String(r.status)))))
      .then((d: TitleDetail) => !cancelled && setDetail(d))
      .catch(() => !cancelled && setError(true))
    return () => {
      cancelled = true
    }
  }, [id])
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => e.key === 'Escape' && onClose()
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [onClose])

  return (
    <div className="fixed inset-0 z-20 flex justify-end">
      <div className="absolute inset-0 bg-black/60" aria-hidden="true" onClick={onClose} />
      <aside
        role="dialog"
        aria-modal="true"
        aria-label={detail ? detail.name : 'Title details'}
        className="relative h-full w-full max-w-md overflow-y-auto bg-zinc-950 p-6 text-zinc-200 ring-1 ring-zinc-800"
      >
        <button
          type="button"
          onClick={onClose}
          className="mb-4 rounded bg-zinc-800 px-3 py-1 text-sm hover:bg-zinc-700"
          // eslint-disable-next-line jsx-a11y/no-autofocus -- dialog focus on open
          autoFocus
        >
          Close
        </button>
        {error && <p role="alert">Could not load this title. Please try again.</p>}
        {!detail && !error && <p>Loading…</p>}
        {detail && (
          <>
            <h2 className="text-2xl font-bold text-white">
              {detail.name}
              {detail.season ? ` · Season ${detail.season}` : ''}
            </h2>
            <p className="mt-1 text-sm text-zinc-400">
              {detail.genres.join(', ')} · {detail.languages.join(', ').toUpperCase()}
            </p>
            <p className="mt-4 leading-relaxed">{detail.synopsis || 'No synopsis yet.'}</p>
            {detail.cast.length > 0 && (
              <p className="mt-3 text-sm text-zinc-400">
                <span className="text-zinc-300">Cast:</span> {detail.cast.join(', ')}
              </p>
            )}
            <h3 className="mt-6 text-sm font-semibold uppercase tracking-wide text-zinc-400">Where & when</h3>
            <ul className="mt-2 flex flex-col gap-2">
              {detail.releases.map((r) => (
                <li key={r.platform} className="rounded-lg bg-zinc-900 p-3 ring-1 ring-zinc-800">
                  <div className="flex items-center justify-between">
                    <Chip slug={r.platform} />
                    <span className="text-sm">{formatRelease(r)}</span>
                  </div>
                  <p className="mt-1 text-xs text-zinc-500">
                    {r.status} · source: {SOURCE_LABEL[r.source] ?? r.source}
                  </p>
                </li>
              ))}
            </ul>
            {detail.trailer_url && (
              <a
                href={detail.trailer_url}
                target="_blank"
                rel="noopener noreferrer"
                className="mt-6 inline-block rounded bg-amber-500 px-4 py-2 font-semibold text-zinc-950 hover:bg-amber-400"
              >
                Watch trailer ↗
              </a>
            )}
          </>
        )}
      </aside>
    </div>
  )
}

export default function ReleasePreview() {
  const [platforms, setPlatforms] = useState<string[]>([])
  const [type, setType] = useState('')
  const [sort, setSort] = useState('date_asc')
  const [q, setQ] = useState('')
  // The page belongs to one filter combination; changing filters starts at page 1.
  const [paging, setPaging] = useState({ key: '', page: 1 })
  const [data, setData] = useState<ListResponse | null>(null)
  const [items, setItems] = useState<TitleSummary[]>([])
  const [error, setError] = useState<string | null>(null)
  const [open, setOpen] = useState<number | null>(null)
  const query = useDebounced(q.trim(), 250)

  const params = useMemo(() => {
    const p = new URLSearchParams()
    platforms.forEach((s) => p.append('platform', s))
    if (type) p.set('type', type)
    if (query.length >= 2) p.set('q', query)
    p.set('sort', sort)
    p.set('page_size', '24')
    return p.toString()
  }, [platforms, type, query, sort])

  const page = paging.key === params ? paging.page : 1

  useEffect(() => {
    const ctrl = new AbortController()
    fetch(`/api/releases?${params}&page=${page}`, { signal: ctrl.signal })
      .then(async (r) => {
        const body = await r.json()
        if (!r.ok) throw new Error(body?.error?.message ?? `HTTP ${r.status}`)
        return body as ListResponse
      })
      .then((d) => {
        setError(null)
        setData(d)
        setItems((prev) => (page === 1 ? d.items : [...prev, ...d.items]))
      })
      .catch((e: Error) => e.name !== 'AbortError' && setError(e.message))
    return () => ctrl.abort()
  }, [params, page])

  const toggle = (slug: string) =>
    setPlatforms((cur) => (cur.includes(slug) ? cur.filter((s) => s !== slug) : [...cur, slug]))

  return (
    <div className="min-h-screen bg-zinc-950 text-zinc-100">
      <header className="sticky top-0 z-10 border-b border-zinc-800 bg-zinc-950/90 px-6 py-4 backdrop-blur">
        <div className="flex flex-wrap items-baseline justify-between gap-2">
          <h1 className="text-xl font-bold">
            OTT Upcoming Releases <span className="text-amber-400">preview</span>
          </h1>
          <p className="text-xs text-zinc-500">
            {data ? `${data.total} titles` : '…'} · Last updated:{' '}
            {data?.last_updated ? new Date(data.last_updated).toLocaleString('en-IN') : 'never synced (sample data)'}
          </p>
        </div>
        <div className="mt-3 flex flex-wrap items-center gap-2">
          <label className="sr-only" htmlFor="search">
            Search titles
          </label>
          <input
            id="search"
            type="search"
            value={q}
            onChange={(e) => setQ(e.target.value)}
            placeholder="Search titles…"
            className="w-56 rounded bg-zinc-900 px-3 py-1.5 text-sm ring-1 ring-zinc-700 placeholder:text-zinc-500 focus:outline-2 focus:outline-amber-400"
          />
          <label className="sr-only" htmlFor="type">
            Type
          </label>
          <select
            id="type"
            value={type}
            onChange={(e) => setType(e.target.value)}
            className="rounded bg-zinc-900 px-2 py-1.5 text-sm ring-1 ring-zinc-700"
          >
            <option value="">All types</option>
            <option value="movie">Movies</option>
            <option value="series">Series</option>
          </select>
          <label className="sr-only" htmlFor="sort">
            Sort
          </label>
          <select
            id="sort"
            value={sort}
            onChange={(e) => setSort(e.target.value)}
            className="rounded bg-zinc-900 px-2 py-1.5 text-sm ring-1 ring-zinc-700"
          >
            {SORTS.map((s) => (
              <option key={s.value} value={s.value}>
                {s.label}
              </option>
            ))}
          </select>
        </div>
        <fieldset className="mt-3 flex flex-wrap gap-1.5">
          <legend className="sr-only">Platforms</legend>
          {PLATFORMS.map((p) => {
            const on = platforms.includes(p.slug)
            return (
              <button
                key={p.slug}
                type="button"
                aria-pressed={on}
                onClick={() => toggle(p.slug)}
                className={`rounded-full px-3 py-1 text-xs font-medium ring-1 transition-colors ${
                  on
                    ? `${p.color} text-white ring-transparent`
                    : 'bg-zinc-900 text-zinc-300 ring-zinc-700 hover:ring-zinc-500'
                }`}
              >
                {p.label}
              </button>
            )
          })}
        </fieldset>
      </header>

      <main className="px-6 py-6">
        {error && (
          <p role="alert" className="rounded bg-red-950 p-3 text-sm text-red-200">
            {error}
          </p>
        )}
        {data && items.length === 0 && !error && <p className="text-zinc-400">No titles match these filters.</p>}
        <div className="grid grid-cols-2 gap-4 sm:grid-cols-3 md:grid-cols-4 lg:grid-cols-6">
          {items.map((t) => (
            <Card key={t.id} title={t} onOpen={setOpen} />
          ))}
        </div>
        {data && items.length < data.total && (
          <div className="mt-6 text-center">
            <button
              type="button"
              onClick={() => setPaging({ key: params, page: page + 1 })}
              className="rounded bg-zinc-800 px-4 py-2 text-sm hover:bg-zinc-700"
            >
              Load more
            </button>
          </div>
        )}
      </main>
      {open !== null && <DetailPanel id={open} onClose={() => setOpen(null)} />}
    </div>
  )
}
