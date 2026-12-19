import type { Metadata } from 'next'
import { headers } from 'next/headers'
import Link from 'next/link'
import { connection } from 'next/server'
import { Suspense, type ReactNode } from 'react'
import { Attribution } from '@/components/catalog/Attribution'
import { AccountLink } from '@/components/layout/AccountLink'
import { HeaderHeight, SITE_HEADER_ID } from '@/components/layout/HeaderHeight'
import { LastUpdated } from '@/components/layout/LastUpdated'
import { NavProgress } from '@/components/layout/NavProgress'
import { SearchBox } from '@/components/layout/SearchBox'
import { ThemeMenu } from '@/components/layout/ThemeMenu'
import { BookmarkSprite } from '@/components/watchlist/BookmarkSprite'
import { WatchlistProvider } from '@/components/watchlist/WatchlistProvider'
import { THEME_INIT_SCRIPT } from '@/lib/theme'
import './globals.css'

export const metadata: Metadata = {
  title: { default: 'OTT Upcoming Releases Tracker', template: '%s | OTT Upcoming' },
  description: 'Upcoming OTT releases in India across Netflix, Prime Video, JioHotstar, SonyLIV, Zee5 and more.',
}

const navLink =
  'rounded-full px-3 py-2 text-sm font-medium text-muted-foreground hover:text-foreground focus-visible:outline-2 focus-visible:outline-ring'

export default async function RootLayout({ children }: { children: ReactNode }) {
  await connection()
  const nonce = (await headers()).get('x-nonce') ?? undefined
  return (
    <html lang="en" className="dark" suppressHydrationWarning>
      <head>
        <script nonce={nonce}>{THEME_INIT_SCRIPT}</script>
      </head>
      <body className="flex min-h-dvh flex-col">
        <BookmarkSprite />
        <a
          href="#main"
          className="sr-only focus:not-sr-only focus:absolute focus:left-4 focus:top-4 focus:z-50 focus:rounded focus:bg-primary focus:px-3 focus:py-2 focus:text-primary-foreground"
        >
          Skip to content
        </a>
        <HeaderHeight />
        <header
          id={SITE_HEADER_ID}
          className="sticky top-0 z-40 border-b border-border/60 bg-background/85 backdrop-blur"
        >
          <div className="mx-auto flex max-w-screen-2xl flex-wrap items-center gap-x-4 gap-y-2 px-gutter py-3">
            <Link
              href="/"
              className="text-lg font-black tracking-tight focus-visible:outline-2 focus-visible:outline-ring"
            >
              OTT <span className="text-signal-ink">Upcoming</span>
              <NavProgress />
            </Link>
            <nav aria-label="Main">
              <ul className="flex gap-1">
                <li>
                  <Link href="/" className={navLink}>
                    Home
                    <NavProgress />
                  </Link>
                </li>
                <li>
                  <Link href="/browse" className={navLink}>
                    Browse
                    <NavProgress />
                  </Link>
                </li>
                <li>
                  <Link href="/calendar" className={navLink}>
                    Calendar
                    <NavProgress />
                  </Link>
                </li>
              </ul>
            </nav>
            <div className="order-last w-full sm:order-none sm:w-auto">
              <SearchBox />
            </div>
            <div className="ml-auto flex flex-wrap items-center justify-end gap-x-2 gap-y-1 sm:gap-x-3">
              {/* Fixed box: the line streams in after first paint and must not reflow the wrapping header. */}
              <div className="w-44 text-right">
                <Suspense fallback={null}>
                  <LastUpdated />
                </Suspense>
              </div>
              <div className="w-[5.5rem] text-right sm:w-52">
                <Suspense fallback={null}>
                  <AccountLink />
                </Suspense>
              </div>
              <ThemeMenu />
            </div>
          </div>
        </header>
        <div id="main" className="flex-1">
          {children}
        </div>
        <Suspense fallback={null}>
          <WatchlistProvider />
        </Suspense>
        <footer className="mt-16 border-t border-border/60">
          <div className="mx-auto max-w-screen-2xl px-gutter py-8">
            <Attribution watchmode={Boolean(process.env.WATCHMODE_API_KEY)} />
          </div>
        </footer>
      </body>
    </html>
  )
}
