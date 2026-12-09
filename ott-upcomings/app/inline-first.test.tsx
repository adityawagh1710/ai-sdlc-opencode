import { isValidElement, Suspense, type ReactElement, type ReactNode } from 'react'
import { afterEach, beforeEach, expect, test, vi } from 'vitest'
import type { ListResponse } from '@/app/_preview/types'
import { HomeSkeleton, HomeView } from '@/components/catalog/HomeView'
import { BrowseSkeleton, BrowseView } from '@/components/browse/BrowseView'
import { PersonalRows } from '@/components/watchlist/PersonalRows'
import { INLINE_CONTENT_DEADLINE_MS } from '@/lib/settle'

const listReleases = vi.fn<() => Promise<ListResponse>>()
vi.mock('next/server', () => ({ connection: async () => {} }))
vi.mock('@/lib/catalog/api', () => ({ listReleases: () => listReleases() }))

const { default: HomePage } = await import('./page')
const { default: BrowsePage } = await import('./browse/page')

const EMPTY: ListResponse = { items: [], total: 0, page: 1, page_size: 50, last_updated: null } as ListResponse
const later = (ms: number) => new Promise<ListResponse>((resolve) => setTimeout(() => resolve(EMPTY), ms))

// Finds the first element of the given component type in a rendered tree.
function find(node: ReactNode, type: unknown): ReactElement<{ fallback?: ReactElement; children?: ReactNode }> | null {
  if (Array.isArray(node)) return node.map((n) => find(n, type)).find(Boolean) ?? null
  if (!isValidElement<{ children?: ReactNode }>(node)) return null
  if (node.type === type) return node as ReactElement<{ fallback?: ReactElement; children?: ReactNode }>
  return find(node.props.children, type)
}

const browse = () => BrowsePage({ searchParams: Promise.resolve({}) } as PageProps<'/browse'>)

beforeEach(() => vi.useFakeTimers())
afterEach(() => {
  vi.useRealTimers()
  listReleases.mockReset()
})

test('a fast read renders home and browse content inline, without a skeleton', async () => {
  listReleases.mockResolvedValue(EMPTY)
  const home = await HomePage()
  expect(find(home, HomeView)).not.toBeNull()
  // The only boundary is the per-user rows' (no fallback); catalog content never waits behind the skeleton.
  const personal = find(home, Suspense)
  expect(personal?.props.fallback).toBeNull()
  expect(find(personal?.props.children, PersonalRows)).not.toBeNull()

  const page = await browse()
  expect(find(page, BrowseView)).not.toBeNull()
  expect(find(page, Suspense)).toBeNull()
})

test('a read slower than the deadline streams behind the layout skeleton', async () => {
  listReleases.mockImplementation(() => later(INLINE_CONTENT_DEADLINE_MS * 3))
  const homeRender = HomePage()
  await vi.advanceTimersByTimeAsync(INLINE_CONTENT_DEADLINE_MS)
  const home = await homeRender
  expect(find(home, HomeView)).toBeNull()
  expect(find(home, Suspense)?.props.fallback?.type).toBe(HomeSkeleton)

  const browseRender = browse()
  await vi.advanceTimersByTimeAsync(INLINE_CONTENT_DEADLINE_MS)
  const page = await browseRender
  expect(find(page, BrowseView)).toBeNull()
  expect(find(page, Suspense)?.props.fallback?.type).toBe(BrowseSkeleton)
})

test('a failed read takes the streamed path so the error boundary handles it', async () => {
  listReleases.mockRejectedValue(new Error('The catalog is unavailable. Please try again.'))
  const home = await HomePage()
  expect(find(home, Suspense)?.props.fallback?.type).toBe(HomeSkeleton)
})
