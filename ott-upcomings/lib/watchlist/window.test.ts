import { expect, test } from 'vitest'
import { NO_WATCHLIST, toWatchlistWindow } from './window'

test('collects every day and title, once each', () => {
  const w = toWatchlistWindow({
    titles: [
      { title_id: 1, days: ['2027-01-19', '2027-01-20'] },
      { title_id: 2, days: ['2027-01-19'] },
    ],
  })
  expect([...w.days].sort()).toEqual(['2027-01-19', '2027-01-20'])
  expect([...w.titles].sort()).toEqual([1, 2])
})

test('an empty response highlights nothing', () => {
  expect(toWatchlistWindow({ titles: [] })).toEqual(NO_WATCHLIST)
})
