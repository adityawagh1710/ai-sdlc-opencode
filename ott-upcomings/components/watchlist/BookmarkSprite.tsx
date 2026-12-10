/** Id of the bookmark symbol that signed-out watchlist links draw with `<use>`. */
export const BOOKMARK_SYMBOL_ID = 'watchlist-bookmark'

/**
 * The bookmark icon defined once per page (lucide's Bookmark path), so each
 * signed-out card link references it instead of carrying its own copy. Always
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
    </svg>
  )
}
