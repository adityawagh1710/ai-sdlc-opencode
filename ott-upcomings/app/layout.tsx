import type { Metadata } from 'next'
import type { ReactNode } from 'react'
import './globals.css'

export const metadata: Metadata = {
  title: 'OTT Upcoming Releases Tracker',
  description: 'Upcoming OTT releases in India across Netflix, Prime Video, JioHotstar, SonyLIV, Zee5 and more.',
}

export default function RootLayout({ children }: { children: ReactNode }) {
  return (
    <html lang="en">
      <body>{children}</body>
    </html>
  )
}
