import { platformInfo } from '@/app/_preview/types'

// Names for the language facets, written out so client pages don't build an
// Intl.DisplayNames (about 20ms) while starting up. Other codes fall back to it.
export const LANGUAGE_NAMES: Readonly<Record<string, string>> = {
  as: 'Assamese',
  bn: 'Bangla',
  en: 'English',
  gu: 'Gujarati',
  hi: 'Hindi',
  kn: 'Kannada',
  ml: 'Malayalam',
  mr: 'Marathi',
  or: 'Odia',
  pa: 'Punjabi',
  ta: 'Tamil',
  te: 'Telugu',
  ur: 'Urdu',
  ar: 'Arabic',
  de: 'German',
  es: 'Spanish',
  fr: 'French',
  it: 'Italian',
  ja: 'Japanese',
  ko: 'Korean',
  pt: 'Portuguese',
  ru: 'Russian',
  th: 'Thai',
  tr: 'Turkish',
  zh: 'Chinese',
}

let languageNames: Intl.DisplayNames | undefined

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
  if (Object.hasOwn(LANGUAGE_NAMES, code)) return LANGUAGE_NAMES[code] ?? code
  languageNames ??= new Intl.DisplayNames(['en'], { type: 'language' })
  return languageNames.of(code) ?? code
}
