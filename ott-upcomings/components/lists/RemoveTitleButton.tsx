'use client'

import { Trash2 } from 'lucide-react'
import { useRemovals } from './ListRemovals'

/** The list page's remove control for one title; removal waits for the Undo window. */
export function RemoveTitleButton({
  titleId,
  titleName,
  listName,
}: {
  titleId: number
  titleName: string
  listName: string
}) {
  const { remove } = useRemovals()
  const label = `Remove ${titleName} from ${listName}`
  return (
    <button
      type="button"
      aria-label={label}
      title={label}
      onClick={() => remove(titleId, titleName)}
      className="grid size-10 place-items-center rounded-full border border-border bg-background/85 text-foreground shadow-sm backdrop-blur hover:border-destructive hover:text-destructive focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
    >
      <Trash2 aria-hidden="true" className="size-4" />
    </button>
  )
}
