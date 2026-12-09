import type { ReactNode } from 'react'
import { safeLink, type LinkKind } from '@/lib/safe-link'

export function ExternalLink({
  href,
  kind,
  children,
  className,
}: {
  href: string | null
  kind: LinkKind
  children: ReactNode
  className?: string
}) {
  const url = safeLink(href, kind)
  if (!url) return null
  return (
    <a href={url} className={className} target="_blank" rel="noopener noreferrer">
      {children}
    </a>
  )
}
