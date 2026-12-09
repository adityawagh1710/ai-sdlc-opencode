import { platformInfo } from '@/app/_preview/types'

const languageNames = new Intl.DisplayNames(['en'], { type: 'language' })

export const SORT_LABELS: Record<string, string> = {
  date_asc: 'Release date (soonest)',
  date_desc: 'Release date (latest)',
  popularity: 'Most popular',
  title_asc: 'Title (A to Z)',
}

export const TYPE_LABELS: Record<string, string> = { movie: 'Movies', series: 'Series' }

export function platformLabel(slug: string): string {
  return slug === 'others' ? 'Others' : platformInfo(slug).label
}

export function genreLabel(slug: string): string {
  return slug === 'sci-fi' ? 'Sci-fi' : slug.charAt(0).toUpperCase() + slug.slice(1)
}

export function languageLabel(code: string): string {
  return languageNames.of(code) ?? code
}
