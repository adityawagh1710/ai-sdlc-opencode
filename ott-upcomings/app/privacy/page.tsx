import type { Metadata } from 'next'
import { NOTICE_VERSION } from '@/lib/privacy'

export const metadata: Metadata = { title: 'Privacy notice' }

const h2 = 'text-xl font-semibold'

export default function PrivacyPage() {
  const contact = process.env.PRIVACY_CONTACT_EMAIL
  return (
    <main className="mx-auto grid max-w-2xl gap-6 px-gutter py-10 text-sm leading-6">
      <h1 className="text-3xl font-bold tracking-tight">Privacy notice</h1>
      <p className="text-muted-foreground">
        Version <span data-testid="notice-version">{NOTICE_VERSION}</span>. Written to meet India&apos;s Digital
        Personal Data Protection Act, 2023.
      </p>

      <h2 className={h2}>What we store and why</h2>
      <ul className="list-disc pl-5">
        <li>Your email address, to send sign-in codes and reminders you ask for.</li>
        <li>An optional display name, shown only to you.</li>
        <li>When you agreed to this notice and which version, to record your consent.</li>
        <li>Your signed-in devices, as a coarse label such as &ldquo;Firefox on Linux&rdquo;. No IP addresses.</li>
        <li>Your watchlist and reminders, to provide those features.</li>
        <li>Emails waiting to be sent.</li>
      </ul>
      <p>We don&apos;t sell data, show ads or use tracking cookies. The only cookie keeps you signed in.</p>

      <h2 className={h2}>How long we keep it</h2>
      <ul className="list-disc pl-5">
        <li>Accounts that never confirm a code: deleted after 7 days.</li>
        <li>Sign-in codes: expire after 10 minutes and are deleted within a day.</li>
        <li>Sessions: end after 30 days, or 7 days without use.</li>
        <li>Sent emails: deleted after 7 days. Backups: kept for at most 7 days.</li>
        <li>Everything else: until you delete your account.</li>
      </ul>

      <h2 className={h2}>Your rights</h2>
      <ul className="list-disc pl-5">
        <li>Access: download all your data from your account page.</li>
        <li>Correction: change your display name on your account page.</li>
        <li>Erasure: delete your account, which removes everything linked to it.</li>
        <li>Withdrawing consent: deleting your account withdraws it.</li>
      </ul>

      <h2 className={h2}>Grievances</h2>
      <p>
        Contact the grievance officer at{' '}
        {contact ? (
          <a href={`mailto:${contact}`} className="text-signal-ink underline underline-offset-4">
            {contact}
          </a>
        ) : (
          'the address set by whoever runs this instance'
        )}
        . We reply within 30 days.
      </p>

      <h2 className={h2}>Breaches</h2>
      <p>If a breach affects your data, we will tell you by email and report it as the law requires.</p>
    </main>
  )
}
