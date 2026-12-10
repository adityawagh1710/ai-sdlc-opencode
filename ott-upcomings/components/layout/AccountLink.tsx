import Link from 'next/link'
import { currentUser } from '@/lib/auth/server'

const link =
  'rounded-md px-3 py-2 text-sm font-medium text-muted-foreground hover:text-foreground focus-visible:outline-2 focus-visible:outline-ring'

/** "Sign in", or the signed-in user's account link. Streams in; the caller reserves its width. */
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
  return (
    <span className="flex min-w-0 items-center">
      <Link href="/lists" className={`${link} shrink-0`}>
        My lists
      </Link>
      <Link href="/account" className={`${link} block truncate`} title="Your account">
        <span className="sr-only">Account: </span>
        {user.display_name ?? 'Account'}
      </Link>
    </span>
  )
}
