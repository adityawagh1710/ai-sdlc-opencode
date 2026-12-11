'use client'

import { ListPlus } from 'lucide-react'
import Link from 'next/link'
import { useEffect, useLayoutEffect, useRef, useState } from 'react'
import { createPortal } from 'react-dom'
import {
  DropdownMenu,
  DropdownMenuCheckboxItem,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { api } from '@/lib/auth/client'
import { setTitleLists } from '@/lib/watchlist/store'
import type { ListInfo } from '@/lib/watchlist/types'
import { cn } from 'cn'
import { watchlistButtonClass } from './button-style'

type Props = {
  titleId: number
  label: string
  className?: string
  open: boolean
  onOpenChange: (open: boolean) => void
}

/** Pushes one title's list membership, and any failure message, into the shared store so bookmarks stay in step. */
function syncStore(titleId: number, lists: readonly ListInfo[], message: string | null = null) {
  setTitleLists(
    titleId,
    lists.some((l) => l.is_default && l.contains),
    lists.some((l) => !l.is_default && l.contains),
    message,
  )
}

/**
 * The Radix menu behind the "Save to list..." trigger; loaded the first time it
 * opens. Each list is a checkbox, saved at once and rolled back with a toast if
 * the API refuses.
 */
export function SaveToListMenu({ titleId, label, className, open, onOpenChange }: Props) {
  const content = useRef<HTMLDivElement>(null)
  const [lists, setLists] = useState<ListInfo[] | null>(null)
  const latest = useRef<ListInfo[] | null>(null)
  const [failed, setFailed] = useState(false)

  useEffect(() => {
    if (!open) return
    let live = true
    void api<{ lists: ListInfo[] }>('GET', `/api/lists?title_id=${titleId}`).then((res) => {
      if (!live) return
      setFailed(!res.ok)
      if (!res.ok) return
      latest.current = res.data.lists
      setLists(res.data.lists)
      syncStore(titleId, res.data.lists)
    })
    return () => {
      live = false
    }
  }, [open, titleId])

  useEffect(() => {
    if (!open || !lists) return
    const frame = requestAnimationFrame(() =>
      content.current?.querySelector<HTMLElement>('[role="menuitemcheckbox"]')?.focus(),
    )
    return () => cancelAnimationFrame(frame)
  }, [open, lists])

  /** Sets one list's box from the latest lists, so overlapping toggles never undo each other. */
  const mark = (list: ListInfo, on: boolean, message: string | null = null) => {
    const next = (latest.current ?? []).map((l) => (l.id === list.id ? { ...l, contains: on } : l))
    latest.current = next
    setLists(next)
    syncStore(titleId, next, message)
  }

  const toggle = async (list: ListInfo, checked: boolean) => {
    mark(list, checked)
    const path = `/api/lists/${list.id}/items/${titleId}`
    const res = checked ? await api('PUT', path) : await api('DELETE', path)
    if (!res.ok) mark(list, !checked, `Couldn't update "${list.name}". ${res.error}`)
  }

  return (
    // Non-modal: a modal menu locks scrolling with an injected <style>, which the CSP blocks.
    <DropdownMenu modal={false} open={open} onOpenChange={onOpenChange}>
      <DropdownMenuTrigger
        aria-label={label}
        title={label}
        data-save-to-list={titleId}
        className={cn(watchlistButtonClass('icon', false), className)}
      >
        <ListPlus aria-hidden="true" className="size-5" />
      </DropdownMenuTrigger>
      <DropdownMenuContent ref={content} align="end" className="w-60">
        <DropdownMenuLabel>Save to list</DropdownMenuLabel>
        {failed && <p className="px-2 py-1.5 text-sm">Couldn&apos;t load your lists.</p>}
        {!lists && !failed && <p className="px-2 py-1.5 text-sm text-muted-foreground">Loading your lists…</p>}
        {lists?.map((list) => (
          <DropdownMenuCheckboxItem
            key={list.id}
            checked={list.contains ?? false}
            onSelect={(event) => event.preventDefault()}
            onCheckedChange={(checked) => void toggle(list, checked === true)}
          >
            <span className="truncate">{list.name}</span>
          </DropdownMenuCheckboxItem>
        ))}
        <DropdownMenuSeparator />
        <DropdownMenuItem asChild>
          <Link href="/lists">Manage lists</Link>
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  )
}

type PortalProps = { trigger: HTMLElement; titleId: number; label: string }

/**
 * Mounts an open menu beside the server-rendered trigger and hides that trigger
 * in the same commit, so the Radix trigger takes its place with no visible swap.
 * Unmounting shows the plain trigger again.
 */
export function SaveToListPortal({ trigger, titleId, label }: PortalProps) {
  const [open, setOpen] = useState(true)
  useLayoutEffect(() => {
    trigger.setAttribute('hidden', '')
    return () => {
      trigger.removeAttribute('hidden')
    }
  }, [trigger])
  const host = trigger.parentElement
  if (!host) return null
  return createPortal(<SaveToListMenu titleId={titleId} label={label} open={open} onOpenChange={setOpen} />, host)
}
