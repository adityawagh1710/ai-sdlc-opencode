import { Monitor, Moon, Sun, type LucideIcon } from 'lucide-react'
import type { ThemeChoice } from '@/lib/theme'

export const THEME_CHOICES: Record<ThemeChoice, { label: string; Icon: LucideIcon }> = {
  light: { label: 'Light', Icon: Sun },
  dark: { label: 'Dark', Icon: Moon },
  system: { label: 'System', Icon: Monitor },
}

export const THEME_TRIGGER_CLASS =
  'grid size-10 place-items-center rounded-full border border-border text-foreground transition-transform hover:-translate-y-0.5 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring motion-reduce:transition-none motion-reduce:hover:translate-y-0'
