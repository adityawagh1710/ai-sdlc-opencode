import { ExternalLink } from './ExternalLink'

export const TMDB_NOTICE = 'This product uses the TMDB API but is not endorsed or certified by TMDB.'

const linkClass =
  'underline underline-offset-2 hover:text-foreground focus-visible:outline-2 focus-visible:outline-ring'

// Attribution carries the wording each free data provider requires. Watchmode
// is credited only when the server has a key; the key's value never leaves it.
export function Attribution({ watchmode }: { watchmode: boolean }) {
  return (
    <div className="grid gap-1 text-xs text-muted-foreground">
      <p>
        {TMDB_NOTICE}{' '}
        <ExternalLink href="https://www.themoviedb.org/" kind="attribution" className={linkClass}>
          themoviedb.org
        </ExternalLink>
      </p>
      <p>
        Streaming availability data provided by{' '}
        <ExternalLink href="https://www.justwatch.com/" kind="attribution" className={linkClass}>
          JustWatch
        </ExternalLink>
        .
      </p>
      {watchmode && (
        <p>
          Streaming data powered by{' '}
          <ExternalLink href="https://www.watchmode.com/" kind="attribution" className={linkClass}>
            Watchmode
          </ExternalLink>
          .
        </p>
      )}
    </div>
  )
}
