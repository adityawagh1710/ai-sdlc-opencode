'use client'

import { useEffect } from 'react'

export const SITE_HEADER_ID = 'site-header'

/** Publishes the site header's height as --header-h on <html>, so sticky bars sit just below it at every width. */
export function HeaderHeight() {
  useEffect(() => {
    const header = document.getElementById(SITE_HEADER_ID)
    if (!header) return
    let published = -1
    const publish = () => {
      const height = header.offsetHeight
      if (height === published) return
      published = height
      document.documentElement.style.setProperty('--header-h', `${height}px`)
    }
    publish()
    if (typeof ResizeObserver === 'undefined') return
    const observer = new ResizeObserver(publish)
    observer.observe(header)
    return () => observer.disconnect()
  }, [])
  return null
}
