// Temporary preview types mirroring docs/api.md. Replaced by the web UI change.

export type Precision = 'day' | 'month' | 'tba'

export interface Release {
  platform: string
  release_date: string | null
  date_precision: Precision
  status: 'upcoming' | 'released' | 'stale'
  source: string
  sources?: string[]
  reference_url?: string | null
}

export interface TitleSummary {
  id: number
  name: string
  type: 'movie' | 'series'
  season: number | null
  languages: string[]
  genres: string[]
  poster_url: string | null
  popularity: number
  metadata_source: string
  releases: Release[]
}

export interface ListResponse {
  items: TitleSummary[]
  page: number
  page_size: number
  total: number
  last_updated: string | null
}

export interface TitleDetail extends TitleSummary {
  synopsis: string
  cast: string[]
  backdrop_url: string | null
  trailer_url: string | null
  releases: Release[]
}

export const PLATFORMS: { slug: string; label: string; color: string }[] = [
  { slug: 'netflix', label: 'Netflix', color: 'bg-red-600' },
  { slug: 'prime-video', label: 'Prime Video', color: 'bg-sky-700' },
  { slug: 'jiohotstar', label: 'JioHotstar', color: 'bg-indigo-600' },
  { slug: 'sonyliv', label: 'SonyLIV', color: 'bg-amber-700' },
  { slug: 'zee5', label: 'Zee5', color: 'bg-fuchsia-700' },
  { slug: 'aha', label: 'aha', color: 'bg-orange-700' },
  { slug: 'sunnxt', label: 'Sun NXT', color: 'bg-yellow-700' },
  { slug: 'apple-tv', label: 'Apple TV', color: 'bg-zinc-600' },
  { slug: 'mx-player', label: 'MX Player', color: 'bg-blue-700' },
  { slug: 'hoichoi', label: 'hoichoi', color: 'bg-rose-700' },
]

export function platformInfo(slug: string) {
  return PLATFORMS.find((p) => p.slug === slug) ?? { slug, label: slug, color: 'bg-zinc-700' }
}

// Built on first use: this module loads in client bundles, where constructing a
// time-zoned formatter during startup delays the first paint for nothing.
let dayFmt: Intl.DateTimeFormat | undefined
let monthFmt: Intl.DateTimeFormat | undefined

export function formatRelease(r: Release): string {
  if (r.date_precision === 'tba' || !r.release_date) return 'Date TBA'
  const d = new Date(r.release_date)
  if (r.date_precision === 'month') {
    monthFmt ??= new Intl.DateTimeFormat('en-IN', { timeZone: 'Asia/Kolkata', month: 'long', year: 'numeric' })
    return monthFmt.format(d)
  }
  dayFmt ??= new Intl.DateTimeFormat('en-IN', {
    timeZone: 'Asia/Kolkata',
    day: 'numeric',
    month: 'short',
    year: 'numeric',
  })
  return dayFmt.format(d)
}

export const SOURCE_LABEL: Record<string, string> = {
  tmdb: 'TMDB',
  watchmode: 'Watchmode',
  ours: 'Curated by us',
  seed: 'Sample data',
}
