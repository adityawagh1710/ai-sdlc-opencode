import type { Metadata } from 'next'
import { redirect } from 'next/navigation'
import { AccountView } from '@/components/account/AccountView'
import { accountData } from '@/lib/auth/server'

export const metadata: Metadata = { title: 'Your account', robots: { index: false } }

export default async function AccountPage() {
  const data = await accountData()
  if (!data) redirect('/signin')
  return (
    <main className="mx-auto grid max-w-2xl gap-10 px-gutter py-10">
      <h1 className="text-3xl font-bold tracking-tight">Your account</h1>
      <AccountView user={data.user} sessions={data.sessions} />
    </main>
  )
}
