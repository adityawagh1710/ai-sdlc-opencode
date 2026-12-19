'use client'

import { useRouter } from 'next/navigation'
import { useState, type FormEvent } from 'react'
import { Button } from '@/components/ui/button'
import { Spinner } from '@/components/ui/spinner'
import { api } from '@/lib/auth/client'

export const MAX_LIST_NAME = 60

const input =
  'h-11 min-w-0 flex-1 rounded-md border border-border bg-background px-3 text-sm focus-visible:outline-2 focus-visible:outline-ring'

interface Props {
  /** Shown on the submit button. */
  action: string
  /** Called with the trimmed name; resolves to an error message, or null on success. */
  submit: (name: string) => Promise<string | null>
  initial?: string
  label: string
}

/** A one-field list-name form that reports the API's message on failure. */
export function ListNameForm({ action, submit, initial = '', label }: Props) {
  const [name, setName] = useState(initial)
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)

  const onSubmit = async (event: FormEvent) => {
    event.preventDefault()
    setBusy(true)
    const failure = await submit(name.trim())
    setBusy(false)
    setError(failure)
    if (!failure && !initial) setName('')
  }

  return (
    <form onSubmit={onSubmit} className="grid gap-2">
      <div className="flex gap-2">
        <label className="sr-only" htmlFor={`list-name-${action}`}>
          {label}
        </label>
        <input
          id={`list-name-${action}`}
          className={input}
          value={name}
          maxLength={MAX_LIST_NAME}
          required
          placeholder={label}
          aria-invalid={error ? true : undefined}
          aria-describedby={error ? `list-name-${action}-error` : undefined}
          onChange={(e) => setName(e.target.value)}
        />
        <Button type="submit" disabled={busy || name.trim() === ''} aria-busy={busy}>
          {busy && <Spinner />}
          {action}
        </Button>
      </div>
      {error && (
        <p id={`list-name-${action}-error`} role="alert" className="text-sm text-destructive">
          {error}
        </p>
      )}
    </form>
  )
}

/** "New list" form for /lists; refreshes the page after a list is created. */
export function NewListForm() {
  const router = useRouter()
  const create = async (name: string) => {
    const res = await api('POST', '/api/lists', { name })
    if (!res.ok) return res.error
    router.refresh()
    return null
  }
  return <ListNameForm action="Create" label="New list name" submit={create} />
}
