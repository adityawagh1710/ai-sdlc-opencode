import { List, UserRound } from 'lucide-react'
import Link from 'next/link'
import { currentUser } from '@/lib/auth/server'
import { THEME_TRIGGER_CLASS } from './theme-choices'

const link =
  'rounded-md px-3 py-2 text-sm font-medium text-muted-foreground hover:text-foreground focus-visible:outline-2 focus-visible:outline-ring'

/**
 * "Sign in", or a round "My lists" icon link plus the signed-in user's account link: a round
 * icon on phones, the name from `sm` up. Streams in; the caller reserves its width, and a
 * long name truncates with an ellipsis.
 */
export async function AccountLink() {
  let user = null
  try {
    user = await currentUser()
  } catch {
    // Account service down: show the signed-out link rather than break the header.
  }
  if (!user) {
    return (
      <Link href="/signin" className={link}>
        Sign in
      </Link>
    )
  }
  const name = user.display_name ?? 'Account'
  return (
    <span className="flex min-w-0 items-center justify-end gap-1">
      <Link href="/lists" aria-label="My lists" title="My lists" className={`${THEME_TRIGGER_CLASS} shrink-0`}>
        <List aria-hidden="true" className="size-4" />
      </Link>
      <Link
        href="/account"
        aria-label={`Account: ${name}`}
        title={`Your account: ${name}`}
        className={`${THEME_TRIGGER_CLASS} shrink-0 sm:hidden`}
      >
        <UserRound aria-hidden="true" className="size-4" />
      </Link>
      <Link
        href="/account"
        data-account-name
        className={`${link} hidden min-w-0 truncate sm:block`}
        title={`Your account: ${name}`}
      >
        <span className="sr-only">Account: </span>
        {name}
      </Link>
    </span>
  )
}
