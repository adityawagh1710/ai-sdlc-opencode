import { isValidElement, type ReactElement, type ReactNode } from 'react'
import { afterEach, expect, test, vi } from 'vitest'
import type { Release, TitleSummary } from '@/app/_preview/types'
import { TitleRow } from '@/components/catalog/TitleRow'
import type { WatchlistEntry } from '@/lib/watchlist/types'

const personalRowsData = vi.fn()
vi.mock('@/lib/watchlist/server', () => ({ personalRowsData: () => personalRowsData() }))
vi.mock('@/lib/catalog/api', () => ({ listReleases: async () => ({ items: [] }) }))

const { PersonalRows } = await import('./PersonalRows')

type RowProps = { id: string; titles: readonly TitleSummary[]; seeAllHref?: string }

function rows(node: ReactNode): RowProps[] {
  if (Array.isArray(node)) return node.flatMap(rows)
  if (!isValidElement<{ children?: ReactNode }>(node)) return []
  if (node.type === TitleRow) return [(node as ReactElement<RowProps>).props]
  return rows(node.props.children)
}

// Thursday 10 Dec 2026, 11:30 IST.
const NOW = Date.parse('2026-12-10T06:00:00Z')
const rel = (release_date: string | null, status: Release['status'] = 'upcoming'): Release => ({
  platform: 'netflix',
  release_date,
  date_precision: release_date ? 'day' : 'tba',
  status,
  source: 'seed',
})
const entry = (id: number, ...releases: Release[]): WatchlistEntry => ({
  title_id: id,
  preferred_platform: null,
  added_at: `2026-12-0${id}T00:00:00Z`,
  title: { id, name: `T${id}`, releases } as unknown as TitleSummary,
})

afterEach(() => personalRowsData.mockReset())

test('the My watchlist row shows upcoming titles soonest first, undated last, and links to /lists', async () => {
  personalRowsData.mockResolvedValue({
    now: NOW,
    platforms: ['netflix'],
    entries: [
      entry(1, rel('2026-12-17T00:00:00Z')),
      entry(2, rel('2026-11-10T00:00:00Z', 'released')),
      entry(3, rel(null)),
      entry(4, rel('2026-12-11T00:00:00Z')),
    ],
  })
  const [row] = rows(await PersonalRows())
  expect(row?.id).toBe('row-watchlist')
  expect(row?.titles.map((t) => t.id)).toEqual([4, 1, 3])
  expect(row?.seeAllHref).toBe('/lists')
})

test('the My watchlist row is hidden when every saved title is out', async () => {
  personalRowsData.mockResolvedValue({
    now: NOW,
    platforms: ['netflix'],
    entries: [entry(2, rel('2026-11-10T00:00:00Z', 'released'))],
  })
  expect(rows(await PersonalRows()).map((r) => r.id)).not.toContain('row-watchlist')
})
