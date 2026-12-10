// Shapes of the watchlist, reminder and platform API responses, and the
// offset labels shared by the reminder picker and the account page.
import type { TitleSummary } from '@/app/_preview/types'

export type ReminderLead = 'release_day' | '1d' | '1w'

export const REMINDER_LEADS: readonly { lead: ReminderLead; label: string }[] = [
  { lead: '1w', label: 'A week before' },
  { lead: '1d', label: 'The day before' },
  { lead: 'release_day', label: 'On release day' },
]

export function leadLabel(lead: ReminderLead): string {
  return REMINDER_LEADS.find((l) => l.lead === lead)?.label ?? lead
}

export type ReminderState = 'waiting' | 'scheduled' | 'paused' | 'sent' | 'skipped' | 'suppressed'

export interface ReminderOffset {
  offset: ReminderLead
  state: ReminderState
  due_at: string | null
  due_at_ist: string | null
  platform: string | null
}

export interface TitleReminders {
  title_id: number
  name: string
  season: number | null
  offsets: ReminderOffset[]
}

export interface WatchlistEntry {
  title_id: number
  preferred_platform: string | null
  added_at: string
  title: TitleSummary | null
}

/** A one-line status for one offset, as shown under the reminder picker. */
export function offsetStatus(o: ReminderOffset): string {
  switch (o.state) {
    case 'scheduled':
      return o.due_at_ist ? `Emails ${o.due_at_ist}` : 'Scheduled'
    case 'waiting':
      return 'Waiting for an exact release date'
    case 'paused':
      return 'Paused: the release date is no longer confirmed'
    case 'sent':
      return 'Sent'
    case 'skipped':
      return 'Skipped: that time had already passed'
    case 'suppressed':
      return 'Not sent: reminder emails are off'
  }
}

/** One of the user's lists, as GET /api/lists returns it. */
export interface ListInfo {
  id: number
  name: string
  is_default: boolean
  item_count: number
  created_at: string
  /** Whether the list holds the title asked about (only with ?title_id=). */
  contains?: boolean
  /** Up to 3 poster URLs of the list's soonest titles. */
  preview?: string[]
  /** The list's soonest upcoming dated release, or null. */
  next_release?: NextRelease | null
}

/** The soonest upcoming dated release on a list. */
export interface NextRelease {
  title_id: number
  name: string
  date: string
  date_precision: string
}
