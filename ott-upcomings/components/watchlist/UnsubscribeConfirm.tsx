'use client'

import { useState } from 'react'
import { Button } from '@/components/ui/button'
import { api } from '@/lib/auth/client'

/**
 * The unsubscribe page's confirm button. Only this POST changes anything; the
 * GET that shows the page never does, so link scanners can't unsubscribe anyone.
 */
export function UnsubscribeConfirm({ token }: { token: string }) {
  const [state, setState] = useState<'idle' | 'busy' | 'done' | 'error'>('idle')
  const confirm = async () => {
    setState('busy')
    const res = await api('POST', '/api/reminders/unsubscribe', { token })
    setState(res.ok ? 'done' : 'error')
  }
  if (state === 'done') {
    return (
      <p role="status" className="text-sm">
        You won&apos;t get reminder emails any more. You can turn them back on from your account page.
      </p>
    )
  }
  return (
    <div className="grid gap-3">
      <Button onClick={confirm} disabled={state === 'busy'} className="justify-self-start">
        Unsubscribe from reminder emails
      </Button>
      {state === 'error' && (
        <p role="alert" className="text-sm text-destructive">
          This unsubscribe link is not valid. You can turn reminder emails off from your account page.
        </p>
      )}
    </div>
  )
}
