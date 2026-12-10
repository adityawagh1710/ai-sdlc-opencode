'use client'

import Link from 'next/link'
import { useRouter } from 'next/navigation'
import { useState } from 'react'
import { Button } from '@/components/ui/button'
import { api } from '@/lib/auth/client'
import { platformLabel } from '@/lib/catalog/labels'
import { FACETS } from '@/lib/catalog/state'
import type { PersonalData } from '@/lib/watchlist/server'
import { leadLabel, offsetStatus } from '@/lib/watchlist/types'

const section = 'grid gap-4 rounded-lg border border-border p-5'

/** Account sections for the watchlist, reminders, platform preferences and the reminder email switch. */
export function PersonalSections({ data }: { data: PersonalData }) {
  const router = useRouter()
  const [entries, setEntries] = useState(data.entries)
  const [reminders, setReminders] = useState(data.reminders)
  const [platforms, setPlatforms] = useState<ReadonlySet<string>>(() => new Set(data.platforms))
  const [emails, setEmails] = useState(data.reminderEmails)
  const [message, setMessage] = useState<{ text: string; error?: boolean }>()

  const report = (ok: boolean, text: string, error?: string) =>
    setMessage(ok ? { text } : { text: error ?? 'Something went wrong. Please try again.', error: true })

  const removeEntry = async (id: number) => {
    const res = await api('DELETE', `/api/watchlist?title_id=${id}&scope=all`)
    if (res.ok) {
      setEntries((list) => list.filter((e) => e.title_id !== id))
      setReminders((list) => list.filter((r) => r.title_id !== id))
      router.refresh()
    }
    report(res.ok, 'Removed from all your lists.', res.ok ? undefined : res.error)
  }

  const clearReminders = async (id: number) => {
    const res = await api('DELETE', `/api/reminders?title_id=${id}`)
    if (res.ok) setReminders((list) => list.filter((r) => r.title_id !== id))
    report(res.ok, 'Reminders cleared.', res.ok ? undefined : res.error)
  }

  const togglePlatform = (slug: string) =>
    setPlatforms((prev) => {
      const next = new Set(prev)
      if (next.has(slug)) next.delete(slug)
      else next.add(slug)
      return next
    })

  const savePlatforms = async (e: React.FormEvent) => {
    e.preventDefault()
    const res = await api('PUT', '/api/me/platforms', { platforms: FACETS.platform.filter((p) => platforms.has(p)) })
    report(res.ok, 'Platforms saved.', res.ok ? undefined : res.error)
    if (res.ok) router.refresh()
  }

  // Optimistic, like the watchlist buttons: the switch moves at once and rolls back on failure.
  const setEmailSwitch = async (enabled: boolean) => {
    setEmails(enabled)
    const res = await api('PUT', '/api/me/reminder-emails', { enabled })
    if (!res.ok) setEmails(!enabled)
    report(res.ok, enabled ? 'Reminder emails are on.' : 'Reminder emails are off.', res.ok ? undefined : res.error)
  }

  return (
    <div className="grid gap-8">
      <p aria-live="polite" role={message?.error ? 'alert' : undefined} className="min-h-5 text-sm">
        {message?.text}
      </p>

      <section id="watchlist" aria-labelledby="watchlist-heading" className={section}>
        <h2 id="watchlist-heading" className="text-xl font-semibold">
          Watchlist
        </h2>
        {entries.length === 0 ? (
          <p className="text-sm text-muted-foreground">Nothing yet. Use the bookmark on any title to follow it.</p>
        ) : (
          <ul className="grid gap-2">
            {entries.map((e) => {
              const name = e.title?.name ?? `Title ${e.title_id}`
              return (
                <li key={e.title_id} className="flex flex-wrap items-center justify-between gap-2 text-sm">
                  <Link href={`/title/${e.title_id}`} className="font-medium hover:underline">
                    {name}
                    {e.title?.season ? ` · Season ${e.title.season}` : ''}
                  </Link>
                  <Button variant="outline" size="sm" onClick={() => removeEntry(e.title_id)}>
                    Remove <span className="sr-only">{name}</span>
                  </Button>
                </li>
              )
            })}
          </ul>
        )}
      </section>

      <section id="reminders" aria-labelledby="reminders-heading" className={section}>
        <h2 id="reminders-heading" className="text-xl font-semibold">
          Reminders
        </h2>
        <label className="flex items-center gap-2 text-sm">
          <input
            type="checkbox"
            checked={emails}
            onChange={(e) => setEmailSwitch(e.target.checked)}
            className="size-4"
          />
          Send me reminder emails
        </label>
        {reminders.length === 0 ? (
          <p className="text-sm text-muted-foreground">No reminders set. Add them from a title&apos;s page.</p>
        ) : (
          <ul className="grid gap-3">
            {reminders.map((r) => (
              <li key={r.title_id} className="grid gap-1 text-sm">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <Link href={`/title/${r.title_id}`} className="font-medium hover:underline">
                    {r.name}
                    {r.season ? ` · Season ${r.season}` : ''}
                  </Link>
                  <Button variant="outline" size="sm" onClick={() => clearReminders(r.title_id)}>
                    Clear <span className="sr-only">reminders for {r.name}</span>
                  </Button>
                </div>
                <ul className="text-muted-foreground">
                  {r.offsets.map((o) => (
                    <li key={o.offset}>
                      {leadLabel(o.offset)}: {offsetStatus(o)}
                    </li>
                  ))}
                </ul>
              </li>
            ))}
          </ul>
        )}
      </section>

      <section id="platforms" aria-labelledby="platforms-heading" className={section}>
        <h2 id="platforms-heading" className="text-xl font-semibold">
          Your platforms
        </h2>
        <form onSubmit={savePlatforms} className="grid gap-3">
          <fieldset className="grid grid-cols-2 gap-2 sm:grid-cols-3">
            <legend className="mb-2 text-sm text-muted-foreground">
              We use these for the &ldquo;New on your platforms&rdquo; row.
            </legend>
            {FACETS.platform.map((slug) => (
              <label key={slug} className="flex items-center gap-2 text-sm">
                <input
                  type="checkbox"
                  checked={platforms.has(slug)}
                  onChange={() => togglePlatform(slug)}
                  className="size-4"
                />
                {platformLabel(slug)}
              </label>
            ))}
          </fieldset>
          <Button type="submit" className="justify-self-start">
            Save platforms
          </Button>
        </form>
      </section>
    </div>
  )
}
