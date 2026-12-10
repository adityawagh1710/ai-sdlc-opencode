import { ListPlus } from 'lucide-react'
import { watchlistButtonClass } from './button-style'

interface Props {
  titleId: number
  titleName: string
}

/**
 * Server-rendered "Save to list..." button for signed-in visitors. It costs no
 * client JavaScript on load: one document listener (SaveToListActivator) loads
 * the picker and swaps it in on the first click or ArrowDown.
 */
export function SaveToListTrigger({ titleId, titleName }: Props) {
  const label = `Save ${titleName} to a list`
  return (
    <button
      type="button"
      aria-label={label}
      aria-haspopup="menu"
      aria-expanded={false}
      title={label}
      data-save-to-list={titleId}
      data-idle=""
      className={watchlistButtonClass('icon', false)}
    >
      <ListPlus aria-hidden="true" className="size-5" />
    </button>
  )
}
