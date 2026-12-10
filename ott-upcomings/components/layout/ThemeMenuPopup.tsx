'use client'

import { useEffect, useRef } from 'react'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuRadioGroup,
  DropdownMenuRadioItem,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { setChoice, type ThemeChoice } from '@/lib/theme'
import { THEME_CHOICES, THEME_TRIGGER_CLASS } from './theme-choices'

function isChoice(value: string): value is ThemeChoice {
  return Object.hasOwn(THEME_CHOICES, value)
}

type Props = { choice: ThemeChoice; open: boolean; onOpenChange: (open: boolean) => void }

/** The Radix menu behind the header theme trigger; loaded the first time it opens. */
export function ThemeMenuPopup({ choice, open, onOpenChange }: Props) {
  const content = useRef<HTMLDivElement>(null)
  const current = THEME_CHOICES[choice]

  // Start on the current choice, so arrows move relative to it.
  useEffect(() => {
    if (!open) return
    const frame = requestAnimationFrame(() =>
      content.current?.querySelector<HTMLElement>('[role="menuitemradio"][aria-checked="true"]')?.focus(),
    )
    return () => cancelAnimationFrame(frame)
  }, [open])

  return (
    // Non-modal: a modal menu locks scrolling with an injected <style>, which the CSP blocks.
    <DropdownMenu modal={false} open={open} onOpenChange={onOpenChange}>
      <DropdownMenuTrigger aria-label="Theme" title={`Theme: ${current.label}`} className={THEME_TRIGGER_CLASS}>
        <current.Icon aria-hidden="true" className="size-4" />
      </DropdownMenuTrigger>
      <DropdownMenuContent ref={content} align="end">
        <DropdownMenuRadioGroup value={choice} onValueChange={(v) => isChoice(v) && setChoice(v)}>
          {Object.entries(THEME_CHOICES).map(([value, { label, Icon }]) => (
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
