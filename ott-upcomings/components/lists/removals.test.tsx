// @vitest-environment jsdom
import { act, cleanup, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, beforeEach, expect, test, vi } from 'vitest'
import { ListSummary, RemovableItem, RemovableSection, RemovalsProvider } from './ListRemovals'
import { RemoveTitleButton } from './RemoveTitleButton'
import { UNDO_MS } from './useDeferredRemovals'

const router = vi.hoisted(() => ({ push: vi.fn(), refresh: vi.fn() }))
vi.mock('next/navigation', () => ({ useRouter: () => router }))

let fetchMock: ReturnType<typeof vi.fn>
function mockFetch(...statuses: number[]) {
  fetchMock = vi.fn(async () => {
    const status = statuses.shift() ?? 204
    if (status === 204) return new Response(null, { status })
    return Response.json({ error: { code: 'internal', message: 'x' } }, { status })
  })
  vi.stubGlobal('fetch', fetchMock)
}

function Page() {
  return (
    <RemovalsProvider listId={7}>
      <ListSummary ids={[42, 43]} next={{ titleId: 42, name: 'Esref Tek', when: 'in 4 days' }} />
      <RemovableSection ids={[42]}>
        <h2>Coming up</h2>
      </RemovableSection>
      <ul>
        {[42, 43].map((id) => (
          <RemovableItem key={id} titleId={id}>
            <span>card {id}</span>
            <RemoveTitleButton titleId={id} titleName={`T${id}`} listName="Kids" />
          </RemovableItem>
        ))}
      </ul>
    </RemovalsProvider>
  )
}

const removeButton = (id: number) => screen.getByRole('button', { name: `Remove T${id} from Kids` })
const flushPromises = () => act(async () => {})

beforeEach(() => {
  vi.useFakeTimers()
  router.refresh.mockReset()
  mockFetch()
})
afterEach(() => {
  cleanup()
  vi.useRealTimers()
  vi.unstubAllGlobals()
})

test('remove hides the title at once and offers Undo; Undo brings it back with no request', () => {
  render(<Page />)
  expect(screen.getByText(/2 titles/).textContent).toContain('next: Esref Tek in 4 days')
  fireEvent.click(removeButton(42))
  expect(screen.queryByText('card 42')).toBeNull()
  expect(screen.queryByRole('heading', { name: 'Coming up' })).toBeNull()
  expect(screen.getByText(/1 title$/)).toBeTruthy()
  expect(screen.getByRole('status').textContent).toContain('Removed T42')
  fireEvent.click(screen.getByRole('button', { name: 'Undo' }))
  expect(screen.getByText('card 42')).toBeTruthy()
  expect(screen.getByRole('heading', { name: 'Coming up' })).toBeTruthy()
  act(() => vi.advanceTimersByTime(UNDO_MS * 2))
  expect(fetchMock).not.toHaveBeenCalled()
})

test('the removal is sent when the Undo window ends, then the page refreshes', async () => {
  render(<Page />)
  fireEvent.click(removeButton(43))
  act(() => vi.advanceTimersByTime(UNDO_MS - 1))
  expect(fetchMock).not.toHaveBeenCalled()
  act(() => vi.advanceTimersByTime(1))
  await flushPromises()
  expect(fetchMock).toHaveBeenCalledOnce()
  expect(fetchMock.mock.calls[0]?.[0]).toBe('/api/lists/7/items/43')
  expect((fetchMock.mock.calls[0]?.[1] as RequestInit).method).toBe('DELETE')
  expect(router.refresh).toHaveBeenCalledOnce()
  expect(screen.queryByText('card 43')).toBeNull()
  expect(screen.queryByRole('button', { name: 'Undo' })).toBeNull()
})

test('a refused removal brings the title back with an error', async () => {
  mockFetch(500)
  render(<Page />)
  fireEvent.click(removeButton(42))
  act(() => vi.advanceTimersByTime(UNDO_MS))
  await flushPromises()
  expect(screen.getByText('card 42')).toBeTruthy()
  expect(screen.getByRole('alert').textContent).toMatch(/Couldn't remove T42/)
  expect(router.refresh).not.toHaveBeenCalled()
  fireEvent.click(screen.getByRole('button', { name: 'Dismiss' }))
  expect(screen.queryByRole('alert')).toBeNull()
})

test('leaving the page sends pending removals with keepalive', () => {
  render(<Page />)
  fireEvent.click(removeButton(42))
  fireEvent.click(removeButton(43))
  window.dispatchEvent(new Event('pagehide'))
  expect(fetchMock).toHaveBeenCalledTimes(2)
  for (const [, init] of fetchMock.mock.calls) expect(init).toMatchObject({ method: 'DELETE', keepalive: true })
  act(() => vi.advanceTimersByTime(UNDO_MS))
  expect(fetchMock).toHaveBeenCalledTimes(2)
})

test('unmounting, as on client navigation, sends pending removals', () => {
  const { unmount } = render(<Page />)
  fireEvent.click(removeButton(43))
  unmount()
  expect(fetchMock).toHaveBeenCalledOnce()
  expect(fetchMock.mock.calls[0]?.[1]).toMatchObject({ method: 'DELETE', keepalive: true })
})

test('removing the same title twice queues one removal', () => {
  render(<Page />)
  fireEvent.click(removeButton(43))
  expect(screen.getAllByRole('button', { name: 'Undo' })).toHaveLength(1)
})
