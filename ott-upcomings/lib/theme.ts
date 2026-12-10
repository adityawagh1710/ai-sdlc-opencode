/** The theme the page is painted in. */
export type Theme = 'dark' | 'light'

/** What the user picked: a fixed theme, or follow the device. */
export type ThemeChoice = Theme | 'system'

export const THEME_KEY = 'theme'

export const LIGHT_SCHEME_QUERY = '(prefers-color-scheme: light)'

// Runs inline in <head> (with the request nonce) before first paint. A saved
// light or dark choice wins; anything else, including blocked storage, follows
// the device. React renders <script> text raw, so no dangerouslySetInnerHTML is needed.
export const THEME_INIT_SCRIPT = `try{var s;try{s=localStorage.getItem('${THEME_KEY}')}catch(e){}var t=s==='light'||s==='dark'?s:matchMedia('${LIGHT_SCHEME_QUERY}').matches?'light':'dark';if(t==='light')document.documentElement.classList.replace('dark','light')}catch(e){}`

const listeners = new Set<() => void>()

// The choice made on this page view. It keeps a Light or Dark pick working
// for the rest of the view when storage is blocked.
let pageChoice: ThemeChoice | null = null

function isTheme(value: unknown): value is Theme {
  return value === 'light' || value === 'dark'
}

function storedChoice(): ThemeChoice {
  try {
    const saved = localStorage.getItem(THEME_KEY)
    return isTheme(saved) ? saved : 'system'
  } catch {
    return 'system'
  }
}

/** The user's choice: this page view's pick, else the saved one, else System. */
export function readChoice(): ThemeChoice {
  return pageChoice ?? storedChoice()
}

/** The theme the root element is painted in right now. */
export function readResolved(): Theme {
  return document.documentElement.classList.contains('light') ? 'light' : 'dark'
}

/** The device appearance; dark when the browser can't tell. */
export function deviceTheme(): Theme {
  return typeof matchMedia === 'function' && matchMedia(LIGHT_SCHEME_QUERY).matches ? 'light' : 'dark'
}

export function resolveTheme(choice: ThemeChoice): Theme {
  return choice === 'system' ? deviceTheme() : choice
}

function paint(theme: Theme): void {
  const root = document.documentElement.classList
  root.remove('dark', 'light')
  root.add(theme)
}

function notify(): void {
  for (const listener of listeners) listener()
}

export function subscribeTheme(listener: () => void): () => void {
  listeners.add(listener)
  return () => listeners.delete(listener)
}

/**
 * Applies a choice: Light or Dark is saved, System clears the saved value.
 * Storage failures (private mode, quota) still switch the theme for this page view.
 */
export function setChoice(choice: ThemeChoice): void {
  pageChoice = choice
  try {
    if (choice === 'system') localStorage.removeItem(THEME_KEY)
    else localStorage.setItem(THEME_KEY, choice)
  } catch {
    // Not persisted; the next load follows the device.
  }
  paint(resolveTheme(choice))
  notify()
}

/**
 * Repaints when the device appearance changes while the choice is System,
 * starting with any change made since the pre-paint script ran.
 * Returns a cleanup that stops listening.
 */
export function watchDeviceTheme(): () => void {
  if (typeof matchMedia !== 'function') return () => {}
  const query = matchMedia(LIGHT_SCHEME_QUERY)
  const onChange = () => {
    if (readChoice() !== 'system' || readResolved() === deviceTheme()) return
    paint(deviceTheme())
    notify()
  }
  // The device may have changed between the pre-paint script and now.
  onChange()
  query.addEventListener('change', onChange)
  return () => query.removeEventListener('change', onChange)
}
