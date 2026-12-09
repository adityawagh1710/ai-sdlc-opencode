import type { CSSProperties, ReactNode } from 'react'

// Card entry and hover motion in CSS only (see `[data-motion]` in globals.css):
// no client JavaScript, so nothing to hydrate or start per card. Animates only
// transform and opacity, and is off when the user prefers reduced motion.

interface WrapperProps {
  children: ReactNode
  className?: string
}

export function StaggerList({ children, className }: WrapperProps) {
  return <ul className={className}>{children}</ul>
}

interface StaggerItemProps extends WrapperProps {
  /** Position in the list; sets the entry delay (capped in CSS). */
  index: number
}

export function StaggerItem({ children, className, index }: StaggerItemProps) {
  return (
    <li data-motion="" className={className} style={{ '--i': index } as CSSProperties}>
      {children}
    </li>
  )
}
