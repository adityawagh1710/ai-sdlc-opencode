'use client'

import { CloudOff } from 'lucide-react'
import { StatePanel } from '@/components/catalog/States'

// The catalog error state: friendly, retryable and free of technical detail.
// The error itself is deliberately not rendered or logged in the browser.
export default function ErrorPage({ retry }: { error: unknown; retry: () => void }) {
  return (
    <main className="px-gutter py-16">
      <StatePanel
        icon={<CloudOff aria-hidden="true" className="size-8 text-signal-ink" />}
        title="We couldn't load releases"
      >
        <p className="text-muted-foreground">The catalog is taking a break. Please try again in a moment.</p>
        <button
          type="button"
          onClick={() => retry()}
          className="justify-self-center rounded-full bg-primary px-5 py-2 font-semibold text-primary-foreground hover:opacity-90 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
        >
          Try again
        </button>
      </StatePanel>
    </main>
  )
}
