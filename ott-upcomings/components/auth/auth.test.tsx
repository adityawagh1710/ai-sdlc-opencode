// @vitest-environment jsdom
import { act, cleanup, fireEvent, render, screen } from '@testing-library/react'
import { useState } from 'react'
import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest'
import { AuthFlow, RESEND_SECONDS } from './AuthFlow'
import { OtpInput } from './OtpInput'

const replace = vi.fn()
const refresh = vi.fn()
vi.mock('next/navigation', () => ({ useRouter: () => ({ replace, refresh }) }))
vi.mock('next/link', () => ({
  default: ({ href, children }: { href: string; children: React.ReactNode }) => <a href={href}>{children}</a>,
}))

beforeEach(() => {
  replace.mockReset()
  refresh.mockReset()
})
afterEach(() => {
  cleanup()
  vi.useRealTimers()
  vi.unstubAllGlobals()
})

function Harness({ onComplete = vi.fn() }: { onComplete?: (c: string) => void }) {
  const [value, setValue] = useState('')
  return <OtpInput value={value} onChange={setValue} onComplete={onComplete} />
}

const boxes = () => screen.getAllByRole('textbox') as HTMLInputElement[]
function box(i: number): HTMLInputElement {
  const b = boxes()[i]
  if (!b) throw new Error(`no box ${i}`)
  return b
}

describe('OtpInput', () => {
  test('is a labelled group of six numeric one-time-code boxes', () => {
    render(<Harness />)
    expect(screen.getByRole('group', { name: '6-digit code' })).toBeTruthy()
    expect(boxes()).toHaveLength(6)
    boxes().forEach((b, i) => {
      expect(b.getAttribute('aria-label')).toBe(`Digit ${i + 1} of 6`)
      expect(b.getAttribute('autocomplete')).toBe('one-time-code')
      expect(b.getAttribute('inputmode')).toBe('numeric')
    })
  })

  test('pasting a full code fills all six boxes and submits', () => {
    const onComplete = vi.fn()
    render(<Harness onComplete={onComplete} />)
    fireEvent.paste(box(0), { clipboardData: { getData: () => '482913' } })
    expect(
      boxes()
        .map((b) => b.value)
        .join(''),
    ).toBe('482913')
    expect(onComplete).toHaveBeenCalledWith('482913')
  })

  test('pasting text with a code in it keeps only the digits', () => {
    const onComplete = vi.fn()
    render(<Harness onComplete={onComplete} />)
    fireEvent.paste(box(0), { clipboardData: { getData: () => 'Code: 482 913' } })
    expect(onComplete).toHaveBeenCalledWith('482913')
  })

  test('typing advances; Backspace on an empty box goes back; arrows move', () => {
    render(<Harness />)
    fireEvent.change(box(0), { target: { value: '4' } })
    expect(document.activeElement).toBe(box(1))
    fireEvent.change(box(1), { target: { value: 'x' } }) // non-digits are ignored
    expect(box(1).value).toBe('')
    fireEvent.change(box(1), { target: { value: '8' } })
    expect(document.activeElement).toBe(box(2))
    fireEvent.keyDown(box(2), { key: 'Backspace' })
    expect(document.activeElement).toBe(box(1))
    expect(
      boxes()
        .map((b) => b.value)
        .join(''),
    ).toBe('4')
    fireEvent.keyDown(box(0), { key: 'Backspace' }) // clears a filled box in place
    expect(box(0).value).toBe('')
    fireEvent.keyDown(box(0), { key: 'ArrowRight' })
    expect(document.activeElement).toBe(box(1))
    fireEvent.keyDown(box(1), { key: 'ArrowLeft' })
    expect(document.activeElement).toBe(box(0))
    fireEvent.keyDown(box(0), { key: 'Backspace' }) // nothing before the first box
    expect(document.activeElement).toBe(box(0))
  })
})

function mockFetch(...responses: { status: number; body?: unknown; headers?: Record<string, string> }[]) {
  const calls: { url: string; body: unknown }[] = []
  const fetchMock = vi.fn(async (url: string, init?: RequestInit) => {
    calls.push({ url, body: init?.body ? JSON.parse(String(init.body)) : undefined })
    const r = responses.shift() ?? { status: 500 }
    return new Response(r.status === 204 ? null : JSON.stringify(r.body ?? {}), {
      status: r.status,
      headers: r.headers,
    })
  })
  vi.stubGlobal('fetch', fetchMock)
  return calls
}

async function submitEmail(email = 'asha@example.com') {
  fireEvent.change(screen.getByLabelText('Email'), { target: { value: email } })
  await act(async () => {
    fireEvent.click(screen.getByRole('button', { name: 'Email me a code' }))
  })
}

describe('AuthFlow', () => {
  test('sign-up sends email, name, consent and notice version, then shows the code step', async () => {
    const calls = mockFetch({ status: 202, body: { status: 'code_sent' } })
    render(<AuthFlow mode="signup" />)
    fireEvent.change(screen.getByLabelText(/Display name/), { target: { value: 'Asha' } })
    fireEvent.click(screen.getByRole('checkbox'))
    expect(screen.getByRole('link', { name: 'privacy notice' }).getAttribute('href')).toBe('/privacy')
    await submitEmail()
    expect(calls[0]).toMatchObject({
      url: '/api/auth/signup',
      body: { email: 'asha@example.com', display_name: 'Asha', consent: true, notice_version: expect.any(String) },
    })
    expect(screen.getByRole('group', { name: '6-digit code' })).toBeTruthy()
  })

  test('errors are shown generically and keep the email step', async () => {
    mockFetch({ status: 400, body: { error: { code: 'invalid_email' } } })
    render(<AuthFlow mode="signin" />)
    await submitEmail('nope')
    expect(screen.getByRole('alert').textContent).toBe('Enter a valid email address.')
    expect(screen.queryByRole('group')).toBeNull()
  })

  test('a failed sign-up keeps the email, display name and consent', async () => {
    mockFetch({ status: 429, body: { error: { code: 'rate_limited' } } })
    render(<AuthFlow mode="signup" />)
    fireEvent.change(screen.getByLabelText(/Display name/), { target: { value: 'Asha' } })
    fireEvent.click(screen.getByRole('checkbox'))
    await submitEmail('asha@example.com')
    expect(screen.getByRole('alert')).toBeTruthy()
    expect((screen.getByLabelText('Email') as HTMLInputElement).value).toBe('asha@example.com')
    expect((screen.getByLabelText(/Display name/) as HTMLInputElement).value).toBe('Asha')
    expect((screen.getByRole('checkbox') as HTMLInputElement).checked).toBe(true)
  })

  test('a correct code goes to the account page and refreshes server views', async () => {
    const calls = mockFetch({ status: 202 }, { status: 200, body: { user: { email: 'asha@example.com' } } })
    render(<AuthFlow mode="signin" />)
    await submitEmail()
    await act(async () => {
      fireEvent.paste(box(0), { clipboardData: { getData: () => '482913' } })
    })
    expect(calls[1]).toMatchObject({
      url: '/api/auth/verify-code',
      body: { email: 'asha@example.com', code: '482913' },
    })
    expect(replace).toHaveBeenCalledWith('/account')
    expect(refresh).toHaveBeenCalled()
  })

  test('a wrong code shows the generic error and clears the boxes', async () => {
    mockFetch({ status: 202 }, { status: 400, body: { error: { code: 'invalid_code' } } })
    render(<AuthFlow mode="signin" />)
    await submitEmail()
    await act(async () => {
      fireEvent.paste(box(0), { clipboardData: { getData: () => '000000' } })
    })
    expect(screen.getByRole('alert').textContent).toMatch(/didn't work/)
    expect(
      boxes()
        .map((b) => b.value)
        .join(''),
    ).toBe('')
    expect(replace).not.toHaveBeenCalled()
  })

  test('after a wrong code, focus is back on the first box', async () => {
    mockFetch({ status: 202 }, { status: 400, body: { error: { code: 'invalid_code' } } })
    render(<AuthFlow mode="signin" />)
    await submitEmail()
    box(5).focus()
    await act(async () => {
      fireEvent.paste(box(0), { clipboardData: { getData: () => '000000' } })
    })
    expect(document.activeElement).toBe(box(0))
  })

  test('a failed resend leaves focus on the Resend button', async () => {
    vi.useFakeTimers()
    mockFetch({ status: 202 }, { status: 500 })
    render(<AuthFlow mode="signin" />)
    await submitEmail()
    for (let i = 0; i < RESEND_SECONDS; i++) {
      await act(async () => {
        vi.advanceTimersByTime(1000)
      })
    }
    const resend = screen.getByRole('button', { name: /Resend code/ })
    resend.focus()
    await act(async () => {
      fireEvent.click(resend)
    })
    expect(screen.getByRole('alert')).toBeTruthy()
    expect(document.activeElement).toBe(resend)
  })

  test('resend is available after 30 seconds and restarts the timer', async () => {
    vi.useFakeTimers()
    const calls = mockFetch(
      { status: 202 },
      { status: 202 },
      { status: 429, body: { error: { code: 'rate_limited' } }, headers: { 'Retry-After': '12' } },
    )
    render(<AuthFlow mode="signin" />)
    await submitEmail()
    const resend = () => screen.getByRole('button', { name: /Resend code/ }) as HTMLButtonElement
    expect(resend().disabled).toBe(true)
    expect(resend().textContent).toBe(`Resend code in ${RESEND_SECONDS}s`)
    for (let i = 0; i < RESEND_SECONDS; i++) {
      await act(async () => {
        vi.advanceTimersByTime(1000)
      })
    }
    expect(resend().disabled).toBe(false)
    await act(async () => {
      fireEvent.click(resend())
    })
    expect(calls[1]?.url).toBe('/api/auth/request-code')
    expect(screen.getByText('A new code is on its way.')).toBeTruthy()
    expect(resend().disabled).toBe(true)
    for (let i = 0; i < RESEND_SECONDS; i++) {
      await act(async () => {
        vi.advanceTimersByTime(1000)
      })
    }
    await act(async () => {
      fireEvent.click(resend())
    })
    expect(screen.getByRole('alert').textContent).toMatch(/Too many attempts/)
    expect(resend().textContent).toBe('Resend code in 12s')
  })
})
