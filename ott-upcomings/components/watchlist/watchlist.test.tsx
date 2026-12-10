// @vitest-environment jsdom
import { act, cleanup, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, beforeEach, expect, test, vi } from 'vitest'
import { hydrateWatchlist, resetWatchlist } from '@/lib/watchlist/store'
import type { PersonalData } from '@/lib/watchlist/server'
import { PersonalSections } from './PersonalSections'
import { ReminderPicker } from './ReminderPicker'
import { UnsubscribeConfirm } from './UnsubscribeConfirm'
import { WatchlistButton } from './WatchlistButton'
import { WatchlistHydrator } from './WatchlistHydrator'

const push = vi.fn()
const refresh = vi.fn()
const router = { push, refresh }
vi.mock('next/navigation', () => ({ useRouter: () => router }))
const goToSignIn = vi.fn()
vi.mock('@/lib/return-path', async (load) => ({ ...(await load<object>()), goToSignIn: () => goToSignIn() }))
vi.mock('next/link', () => ({
  default: ({ href, children }: { href: string; children: React.ReactNode }) => <a href={href}>{children}</a>,
}))

function mockFetch(...statuses: number[]) {
  const calls: { method?: string; url: string; body?: string }[] = []
  vi.stubGlobal(
    'fetch',
    vi.fn(async (url: string, init?: RequestInit) => {
      calls.push({ method: init?.method, url, body: init?.body ? String(init.body) : undefined })
      const status = statuses.shift() ?? 200
      return new Response(status === 204 ? null : JSON.stringify({ error: { code: 'invalid_token' } }), { status })
    }),
  )
  return calls
}

beforeEach(() => {
  push.mockReset()
  refresh.mockReset()
})
afterEach(() => {
  cleanup()
  resetWatchlist()
  vi.unstubAllGlobals()
  vi.useRealTimers()
})

test('the button reflects the store, toggles optimistically, and rolls back with a toast', async () => {
  mockFetch(500)
  render(
    <>
      <WatchlistHydrator ids={[]} />
      <WatchlistButton titleId={3} titleName="Paatal Lok S2" />
    </>,
  )
  const button = screen.getByRole('button', { name: 'Add Paatal Lok S2 to watchlist' })
  expect(button.getAttribute('aria-pressed')).toBe('false')
  await act(async () => fireEvent.click(button))
  expect(screen.getByRole('button', { name: 'Add Paatal Lok S2 to watchlist' }).getAttribute('aria-pressed')).toBe(
    'false',
  )
  expect(screen.getByRole('status').textContent).toMatch(/Couldn't add/)
  fireEvent.click(screen.getByRole('button', { name: 'Dismiss' }))
  expect(screen.getByRole('status').textContent).toBe('')
})

test('the toast clears itself after a few seconds', async () => {
  vi.useFakeTimers()
  mockFetch(500)
  render(
    <>
      <WatchlistHydrator ids={[]} />
      <WatchlistButton titleId={3} titleName="X" variant="full" />
    </>,
  )
  await act(async () => fireEvent.click(screen.getByRole('button', { name: /Add to watchlist/ })))
  expect(screen.getByRole('status').textContent).toMatch(/Couldn't add/)
  await act(async () => {
    vi.advanceTimersByTime(6000)
  })
  expect(screen.getByRole('status').textContent).toBe('')
})

test('a full button shows its state in words; signed-out visitors go to sign in and back', async () => {
  render(
    <>
      <WatchlistHydrator ids={[3]} />
      <WatchlistButton titleId={3} titleName="X" variant="full" />
    </>,
  )
  expect(screen.getByRole('button', { name: 'On your watchlist' })).toBeTruthy()
  act(() => hydrateWatchlist(null))
  await act(async () => fireEvent.click(screen.getByRole('button', { name: /watchlist/ })))
  expect(goToSignIn).toHaveBeenCalled()
})

test('the reminder picker invites signed-out visitors to sign in', () => {
  render(<ReminderPicker titleId={4} titleName="Mirzapur S4" initial="signed-out" />)
  expect(screen.getByRole('link', { name: 'Sign in to get reminder emails' }).getAttribute('href')).toBe(
    '/signin?next=%2Ftitle%2F4',
  )
})

test('the reminder picker saves, shows status, clears, and reports errors', async () => {
  const calls = mockFetch(200, 204, 400)
  render(
    <ReminderPicker
      titleId={4}
      titleName="Mirzapur"
      initial={[
        { offset: '1d', state: 'scheduled', due_at: null, due_at_ist: '11 Dec, 09:00 IST', platform: 'prime-video' },
      ]}
    />,
  )
  expect(screen.getByText(/Emails 11 Dec, 09:00 IST/)).toBeTruthy()
  expect((screen.getByLabelText('The day before') as HTMLInputElement).checked).toBe(true)
  fireEvent.click(screen.getByLabelText('A week before'))
  await act(async () => fireEvent.click(screen.getByRole('button', { name: 'Save reminders' })))
  expect(calls[0]).toMatchObject({ method: 'PUT', url: '/api/reminders', body: '{"title_id":4,"offsets":["1w","1d"]}' })
  expect(screen.getByText('Reminders saved.')).toBeTruthy()
  expect(refresh).toHaveBeenCalled()
  fireEvent.click(screen.getByLabelText('A week before'))
  fireEvent.click(screen.getByLabelText('The day before'))
  await act(async () => fireEvent.click(screen.getByRole('button', { name: 'Save reminders' })))
  expect(calls[1]).toMatchObject({ method: 'DELETE', url: '/api/reminders?title_id=4' })
  expect(screen.getByText('Reminders cleared.')).toBeTruthy()
  fireEvent.click(screen.getByLabelText('On release day'))
  await act(async () => fireEvent.click(screen.getByRole('button', { name: 'Save reminders' })))
  expect(screen.getByRole('alert')).toBeTruthy()
})

const personal: PersonalData = {
  entries: [
    {
      title_id: 4,
      preferred_platform: null,
      added_at: '2026-12-01T00:00:00Z',
      title: { id: 4, name: 'Mirzapur', season: 4 } as PersonalData['entries'][number]['title'],
    },
    { title_id: 5, preferred_platform: null, added_at: '2026-12-01T00:00:00Z', title: null },
  ],
  platforms: ['netflix'],
  reminders: [
    {
      title_id: 4,
      name: 'Mirzapur',
      season: 4,
      offsets: [{ offset: '1w', state: 'waiting', due_at: null, due_at_ist: null, platform: null }],
    },
  ],
  reminderEmails: true,
}

test('account sections manage the watchlist, reminders, platforms and the email switch', async () => {
  const calls = mockFetch(204, 204, 200, 200, 500, 500)
  render(<PersonalSections data={personal} />)
  expect(screen.getAllByRole('link', { name: 'Mirzapur · Season 4' })).toHaveLength(2)
  expect(screen.getByRole('link', { name: 'Title 5' })).toBeTruthy()
  expect(screen.getByText(/Waiting for an exact release date/)).toBeTruthy()

  await act(async () => fireEvent.click(screen.getByRole('button', { name: 'Clear reminders for Mirzapur' })))
  expect(calls[0]).toMatchObject({ method: 'DELETE', url: '/api/reminders?title_id=4' })
  expect(screen.queryByText(/Waiting for an exact/)).toBeNull()

  await act(async () => fireEvent.click(screen.getByRole('button', { name: 'Remove Title 5' })))
  expect(calls[1]).toMatchObject({ method: 'DELETE', url: '/api/watchlist?title_id=5&scope=all' })
  expect(screen.queryByRole('link', { name: 'Title 5' })).toBeNull()
  expect(screen.getByText('Removed from all your lists.')).toBeTruthy()

  fireEvent.click(screen.getByLabelText('Netflix'))
  fireEvent.click(screen.getByLabelText('Prime Video'))
  await act(async () => fireEvent.click(screen.getByRole('button', { name: 'Save platforms' })))
  expect(calls[2]).toMatchObject({ method: 'PUT', url: '/api/me/platforms', body: '{"platforms":["prime-video"]}' })
  expect(screen.getByText('Platforms saved.')).toBeTruthy()

  await act(async () => fireEvent.click(screen.getByLabelText('Send me reminder emails')))
  expect(calls[3]).toMatchObject({ method: 'PUT', url: '/api/me/reminder-emails', body: '{"enabled":false}' })
  expect(screen.getByText('Reminder emails are off.')).toBeTruthy()

  await act(async () => fireEvent.click(screen.getByRole('button', { name: 'Remove Mirzapur' })))
  expect(screen.getByRole('alert')).toBeTruthy()

  await act(async () => fireEvent.click(screen.getByLabelText('Send me reminder emails')))
  expect((screen.getByLabelText('Send me reminder emails') as HTMLInputElement).checked).toBe(false)
  expect(screen.getAllByRole('link', { name: 'Mirzapur · Season 4' })).toHaveLength(1)
})

test('account Remove takes the title off every list and drops its reminders', async () => {
  const calls = mockFetch(204)
  render(<PersonalSections data={personal} />)
  await act(async () => fireEvent.click(screen.getByRole('button', { name: 'Remove Mirzapur' })))
  expect(calls[0]).toMatchObject({ method: 'DELETE', url: '/api/watchlist?title_id=4&scope=all' })
  expect(screen.queryByRole('link', { name: 'Mirzapur · Season 4' })).toBeNull()
  expect(screen.queryByText(/Waiting for an exact/)).toBeNull()
  expect(screen.getByText('Removed from all your lists.')).toBeTruthy()
  expect(refresh).toHaveBeenCalled()
})

test('empty account sections explain what to do', () => {
  render(<PersonalSections data={{ entries: [], platforms: [], reminders: [], reminderEmails: false }} />)
  expect(screen.getByText(/Use the bookmark/)).toBeTruthy()
  expect(screen.getByText(/No reminders set/)).toBeTruthy()
})

test('unsubscribe only acts on the confirm click, and reports a bad token', async () => {
  const calls = mockFetch(400, 200)
  render(<UnsubscribeConfirm token="abc" />)
  expect(calls).toHaveLength(0)
  await act(async () => fireEvent.click(screen.getByRole('button', { name: /Unsubscribe/ })))
  expect(calls[0]).toMatchObject({ method: 'POST', url: '/api/reminders/unsubscribe', body: '{"token":"abc"}' })
  expect(screen.getByRole('alert')).toBeTruthy()
  await act(async () => fireEvent.click(screen.getByRole('button', { name: /Unsubscribe/ })))
  expect(screen.getByRole('status').textContent).toMatch(/won't get reminder emails/)
})
