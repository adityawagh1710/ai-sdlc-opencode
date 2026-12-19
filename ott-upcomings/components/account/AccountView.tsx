'use client'

import { useRouter } from 'next/navigation'
import { useEffect, useState } from 'react'
import { Button } from '@/components/ui/button'
import { Spinner } from '@/components/ui/spinner'
import {
  Dialog,
  DialogClose,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogTitle,
  DialogTrigger,
} from '@/components/ui/dialog'
import { api, type Profile } from '@/lib/auth/client'
import type { SessionInfo } from '@/lib/auth/server'

const when = new Intl.DateTimeFormat('en-IN', { dateStyle: 'medium', timeStyle: 'short', timeZone: 'Asia/Kolkata' })
const field =
  'h-10 w-full rounded-md border border-input bg-background px-3 text-sm focus:border-ring focus:ring-[3px] focus:ring-ring/50 focus:outline-none'
const section = 'grid gap-4 rounded-lg border border-border p-5'

interface AccountViewProps {
  user: Profile
  sessions: SessionInfo[]
}

/**
 * The account page. It shows nothing until the session is confirmed with the
 * API, so a page restored by the back button after sign-out never shows the
 * previous user's data.
 */
export function AccountView({ user, sessions: initial }: AccountViewProps) {
  const router = useRouter()
  const [confirmed, setConfirmed] = useState(false)
  const [sessions, setSessions] = useState(initial)
  const [name, setName] = useState(user.display_name ?? '')
  const [savingName, setSavingName] = useState(false)
  const [message, setMessage] = useState<{ text: string; error?: boolean }>()

  useEffect(() => {
    const check = async () => {
      const res = await api('GET', '/api/me')
      if (res.ok) setConfirmed(true)
      else router.replace('/signin')
    }
    void check()
    const onShow = (e: PageTransitionEvent) => {
      if (e.persisted) {
        setConfirmed(false)
        void check()
      }
    }
    window.addEventListener('pageshow', onShow)
    return () => window.removeEventListener('pageshow', onShow)
  }, [router])

  const leave = () => {
    setConfirmed(false)
    setSessions([])
    // push, not replace: Back must return to /account, which then re-checks and shows nothing.
    router.push('/')
    router.refresh()
  }

  const saveName = async (e: React.FormEvent) => {
    e.preventDefault()
    setSavingName(true)
    const res = await api<{ user: Profile }>('PATCH', '/api/me', { display_name: name })
    setSavingName(false)
    setMessage(res.ok ? { text: 'Saved.' } : { text: res.error, error: true })
    if (res.ok) router.refresh()
  }

  const revoke = async (id: number) => {
    const res = await api('DELETE', `/api/sessions/${id}`)
    if (res.ok) setSessions((list) => list.filter((s) => s.id !== id))
    else setMessage({ text: res.error, error: true })
  }

  const signOut = async (everywhere: boolean) => {
    const res = await api('POST', everywhere ? '/api/auth/logout-all' : '/api/auth/logout')
    if (res.ok) leave()
    else setMessage({ text: res.error, error: true })
  }

  if (!confirmed) return <p className="text-sm text-muted-foreground">Checking your session…</p>

  return (
    <div className="grid gap-8">
      <section aria-labelledby="profile" className={section}>
        <h2 id="profile" className="text-xl font-semibold">
          Profile
        </h2>
        <p className="text-sm">
          Email: <strong className="break-all">{user.email}</strong>
        </p>
        <form onSubmit={saveName} className="grid gap-2 sm:grid-cols-[1fr_auto] sm:items-end">
          <label className="grid gap-1.5 text-sm font-medium">
            Display name
            <input value={name} onChange={(e) => setName(e.target.value)} maxLength={40} className={field} />
          </label>
          <Button type="submit" disabled={savingName} aria-busy={savingName}>
            {savingName && <Spinner />}
            Save
          </Button>
        </form>
        <p aria-live="polite" role={message?.error ? 'alert' : undefined} className="min-h-5 text-sm">
          {message?.text}
        </p>
      </section>

      <section aria-labelledby="sessions" className={section}>
        <h2 id="sessions" className="text-xl font-semibold">
          Signed-in devices
        </h2>
        <ul className="grid gap-3">
          {sessions.map((s) => (
            <li key={s.id} className="flex flex-wrap items-center justify-between gap-2 text-sm">
              <span>
                <span className="font-medium">{s.device_label}</span>
                {s.current && <span className="ml-2 rounded bg-secondary px-1.5 py-0.5 text-xs">This device</span>}
                <span className="block text-muted-foreground">Last active {when.format(new Date(s.last_seen_at))}</span>
              </span>
              {!s.current && (
                <Button variant="outline" size="sm" onClick={() => revoke(s.id)}>
                  Sign out <span className="sr-only">{s.device_label}</span>
                </Button>
              )}
            </li>
          ))}
        </ul>
        <div className="flex flex-wrap gap-3">
          <Button variant="outline" onClick={() => signOut(false)}>
            Sign out
          </Button>
          <Button variant="outline" onClick={() => signOut(true)}>
            Sign out everywhere
          </Button>
        </div>
      </section>

      <section aria-labelledby="data" className={section}>
        <h2 id="data" className="text-xl font-semibold">
          Your data
        </h2>
        <p className="text-sm">
          <a href="/api/me/export" download className="text-signal-ink underline underline-offset-4">
            Download your data (JSON)
          </a>
        </p>
        <DeleteAccount email={user.email} onDeleted={leave} />
      </section>
    </div>
  )
}

function DeleteAccount({ email, onDeleted }: { email: string; onDeleted: () => void }) {
  const [typed, setTyped] = useState('')
  const [error, setError] = useState<string>()
  const confirm = async () => {
    const res = await api('DELETE', '/api/me')
    if (res.ok) onDeleted()
    else setError(res.error)
  }
  return (
    <Dialog>
      <DialogTrigger asChild>
        <Button variant="destructive" className="justify-self-start">
          Delete account
        </Button>
      </DialogTrigger>
      <DialogContent>
        <DialogTitle>Delete your account?</DialogTitle>
        <DialogDescription>
          This permanently deletes your account, sessions and saved data. Type your email to confirm.
        </DialogDescription>
        <label className="grid gap-1.5 text-sm font-medium">
          Your email
          <input value={typed} onChange={(e) => setTyped(e.target.value)} autoComplete="off" className={field} />
        </label>
        {error && (
          <p role="alert" className="text-sm text-destructive">
            {error}
          </p>
        )}
        <DialogFooter>
          <DialogClose asChild>
            <Button variant="outline">Cancel</Button>
          </DialogClose>
          <Button variant="destructive" disabled={typed.trim().toLowerCase() !== email} onClick={confirm}>
            Delete permanently
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
