'use client'

import { useEffect, useState, useSyncExternalStore, type KeyboardEvent } from 'react'
import { readChoice, subscribeTheme, watchDeviceTheme, type ThemeChoice } from '@/lib/theme'
import { THEME_CHOICES, THEME_TRIGGER_CLASS } from './theme-choices'
import type { ThemeMenuPopup as Popup } from './ThemeMenuPopup'

type PopupComponent = typeof Popup

const loadPopup = () => import('./ThemeMenuPopup').then((m) => m.ThemeMenuPopup)

/**
 * Header theme control. It paints as a plain button and loads the Radix menu
 * only when first opened, so pages don't ship the menu code up front.
 */
export function ThemeMenu() {
  const choice = useSyncExternalStore<ThemeChoice>(subscribeTheme, readChoice, () => 'system')
  const [MenuPopup, setMenuPopup] = useState<PopupComponent | null>(null)
  const [open, setOpen] = useState(false)
  useEffect(() => watchDeviceTheme(), [])

  if (MenuPopup) return <MenuPopup choice={choice} open={open} onOpenChange={setOpen} />

  const openMenu = () =>
    void loadPopup().then((component) => {
      setMenuPopup(() => component)
      setOpen(true)
    })
  const onKeyDown = (event: KeyboardEvent) => {
    if (event.key !== 'ArrowDown') return
    event.preventDefault()
    openMenu()
  }
  const current = THEME_CHOICES[choice]
  return (
    <button
      type="button"
      aria-label="Theme"
      aria-haspopup="menu"
      aria-expanded={false}
      title={`Theme: ${current.label}`}
      className={THEME_TRIGGER_CLASS}
      onPointerEnter={() => void loadPopup()}
      onFocus={() => void loadPopup()}
      onClick={openMenu}
      onKeyDown={onKeyDown}
    >
      <current.Icon aria-hidden="true" className="size-4" />
    </button>
  )
}
