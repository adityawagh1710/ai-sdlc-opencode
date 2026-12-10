'use client'

import { useRouter } from 'next/navigation'
import { useState } from 'react'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogClose,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogTitle,
  DialogTrigger,
} from '@/components/ui/dialog'
import { api } from '@/lib/auth/client'
import type { ListInfo } from '@/lib/watchlist/types'
import { ListNameForm } from './NewListForm'

/**
 * Rename and delete for one list. Delete asks for confirmation first and is
 * not offered for the default list.
 */
export function ListActions({ list }: { list: ListInfo }) {
  const router = useRouter()
  const [error, setError] = useState<string | null>(null)

  const rename = async (name: string) => {
    const res = await api('PATCH', `/api/lists/${list.id}`, { name })
    if (!res.ok) return res.error
    router.refresh()
    return null
  }

  const remove = async () => {
    const res = await api('DELETE', `/api/lists/${list.id}`)
    if (!res.ok) return setError(res.error)
    router.push('/lists')
    router.refresh()
  }

  return (
    <div className="grid gap-4">
      <ListNameForm action="Rename" label="List name" initial={list.name} submit={rename} />
      {!list.is_default && (
        <Dialog>
          <DialogTrigger asChild>
            <Button variant="destructive" className="justify-self-start">
              Delete list
            </Button>
          </DialogTrigger>
          <DialogContent>
            <DialogTitle>Delete &ldquo;{list.name}&rdquo;?</DialogTitle>
            <DialogDescription>
              Its {list.item_count} {list.item_count === 1 ? 'title is' : 'titles are'} removed from this list.
              Reminders stay for titles that are on another of your lists.
            </DialogDescription>
            {error && (
              <p role="alert" className="text-sm text-destructive">
                {error}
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

/** Removes one title from a list and refreshes the page. */
export function RemoveFromList({ listId, titleId, titleName }: { listId: number; titleId: number; titleName: string }) {
  const router = useRouter()
  const [error, setError] = useState<string | null>(null)
  const remove = async () => {
    const res = await api('DELETE', `/api/lists/${listId}/items/${titleId}`)
    if (!res.ok) return setError(res.error)
    router.refresh()
  }
  return (
    <div className="grid gap-1">
      <Button
        variant="outline"
        size="sm"
        onClick={() => void remove()}
        aria-label={`Remove ${titleName} from this list`}
      >
        Remove from list
      </Button>
      {error && (
        <p role="alert" className="text-xs text-destructive">
          {error}
        </p>
      )}
    </div>
  )
}
