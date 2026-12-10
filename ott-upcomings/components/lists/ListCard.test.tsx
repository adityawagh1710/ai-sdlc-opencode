import { renderToStaticMarkup as render } from 'react-dom/server'
import { expect, test } from 'vitest'
import type { ListInfo } from '@/lib/watchlist/types'
import { ListCard } from './ListCard'

const poster = (n: number) => `https://image.tmdb.org/t/p/w342/p${n}.jpg`
const base: ListInfo = { id: 7, name: 'Kids', is_default: false, item_count: 5, created_at: 't' }

test('a full card shows 3 posters, the count and the next release, and links to the list', () => {
  const html = render(
    <ListCard
      list={{
        ...base,
        preview: [poster(1), poster(2), poster(3)],
        next_release: { title_id: 1, name: 'Esref Tek', date: '2026-12-11T00:00:00Z', date_precision: 'day' },
      }}
    />,
  )
  expect(html).toContain('href="/lists/7"')
  expect(html.match(/<img /g)).toHaveLength(3)
  for (const text of ['Kids', '5 titles', 'Esref Tek', '11 Dec 2026']) expect(html).toContain(text)
  expect(html).not.toContain('Default')
})

test('an empty card shows the placeholder, 0 titles and no next release', () => {
  const html = render(<ListCard list={{ ...base, item_count: 0, preview: [], next_release: null }} />)
  expect(html).not.toContain('<img')
  expect(html).toContain('0 titles')
  expect(html).not.toContain('Next:')
})

test('the default list has a badge, singular count and month-precision next release', () => {
  const html = render(
    <ListCard
      list={{
        ...base,
        is_default: true,
        item_count: 1,
        preview: [poster(1)],
        next_release: { title_id: 1, name: 'Later', date: '2027-01-01T00:00:00Z', date_precision: 'month' },
      }}
    />,
  )
  for (const text of ['Default', '1 title<', 'January 2027']) expect(html).toContain(text)
})

test('a list without overview fields renders as empty', () => {
  expect(render(<ListCard list={base} />)).not.toContain('<img')
})
