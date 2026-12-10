import type { Metadata } from 'next'
import { UnsubscribeConfirm } from '@/components/watchlist/UnsubscribeConfirm'

export const metadata: Metadata = { title: 'Unsubscribe', robots: { index: false } }

const MAX_TOKEN_LENGTH = 128

export default async function UnsubscribePage({ searchParams }: PageProps<'/unsubscribe'>) {
  const raw = (await searchParams).t
  const token = typeof raw === 'string' && raw.length <= MAX_TOKEN_LENGTH ? raw : ''
  return (
    <main className="mx-auto grid max-w-md gap-6 px-gutter py-12">
      <h1 className="text-3xl font-bold tracking-tight">Reminder emails</h1>
      {token ? (
        <UnsubscribeConfirm token={token} />
      ) : (
        <p className="text-sm">
          This unsubscribe link is incomplete. You can turn reminder emails off from your account page.
        </p>
      )}
    </main>
  )
}
