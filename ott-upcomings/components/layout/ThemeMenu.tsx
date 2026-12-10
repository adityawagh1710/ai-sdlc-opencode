'use client'

import { Monitor, Moon, Sun, type LucideIcon } from 'lucide-react'
import { useEffect, useSyncExternalStore } from 'react'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuRadioGroup,
  DropdownMenuRadioItem,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { readChoice, setChoice, subscribeTheme, watchDeviceTheme, type ThemeChoice } from '@/lib/theme'

const CHOICES: Record<ThemeChoice, { label: string; Icon: LucideIcon }> = {
  light: { label: 'Light', Icon: Sun },
  dark: { label: 'Dark', Icon: Moon },
  system: { label: 'System', Icon: Monitor },
}

function isChoice(value: string): value is ThemeChoice {
  return Object.hasOwn(CHOICES, value)
}

/** Header menu to pick Light, Dark or System; the trigger icon shows the current choice. */
export function ThemeMenu() {
  const choice = useSyncExternalStore<ThemeChoice>(subscribeTheme, readChoice, () => 'system')
  useEffect(() => watchDeviceTheme(), [])
  const current = CHOICES[choice]
  return (
    // Non-modal: a modal menu locks scrolling with an injected <style>, which the CSP blocks.
    <DropdownMenu modal={false}>
      <DropdownMenuTrigger
        aria-label="Theme"
        title={`Theme: ${current.label}`}
        className="grid size-10 place-items-center rounded-full border border-border text-foreground transition-transform hover:-translate-y-0.5 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring motion-reduce:transition-none motion-reduce:hover:translate-y-0"
      >
        <current.Icon aria-hidden="true" className="size-4" />
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end">
        <DropdownMenuRadioGroup value={choice} onValueChange={(v) => isChoice(v) && setChoice(v)}>
          {Object.entries(CHOICES).map(([value, { label, Icon }]) => (
            <DropdownMenuRadioItem key={value} value={value}>
              <Icon aria-hidden="true" className="size-4" />
              {label}
            </DropdownMenuRadioItem>
          ))}
        </DropdownMenuRadioGroup>
      </DropdownMenuContent>
    </DropdownMenu>
  )
}
