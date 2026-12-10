import { titleReminders } from '@/lib/watchlist/server'
import { ReminderPicker } from './ReminderPicker'

/** Loads one title's reminders for the detail page; streamed after the catalog content. */
export async function ReminderSection({ titleId, titleName }: { titleId: number; titleName: string }) {
  let initial: Awaited<ReturnType<typeof titleReminders>>
  try {
    initial = await titleReminders(titleId)
  } catch {
    return null
  }
  return <ReminderPicker titleId={titleId} titleName={titleName} initial={initial} />
}
