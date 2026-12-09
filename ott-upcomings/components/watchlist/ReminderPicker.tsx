'use client'

import Link from 'next/link'
import { useRouter } from 'next/navigation'
import { useState } from 'react'
import { Button } from '@/components/ui/button'
import { api } from '@/lib/auth/client'
import { signInHref } from '@/lib/return-path'
import { REMINDER_LEADS, leadLabel, offsetStatus, type ReminderLead, type ReminderOffset } from '@/lib/watchlist/types'

interface ReminderPickerProps {
  titleId: number
  titleName: string
  /** The title's current offsets, or 'signed-out'. */
  initial: ReminderOffset[] | 'signed-out'
}

/**
 * The reminder bell on the detail page: pick any of release day, the day
 * before and a week before. Saving replaces the title's offsets (or clears
 * them all) and refreshes, so the server's next send times show below.
 */
export function ReminderPicker({ titleId, titleName, initial }: ReminderPickerProps) {
  const router = useRouter()
  const offsets = initial === 'signed-out' ? [] : initial
  const [chosen, setChosen] = useState<ReadonlySet<ReminderLead>>(() => new Set(offsets.map((o) => o.offset)))
  const [message, setMessage] = useState<{ text: string; error?: boolean }>()
  const [busy, setBusy] = useState(false)

  if (initial === 'signed-out') {
    return (
      <p className="text-sm">
        <Link
          href={signInHref(`/title/${titleId}`)}
          className="font-medium text-signal-ink underline underline-offset-4"
        >
          Sign in to get reminder emails
        </Link>{' '}
        for {titleName}.
      </p>
    )
  }

  const toggle = (lead: ReminderLead) =>
    setChosen((prev) => {
      const next = new Set(prev)
      if (next.has(lead)) next.delete(lead)
      else next.add(lead)
      return next
    })

  const save = async (e: React.FormEvent) => {
    e.preventDefault()
    setBusy(true)
    const leads = REMINDER_LEADS.map((l) => l.lead).filter((l) => chosen.has(l))
    const res =
      leads.length === 0
        ? await api('DELETE', `/api/reminders?title_id=${titleId}`)
        : await api('PUT', '/api/reminders', { title_id: titleId, offsets: leads })
    setBusy(false)
    setMessage(
      res.ok ? { text: leads.length ? 'Reminders saved.' : 'Reminders cleared.' } : { text: res.error, error: true },
    )
    if (res.ok) router.refresh()
  }

  return (
    <form
      onSubmit={save}
      className="grid gap-3 rounded-lg border border-border p-4"
      aria-labelledby="reminders-heading"
    >
      <h2 id="reminders-heading" className="text-lg font-semibold">
        Reminder emails
      </h2>
      <fieldset className="grid gap-2">
        <legend className="mb-1 text-sm text-muted-foreground">Email me at 09:00 IST:</legend>
        {REMINDER_LEADS.map(({ lead, label }) => (
          <label key={lead} className="flex items-center gap-2 text-sm">
            <input type="checkbox" checked={chosen.has(lead)} onChange={() => toggle(lead)} className="size-4" />
            {label}
          </label>
        ))}
      </fieldset>
      {offsets.length > 0 && (
        <ul className="grid gap-1 text-sm text-muted-foreground" aria-label="Reminder status">
          {offsets.map((o) => (
            <li key={o.offset}>
              <span className="font-medium text-foreground">{leadLabel(o.offset)}:</span> {offsetStatus(o)}
            </li>
          ))}
        </ul>
      )}
      <div className="flex flex-wrap items-center gap-3">
        <Button type="submit" disabled={busy}>
          {busy ? 'Saving…' : 'Save reminders'}
        </Button>
        <p aria-live="polite" role={message?.error ? 'alert' : undefined} className="text-sm">
          {message?.text}
        </p>
      </div>
    </form>
  )
}
