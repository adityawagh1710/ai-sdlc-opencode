import { ExternalLink as LinkIcon } from 'lucide-react'
import { SOURCE_LABEL, type Release } from '@/app/_preview/types'
import { ExternalLink } from './ExternalLink'

export function sourceName(source: string): string {
  return SOURCE_LABEL[source] ?? source
}

// alsoReportedBy lists the other contributing sources, in the API's order.
export function alsoReportedBy(release: Pick<Release, 'source' | 'sources'>): string[] {
  return (release.sources ?? []).filter((s) => s !== release.source).map(sourceName)
}

// SourceLabel says, in text, where a release's date came from. Curated dates
// link to their public reference when it is a safe, allow-listed URL.
export function SourceLabel({ release }: { release: Release }) {
  const others = alsoReportedBy(release)
  return (
    <p className="flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-muted-foreground">
      <span>
        Date from <strong className="font-semibold text-foreground">{sourceName(release.source)}</strong>
      </span>
      {release.source === 'ours' && (
        <ExternalLink
          href={release.reference_url ?? null}
          kind="reference"
          className="inline-flex items-center gap-1 underline underline-offset-2 hover:text-foreground focus-visible:outline-2 focus-visible:outline-ring"
        >
          Reference
          <LinkIcon aria-hidden="true" className="size-3" />
          <span className="sr-only">(opens in a new tab)</span>
        </ExternalLink>
      )}
      {others.length > 0 && <span>Also reported by {others.join(', ')}</span>}
    </p>
  )
}
