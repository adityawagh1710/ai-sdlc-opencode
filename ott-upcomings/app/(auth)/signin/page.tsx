import type { Metadata } from 'next'
import Link from 'next/link'
import { AuthFlow } from '@/components/auth/AuthFlow'

export const metadata: Metadata = { title: 'Sign in' }

export default function SignInPage() {
  return (
    <main className="mx-auto grid max-w-md gap-6 px-4 py-12">
      <h1 className="text-3xl font-bold tracking-tight">Sign in</h1>
      <p className="text-sm text-muted-foreground">No password: we email you a one-time code.</p>
      <AuthFlow mode="signin" />
      <p className="text-sm">
        New here?{' '}
        <Link href="/signup" className="text-signal-ink underline underline-offset-4">
          Create an account
        </Link>
      </p>
    </main>
  )
}
