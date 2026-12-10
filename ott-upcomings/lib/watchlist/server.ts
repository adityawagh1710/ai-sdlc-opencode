// Server-side reads of the signed-in user's watchlist, reminders and
// platforms, for server components only. Never cached.
import { read, sessionToken } from '@/lib/auth/server'
import type { ListInfo, TitleReminders, WatchlistEntry } from './types'
import { NO_WATCHLIST, toWatchlistWindow, type WatchlistWindow, type WatchlistWindowResponse } from './window'

/**
 * The watchlist between two IST days, for calendar highlights. Signed out, or
 * if the account service fails, it is empty: highlights never break the page.
 */
export async function watchlistWindow(from: string, to: string): Promise<WatchlistWindow> {
  const token = await sessionToken()
  if (!token) return NO_WATCHLIST
  try {
    const res = await read<WatchlistWindowResponse>(`/api/watchlist?from=${from}&to=${to}`, token)
    return res ? toWatchlistWindow(res) : NO_WATCHLIST
  } catch {
    return NO_WATCHLIST
  }
}

export interface WatchlistIds {
  /** Titles on the default list. */
  defaultIds: number[]
  /** Titles on at least one named list. */
  otherIds: number[]
}

/** The title ids split by default and named lists, or null when signed out. */
export async function watchlistIds(): Promise<WatchlistIds | null> {
  const token = await sessionToken()
  if (!token) return null
  const res = await read<{ default_ids: number[]; other_ids: number[] }>('/api/watchlist?ids_only=1', token)
  return res ? { defaultIds: res.default_ids, otherIds: res.other_ids } : null
}

export interface PersonalData {
  entries: WatchlistEntry[]
  platforms: string[]
  reminders: TitleReminders[]
  reminderEmails: boolean
}

/** The watchlist with titles, platforms, reminders and the email switch, or null when signed out. */
export async function personalData(): Promise<PersonalData | null> {
  const token = await sessionToken()
  if (!token) return null
  const [list, platforms, reminders, emails] = await Promise.all([
    read<{ entries: WatchlistEntry[] }>('/api/watchlist?scope=all', token),
    read<{ platforms: string[] }>('/api/me/platforms', token),
    read<{ reminders: TitleReminders[] }>('/api/reminders', token),
    read<{ enabled: boolean }>('/api/me/reminder-emails', token),
  ])
  if (!list || !platforms || !reminders || !emails) return null
  return {
    entries: list.entries,
    platforms: platforms.platforms,
    reminders: reminders.reminders,
    reminderEmails: emails.enabled,
  }
}

/** The user's platforms, or null when signed out. */
export async function userPlatforms(): Promise<string[] | null> {
  const token = await sessionToken()
  if (!token) return null
  return (await read<{ platforms: string[] }>('/api/me/platforms', token))?.platforms ?? null
}

/** One title's reminders: 'signed-out', or the offsets (empty when none are set). */
export async function titleReminders(titleId: number): Promise<TitleReminders['offsets'] | 'signed-out'> {
  const token = await sessionToken()
  if (!token) return 'signed-out'
  const res = await read<{ reminders: TitleReminders[] }>(`/api/reminders?title_id=${titleId}`, token)
  if (!res) return 'signed-out'
  return res.reminders[0]?.offsets ?? []
}

/** The watchlist entries and platforms for the home rows, or null when signed out. */
export async function personalRowsData(): Promise<{
  entries: WatchlistEntry[]
  platforms: string[]
  now: number
} | null> {
  const token = await sessionToken()
  if (!token) return null
  const [list, platforms] = await Promise.all([
    read<{ entries: WatchlistEntry[] }>('/api/watchlist?scope=all', token),
    read<{ platforms: string[] }>('/api/me/platforms', token),
  ])
  return list && platforms ? { entries: list.entries, platforms: platforms.platforms, now: Date.now() } : null
}

/** The user's lists, default first, or null when signed out. */
export async function listsData(): Promise<ListInfo[] | null> {
  const token = await sessionToken()
  if (!token) return null
  return (await read<{ lists: ListInfo[] }>('/api/lists', token))?.lists ?? null
}

/**
 * One of the user's lists with its entries, soonest release first; null when
 * signed out. Another user's or a missing list throws NotFoundError.
 */
export async function listData(id: number): Promise<{ list: ListInfo; entries: WatchlistEntry[] } | null> {
  const token = await sessionToken()
  if (!token) return null
  return read<{ list: ListInfo; entries: WatchlistEntry[] }>(`/api/lists/${id}`, token)
}
