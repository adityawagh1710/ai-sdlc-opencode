'use client'

import { LazyMotion, m, MotionConfig, type Variants } from 'motion/react'
import type { ReactNode } from 'react'
import { usePrefersReducedMotion } from './usePrefersReducedMotion'

// Motion animates only transform and opacity. Entry starts at partial opacity,
// never 0, so server-rendered posters still count for LCP before hydration.
export const itemVariants: Variants = {
  hidden: { opacity: 0.4, y: 16 },
  show: { opacity: 1, y: 0, transition: { duration: 0.32, ease: [0.16, 1, 0.3, 1] } },
}
export const listVariants: Variants = {
  hidden: {},
  show: { transition: { staggerChildren: 0.04 } },
}
export const HOVER_LIFT = { y: -4, scale: 1.02 }

// Animation features load in a separate chunk after hydration, keeping them out
// of first-load JS; until they arrive, cards hold their server-rendered start pose.
const loadFeatures = () => import('./features').then((mod) => mod.default)

export function MotionProvider({ children }: { children: ReactNode }) {
  return (
    <LazyMotion features={loadFeatures} strict>
      <MotionConfig reducedMotion="user">{children}</MotionConfig>
    </LazyMotion>
  )
}

interface WrapperProps {
  children: ReactNode
  className?: string
}

export function StaggerList({ children, className }: WrapperProps) {
  if (usePrefersReducedMotion()) return <ul className={className}>{children}</ul>
  return (
    <m.ul className={className} variants={listVariants} initial="hidden" animate="show">
      {children}
    </m.ul>
  )
}

export function StaggerItem({ children, className }: WrapperProps) {
  if (usePrefersReducedMotion()) return <li className={className}>{children}</li>
  return (
    <m.li data-motion="" className={className} variants={itemVariants} whileHover={HOVER_LIFT}>
      {children}
    </m.li>
  )
}

export function FadeIn({ children, className }: WrapperProps) {
  if (usePrefersReducedMotion()) return <div className={className}>{children}</div>
  return (
    <m.div
      data-motion=""
      className={className}
      initial={{ opacity: 0.4 }}
      animate={{ opacity: 1 }}
      transition={{ duration: 0.24 }}
    >
      {children}
    </m.div>
  )
}
