/** Id of the bookmark symbol that signed-out watchlist links draw with `<use>`. */
export const BOOKMARK_SYMBOL_ID = 'watchlist-bookmark'

/** Id of the list-plus symbol that signed-out "Save to list" links draw with `<use>`. */
export const LIST_PLUS_SYMBOL_ID = 'watchlist-list-plus'

/**
 * The bookmark and list-plus icons defined once per page (lucide's paths), so
 * each signed-out card link references them instead of carrying a copy. Always
 * rendered by the layout: signing out is a client navigation that keeps the layout.
 */
export function BookmarkSprite() {
  return (
    <svg aria-hidden="true" width="0" height="0" className="absolute">
      <symbol id={BOOKMARK_SYMBOL_ID} viewBox="0 0 24 24">
        <path
          d="M17 3a2 2 0 0 1 2 2v15a1 1 0 0 1-1.496.868l-4.512-2.578a2 2 0 0 0-1.984 0l-4.512 2.578A1 1 0 0 1 5 20V5a2 2 0 0 1 2-2z"
          fill="none"
          stroke="currentColor"
          strokeWidth="2"
          strokeLinecap="round"
          strokeLinejoin="round"
        />
      </symbol>
      <symbol
        id={LIST_PLUS_SYMBOL_ID}
        viewBox="0 0 24 24"
        fill="none"
        stroke="currentColor"
        strokeWidth="2"
        strokeLinecap="round"
        strokeLinejoin="round"
      >
        <path d="M11 12H3M16 6H3M16 18H3M18 9v6M21 12h-6" />
      </symbol>
    </svg>
  )
}
