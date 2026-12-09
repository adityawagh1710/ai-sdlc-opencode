// A local fake of the Watchmode API for end-to-end tests: it resolves the
// TMDB fake's unplaced film to SonyLIV.
import type { IncomingMessage, ServerResponse } from 'node:http'

function json(res: ServerResponse, status: number, body: unknown) {
  res.writeHead(status, { 'Content-Type': 'application/json' })
  res.end(JSON.stringify(body))
}

export function watchmodeHandler(key: string) {
  return (req: IncomingMessage, res: ServerResponse) => {
    const url = new URL(req.url ?? '/', 'http://fake')
    if (req.headers['x-api-key'] !== key || url.searchParams.has('apiKey')) {
      return json(res, 401, { success: false, statusMessage: 'Invalid API key.' })
    }
    switch (url.pathname) {
      case '/v1/sources/':
        return json(res, 200, [
          { id: 203, name: 'Netflix', type: 'sub' },
          { id: 300, name: 'Sony LIV', type: 'sub' },
        ])
      case '/v1/list-titles/':
        return json(res, 200, { titles: [], page: 1, total_pages: 1 })
      case '/v1/title/movie-900002/sources/':
        return json(res, 200, [{ source_id: 300, name: 'Sony LIV', type: 'sub', region: 'IN' }])
      default:
        return json(res, 404, { success: false, statusMessage: 'Not found' })
    }
  }
}
