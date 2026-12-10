'use client'

import { MoreHorizontal } from 'lucide-react'
import { useRouter } from 'next/navigation'
import { useRef, useState, type KeyboardEvent } from 'react'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogClose,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogTitle,
} from '@/components/ui/dialog'
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from '@/components/ui/dropdown-menu'
import { api } from '@/lib/auth/client'
import type { ListInfo } from '@/lib/watchlist/types'
import { MAX_LIST_NAME } from './NewListForm'

/**
 * The list's heading with a "List options" menu. Rename edits the heading in
 * place: Enter saves, Escape or leaving the field cancels, and a refused name
 * stays open with the message. Delete asks first and is not offered for the
 * default list.
 */
export function ListHeader({ list }: { list: ListInfo }) {
  const router = useRouter()
  const [name, setName] = useState(list.name)
  const [editing, setEditing] = useState(false)
  const [draft, setDraft] = useState(list.name)
  const [renameError, setRenameError] = useState<string | null>(null)
  const [deleting, setDeleting] = useState(false)
  const [deleteError, setDeleteError] = useState<string | null>(null)
  const busy = useRef(false)
  const trigger = useRef<HTMLButtonElement>(null)
  /** Where focus goes when the menu closes: the rename field, the delete dialog, or back to the trigger. */
  const focusAfterMenu = useRef<'rename' | 'dialog' | null>(null)
  const input = useRef<HTMLInputElement>(null)

  const startRename = () => {
    focusAfterMenu.current = 'rename'
    setDraft(name)
    setRenameError(null)
    setEditing(true)
  }

  const stopRename = () => {
    setEditing(false)
    setRenameError(null)
    trigger.current?.focus()
  }

  const save = async () => {
    const next = draft.trim()
    if (next === '' || next === name) return stopRename()
    busy.current = true
    const res = await api('PATCH', `/api/lists/${list.id}`, { name: next })
    busy.current = false
    if (!res.ok) return setRenameError(res.error)
    setName(next)
    stopRename()
    router.refresh()
  }

  const onKeyDown = (event: KeyboardEvent<HTMLInputElement>) => {
    if (event.key === 'Enter') {
      event.preventDefault()
      void save()
    } else if (event.key === 'Escape') {
      event.preventDefault()
      stopRename()
    }
  }

  const remove = async () => {
    const res = await api('DELETE', `/api/lists/${list.id}`)
    if (!res.ok) return setDeleteError(res.error)
    router.push('/lists')
    router.refresh()
  }

  return (
    <div className="flex min-w-0 items-center gap-2">
      {editing ? (
        <div className="grid min-w-0 flex-1 gap-1">
          <label className="sr-only" htmlFor="list-rename">
            List name
          </label>
          <input
            id="list-rename"
            ref={input}
            className="h-12 min-w-0 rounded-md border border-border bg-background px-3 text-2xl font-bold tracking-tight focus-visible:outline-2 focus-visible:outline-ring"
            value={draft}
            maxLength={MAX_LIST_NAME}
            aria-invalid={renameError ? true : undefined}
            aria-describedby={renameError ? 'list-rename-error' : 'list-rename-hint'}
            onChange={(e) => setDraft(e.target.value)}
            onKeyDown={onKeyDown}
            onBlur={() => {
              if (!busy.current && !renameError) stopRename()
            }}
          />
          {renameError ? (
            <p id="list-rename-error" role="alert" className="text-sm text-destructive">
              {renameError}
            </p>
          ) : (
            <p id="list-rename-hint" className="text-xs text-muted-foreground">
              Enter to save, Escape to cancel
            </p>
          )}
        </div>
      ) : (
        <h1 className="min-w-0 truncate text-3xl font-bold tracking-tight">{name}</h1>
      )}
      <DropdownMenu>
        <DropdownMenuTrigger asChild>
          <Button ref={trigger} variant="ghost" size="icon-lg" aria-label="List options">
            <MoreHorizontal aria-hidden="true" className="size-5" />
          </Button>
        </DropdownMenuTrigger>
        <DropdownMenuContent
          align="start"
          onCloseAutoFocus={(e) => {
            const target = focusAfterMenu.current
            focusAfterMenu.current = null
            if (!target) return
            e.preventDefault()
            if (target === 'rename') {
              input.current?.focus()
              input.current?.select()
            }
          }}
        >
          <DropdownMenuItem onSelect={startRename}>Rename</DropdownMenuItem>
          {!list.is_default && (
            <DropdownMenuItem
              className="text-destructive focus:text-destructive"
              onSelect={() => {
                focusAfterMenu.current = 'dialog'
                setDeleting(true)
              }}
            >
              Delete list
            </DropdownMenuItem>
          )}
        </DropdownMenuContent>
      </DropdownMenu>
      {!list.is_default && (
        <Dialog
          open={deleting}
          onOpenChange={(open) => {
            setDeleting(open)
            setDeleteError(null)
          }}
        >
          <DialogContent
            onCloseAutoFocus={(e) => {
              e.preventDefault()
              trigger.current?.focus()
            }}
          >
            <DialogTitle>Delete &ldquo;{name}&rdquo;?</DialogTitle>
            <DialogDescription>
              Its {list.item_count} {list.item_count === 1 ? 'title is' : 'titles are'} removed from this list.
              Reminders stay for titles that are on another of your lists.
            </DialogDescription>
            {deleteError && (
              <p role="alert" className="text-sm text-destructive">
                {deleteError}
              </p>
            )}
            <DialogFooter>
              <DialogClose asChild>
                <Button variant="outline">Cancel</Button>
              </DialogClose>
              <Button variant="destructive" onClick={() => void remove()}>
                Delete
              </Button>
            </DialogFooter>
          </DialogContent>
        </Dialog>
      )}
    </div>
  )
}
