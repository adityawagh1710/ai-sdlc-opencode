'use client'

import { lazy, Suspense, useEffect, useState } from 'react'

const loadMenu = () => import('./SaveToListMenu')
const SaveToListPortal = lazy(() => loadMenu().then((m) => ({ default: m.SaveToListPortal })))

interface Active {
  key: number
  trigger: HTMLElement
  titleId: number
  label: string
}

/** The idle server-rendered trigger an event came from, if any. */
function idleTrigger(target: EventTarget | null): HTMLElement | null {
  return target instanceof Element ? target.closest<HTMLElement>('[data-save-to-list][data-idle]') : null
}

/**
 * One page-wide listener for the "Save to list..." triggers. On the first click
 * or ArrowDown on a trigger it loads the picker and mounts it in that trigger's
 * place, so catalog pages run no picker code until someone uses one. Hovering or
 * focusing a trigger only warms the module.
 */
export function SaveToListActivator() {
  const [active, setActive] = useState<Active | null>(null)

  useEffect(() => {
    let next = 0
    const activate = (trigger: HTMLElement) =>
      setActive({
        key: ++next,
        trigger,
        titleId: Number(trigger.dataset.saveToList),
        label: trigger.getAttribute('aria-label') ?? '',
      })
    const onClick = (event: MouseEvent) => {
      const trigger = idleTrigger(event.target)
      if (trigger) activate(trigger)
    }
    const onKeyDown = (event: KeyboardEvent) => {
      const trigger = event.key === 'ArrowDown' ? idleTrigger(event.target) : null
      if (!trigger) return
      event.preventDefault()
      activate(trigger)
    }
    const warm = (event: Event) => {
      if (idleTrigger(event.target)) void loadMenu()
    }
    document.addEventListener('click', onClick)
    document.addEventListener('keydown', onKeyDown)
    document.addEventListener('pointerover', warm)
    document.addEventListener('focusin', warm)
    return () => {
      document.removeEventListener('click', onClick)
      document.removeEventListener('keydown', onKeyDown)
      document.removeEventListener('pointerover', warm)
      document.removeEventListener('focusin', warm)
    }
  }, [])

  if (!active) return null
  return (
    <Suspense fallback={null}>
      <SaveToListPortal key={active.key} trigger={active.trigger} titleId={active.titleId} label={active.label} />
    </Suspense>
  )
}
