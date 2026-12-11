import Link from 'next/link'

interface PaginationProps {
  page: number
  pages: number
  /** The URL of a page number. */
  hrefFor: (page: number) => string
  label: string
  linkClassName: string
  /** Scroll to the top on navigation; the calendar keeps its place. */
  scroll?: boolean
}

/** Previous, "Page n of m" and Next links; nothing when there is only one page. */
export function Pagination({ page, pages, hrefFor, label, linkClassName, scroll }: PaginationProps) {
  if (pages <= 1) return null
  return (
    <nav aria-label={label} className="flex items-center justify-center gap-4">
      {page > 1 && (
        <Link href={hrefFor(page - 1)} className={linkClassName} rel="prev" scroll={scroll}>
          Previous
        </Link>
      )}
      <span className="text-sm text-muted-foreground" aria-current="page">
        Page {page} of {pages}
      </span>
      {page < pages && (
        <Link href={hrefFor(page + 1)} className={linkClassName} rel="next" scroll={scroll}>
          Next
        </Link>
      )}
    </nav>
  )
}
