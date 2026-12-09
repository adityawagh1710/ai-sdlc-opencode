export type Theme = 'dark' | 'light'

export const THEME_KEY = 'theme'

// Runs inline in <head> (with the request nonce) before first paint. React
// renders <script> text raw, so no dangerouslySetInnerHTML is needed.
export const THEME_INIT_SCRIPT = `try{if(localStorage.getItem('${THEME_KEY}')==='light')document.documentElement.classList.replace('dark','light')}catch{}`

const listeners = new Set<() => void>()

export function readTheme(): Theme {
  return document.documentElement.classList.contains('light') ? 'light' : 'dark'
}

export function subscribeTheme(listener: () => void): () => void {
  listeners.add(listener)
  return () => listeners.delete(listener)
}

// applyTheme swaps the root class and persists the choice. Storage failures
// (private mode, quota) still switch the theme for this page view.
export function applyTheme(theme: Theme): void {
  const root = document.documentElement.classList
  root.remove('dark', 'light')
  root.add(theme)
  try {
    localStorage.setItem(THEME_KEY, theme)
  } catch {
    // Not persisted; the theme still applies until reload.
  }
  for (const l of listeners) l()
}
