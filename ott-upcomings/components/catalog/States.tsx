import { Clapperboard } from 'lucide-react'
import Link from 'next/link'
import type { ReactNode } from 'react'

interface EmptyStateProps {
  title: string
  message: string
  action?: { href: string; label: string }
}

export function EmptyState({ title, message, action }: EmptyStateProps) {
  return (
    <StatePanel icon={<Clapperboard aria-hidden="true" className="size-8 text-signal-ink" />} title={title}>
      <p className="text-muted-foreground">{message}</p>
      {action && (
        <Link
          href={action.href}
          className="justify-self-center rounded-full bg-primary px-5 py-2 font-semibold text-primary-foreground hover:opacity-90 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
        >
          {action.label}
        </Link>
      )}
    </StatePanel>
  )
}

export function StatePanel({ icon, title, children }: { icon: ReactNode; title: string; children: ReactNode }) {
  return (
    <section
      role="status"
      className="mx-auto grid max-w-md justify-items-center gap-3 rounded-[1.5rem] border border-dashed border-border p-10 text-center"
    >
      {icon}
      <h2 className="text-xl font-bold">{title}</h2>
      {children}
    </section>
  )
}
