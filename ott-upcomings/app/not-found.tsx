import { SearchX } from 'lucide-react'
import Link from 'next/link'
import { StatePanel } from '@/components/catalog/States'

export default function NotFound() {
  return (
    <main className="px-gutter py-16">
      <StatePanel
        icon={<SearchX aria-hidden="true" className="size-8 text-signal-ink" />}
        title="We couldn't find that title"
      >
        <p className="text-muted-foreground">It may have been removed, or the link is mistyped.</p>
        <Link
          href="/browse"
          className="justify-self-center rounded-full bg-primary px-5 py-2 font-semibold text-primary-foreground hover:opacity-90 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
        >
          Browse releases
        </Link>
      </StatePanel>
    </main>
  )
}
