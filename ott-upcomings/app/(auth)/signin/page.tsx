import type { Metadata } from 'next'
import Link from 'next/link'
import { AuthFlow } from '@/components/auth/AuthFlow'
import { safeReturnPath } from '@/lib/return-path'

export const metadata: Metadata = { title: 'Sign in' }

export default async function SignInPage({ searchParams }: PageProps<'/signin'>) {
  const returnTo = safeReturnPath((await searchParams).next)
  return (
    <main className="mx-auto grid max-w-md gap-6 px-4 py-12">
      <h1 className="text-3xl font-bold tracking-tight">Sign in</h1>
      <p className="text-sm text-muted-foreground">No password: we email you a one-time code.</p>
      <AuthFlow mode="signin" returnTo={returnTo} />
      <p className="text-sm">
        New here?{' '}
        <Link href="/signup" className="text-signal-ink underline underline-offset-4">
          Create an account
        </Link>
      </p>
    </main>
  )
}
