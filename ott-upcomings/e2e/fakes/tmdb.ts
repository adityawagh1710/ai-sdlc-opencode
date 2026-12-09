// A local fake of the TMDB API for end-to-end tests. Titles are fictional and
// dated relative to today, so the sync window always contains them.
import type { IncomingMessage, ServerResponse } from 'node:http'

export interface FakeState {
  delayMs: number
}

const DAY_MS = 24 * 60 * 60 * 1000

/** YYYY-MM-DD, `offset` days from today (UTC date; fine for whole-day offsets). */
export function dayFromToday(offset: number): string {
  return new Date(Date.now() + offset * DAY_MS).toISOString().slice(0, 10)
}

function json(res: ServerResponse, status: number, body: unknown) {
  res.writeHead(status, { 'Content-Type': 'application/json' })
  res.end(JSON.stringify(body))
}

const extras = {
  credits: { cast: [{ name: 'Fake Actor One' }, { name: 'Fake Actor Two' }] },
  videos: { results: [{ key: 'e2eFakeKey1', site: 'YouTube', type: 'Trailer', official: true }] },
}

function movie(id: number, title: string, offset: number, note: string) {
  return {
    id,
    title,
    original_language: 'hi',
    overview: `${title} is a fictional film used only in end-to-end tests.`,
    popularity: 50,
    poster_path: '/e2efakeposter.jpg',
    backdrop_path: '/e2efakebackdrop.jpg',
    genres: [{ id: 53 }],
    spoken_languages: [{ iso_639_1: 'hi' }],
    release_dates: {
      results: [
        { iso_3166_1: 'IN', release_dates: [{ release_date: `${dayFromToday(offset)}T00:00:00.000Z`, type: 4, note }] },
      ],
    },
    'watch/providers': { results: { IN: { flatrate: [] } } },
    ...extras,
  }
}

export function tmdbHandler(token: string, state: FakeState) {
  return async (req: IncomingMessage, res: ServerResponse) => {
    const url = new URL(req.url ?? '/', 'http://fake')
    if (url.pathname === '/__control/delay') {
      state.delayMs = Number(url.searchParams.get('ms') ?? 0)
      return json(res, 200, { delayMs: state.delayMs })
    }
    if (req.headers.authorization !== `Bearer ${token}` || url.searchParams.has('api_key')) {
      return json(res, 401, { status_message: 'Invalid API key' })
    }
    if (state.delayMs > 0 && url.pathname === '/3/discover/movie') {
      await new Promise((resolve) => setTimeout(resolve, state.delayMs))
    }
    switch (url.pathname) {
      case '/3/discover/movie':
        return json(res, 200, { page: 1, total_pages: 1, results: [{ id: 900001 }, { id: 900002 }] })
      case '/3/discover/tv':
        return json(res, 200, { page: 1, total_pages: 1, results: [{ id: 910001 }] })
      case '/3/movie/900001':
        return json(res, 200, movie(900001, 'E2E Fake Netflix Premiere', 5, 'Netflix'))
      case '/3/movie/900002':
        return json(res, 200, movie(900002, 'E2E Fake Unplaced Film', 8, ''))
      case '/3/tv/910001':
        return json(res, 200, {
          id: 910001,
          name: 'E2E Fake Zee Series',
          original_language: 'mr',
          languages: ['mr'],
          overview: 'A fictional series used only in end-to-end tests.',
          popularity: 40,
          poster_path: '/e2efakeseries.jpg',
          genres: [{ id: 9648 }],
          networks: [{ id: 2590 }],
          seasons: [{ season_number: 1, air_date: dayFromToday(12), overview: '' }],
          ...extras,
        })
      default:
        return json(res, 404, { status_message: 'Not found' })
    }
  }
}
