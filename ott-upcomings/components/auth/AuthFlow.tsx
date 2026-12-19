'use client'

import Link from 'next/link'
import { useRouter } from 'next/navigation'
import { useActionState, useEffect, useState } from 'react'
import { Button } from '@/components/ui/button'
import { Spinner } from '@/components/ui/spinner'
import { api, type Profile } from '@/lib/auth/client'
import { NOTICE_VERSION } from '@/lib/privacy'
import { OtpInput } from './OtpInput'

export const RESEND_SECONDS = 30

type Mode = 'signin' | 'signup'

interface AuthFlowProps {
  mode: Mode
  /** Where to go after signing in; already checked with safeReturnPath. */
  returnTo?: string
}

interface EmailValues {
  email: string
  displayName: string
  consent: boolean
}

interface EmailState {
  error?: string
  sentTo?: string
  /** What the user submitted, restored after React resets the form. */
  values?: EmailValues
}

const field =
  'h-10 w-full rounded-md border border-input bg-background px-3 text-sm focus:border-ring focus:ring-[3px] focus:ring-ring/50 focus:outline-none'

/**
 * Email step, then code step, in one tab. Email and code live only in component
 * state, never in the URL. A failed submit keeps what the user typed.
 */
export function AuthFlow({ mode, returnTo = '/account' }: AuthFlowProps) {
  const [emailState, submitEmail, sending] = useActionState<EmailState, FormData>(async (_prev, form) => {
    const values: EmailValues = {
      email: String(form.get('email') ?? ''),
      displayName: String(form.get('display_name') ?? ''),
      consent: form.get('consent') === 'on',
    }
    const res =
      mode === 'signup'
        ? await api('POST', '/api/auth/signup', {
            email: values.email,
            display_name: values.displayName,
            consent: values.consent,
            notice_version: NOTICE_VERSION,
          })
        : await api('POST', '/api/auth/request-code', { email: values.email })
    return res.ok ? { sentTo: values.email.trim() } : { error: res.error, values }
  }, {})
  const typed = emailState.values

  if (emailState.sentTo) return <CodeStep email={emailState.sentTo} returnTo={returnTo} />

  return (
    <form action={submitEmail} className="grid gap-4" noValidate>
      <label className="grid gap-1.5 text-sm font-medium">
        Email
        <input name="email" type="email" autoComplete="email" required defaultValue={typed?.email} className={field} />
      </label>
      {mode === 'signup' && (
        <>
          <label className="grid gap-1.5 text-sm font-medium">
            Display name <span className="font-normal text-muted-foreground">(optional)</span>
            <input
              name="display_name"
              type="text"
              autoComplete="nickname"
              maxLength={40}
              defaultValue={typed?.displayName}
              className={field}
            />
          </label>
          <label className="flex items-start gap-2 text-sm">
            <input name="consent" type="checkbox" required defaultChecked={typed?.consent} className="mt-0.5 size-4" />
            <span>
              I agree to the{' '}
              <Link href="/privacy" className="text-signal-ink underline underline-offset-4">
                privacy notice
              </Link>
              .
            </span>
          </label>
        </>
      )}
      {emailState.error && (
        <p role="alert" className="text-sm text-destructive">
          {emailState.error}
        </p>
      )}
      <Button type="submit" disabled={sending} aria-busy={sending}>
        {sending && <Spinner />}
        {sending ? 'Sending…' : 'Email me a code'}
      </Button>
    </form>
  )
}

function CodeStep({ email, returnTo }: { email: string; returnTo: string }) {
  const router = useRouter()
  const [code, setCode] = useState('')
  const [error, setError] = useState<string>()
  const [busy, setBusy] = useState(false)
  const [wrongCodes, setWrongCodes] = useState(0)
  const [wait, setWait] = useState(RESEND_SECONDS)
  const [notice, setNotice] = useState<string>()

  useEffect(() => {
    if (wait <= 0) return
    const id = setTimeout(() => setWait((w) => w - 1), 1000)
    return () => clearTimeout(id)
  }, [wait])

  const verify = async (full: string) => {
    setBusy(true)
    setError(undefined)
    const res = await api<{ user: Profile }>('POST', '/api/auth/verify-code', { email, code: full })
    if (res.ok) {
      router.replace(returnTo)
      router.refresh()
      return
    }
    setBusy(false)
    setCode('')
    setError(res.error)
    setWrongCodes((n) => n + 1)
  }

  const resend = async () => {
    setError(undefined)
    const res = await api('POST', '/api/auth/request-code', { email })
    if (res.ok) {
      setNotice('A new code is on its way.')
      setWait(RESEND_SECONDS)
    } else {
      setError(res.error)
      if (res.retryAfter) setWait(res.retryAfter)
    }
  }

  return (
    <div className="grid gap-4">
      <p className="text-sm">
        If <strong className="font-semibold break-all">{email}</strong> can sign in, a 6-digit code is on its way. It
        expires in 10 minutes.
      </p>
      <OtpInput
        value={code}
        onChange={setCode}
        onComplete={verify}
        disabled={busy}
        invalid={!!error}
        wrongCodes={wrongCodes}
      />
      <div aria-live="polite" className="min-h-5 text-sm">
        {error ? (
          <p role="alert" className="text-destructive">
            {error}
          </p>
        ) : (
          notice && <p>{notice}</p>
        )}
      </div>
      <div className="flex flex-wrap items-center gap-3">
        <Button type="button" onClick={() => verify(code)} disabled={busy || code.length < 6} aria-busy={busy}>
          {busy && <Spinner />}
          {busy ? 'Checking…' : 'Continue'}
        </Button>
        <Button type="button" variant="link" onClick={resend} disabled={wait > 0}>
          {wait > 0 ? `Resend code in ${wait}s` : 'Resend code'}
        </Button>
      </div>
    </div>
  )
}
