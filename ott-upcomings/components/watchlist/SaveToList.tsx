'use client'

import { ListPlus } from 'lucide-react'
import { useState, type KeyboardEvent } from 'react'
import { goToSignIn } from '@/lib/return-path'
import { useWatchlist } from '@/lib/watchlist/store'
import { cn } from 'cn'
import { watchlistButtonClass } from './button-style'
import type { SaveToListMenu as Menu } from './SaveToListMenu'

type MenuComponent = typeof Menu

const loadMenu = () => import('./SaveToListMenu').then((m) => m.SaveToListMenu)

export interface SaveToListProps {
  titleId: number
  titleName: string
  className?: string
}

/**
 * "Save to list..." control beside the watchlist button. It paints as a plain
 * button and loads the Radix menu only when first opened, so catalog pages
 * don't ship the picker code up front.
 */
export function SaveToList({ titleId, titleName, className }: SaveToListProps) {
  const { status } = useWatchlist()
  const [MenuPopup, setMenuPopup] = useState<MenuComponent | null>(null)
  const [open, setOpen] = useState(false)
  const label = `Save ${titleName} to a list`

  if (MenuPopup)
    return <MenuPopup titleId={titleId} label={label} className={className} open={open} onOpenChange={setOpen} />

  const openMenu = () => {
    if (status === 'signed-out') return goToSignIn()
    void loadMenu().then((component) => {
      setMenuPopup(() => component)
      setOpen(true)
    })
  }
  const onKeyDown = (event: KeyboardEvent) => {
    if (event.key !== 'ArrowDown') return
    event.preventDefault()
    openMenu()
  }
  return (
    <button
      type="button"
      aria-label={label}
      aria-haspopup="menu"
      aria-expanded={false}
      title={label}
      data-save-to-list={titleId}
      className={cn(watchlistButtonClass('icon', false), className)}
      onPointerEnter={() => void loadMenu()}
      onFocus={() => void loadMenu()}
      onClick={openMenu}
      onKeyDown={onKeyDown}
    >
      <ListPlus aria-hidden="true" className="size-5" />
    </button>
  )
}
