import type { Metadata } from 'next'
import Link from 'next/link'
import { AuthFlow } from '@/components/auth/AuthFlow'

export const metadata: Metadata = { title: 'Create an account' }

export default function SignUpPage() {
  return (
    <main className="mx-auto grid max-w-md gap-6 px-4 py-12">
      <h1 className="text-3xl font-bold tracking-tight">Create an account</h1>
      <p className="text-sm text-muted-foreground">Track releases and get reminders. No password needed.</p>
      <AuthFlow mode="signup" />
      <p className="text-sm">
        Already have an account?{' '}
        <Link href="/signin" className="text-signal-ink underline underline-offset-4">
          Sign in
        </Link>
      </p>
    </main>
  )
}
