'use client'

import { useEffect, useRef, type ClipboardEvent, type KeyboardEvent } from 'react'
import { CODE_LENGTH, digitsFrom } from '@/lib/otp'

interface OtpInputProps {
  value: string
  onChange: (value: string) => void
  /** Called with the full code once all six boxes are filled. */
  onComplete: (code: string) => void
  disabled?: boolean
  invalid?: boolean
  /** Counts wrong codes; each increase moves focus back to the first box. */
  wrongCodes?: number
}

const POSITIONS = Array.from({ length: CODE_LENGTH }, (_, i) => i)

/**
 * Six single-digit boxes for a sign-in code: paste fills them all, typing
 * advances, Backspace on an empty box goes back. One-time-code autofill and
 * the numeric keyboard are on every box. After each wrong code, focus returns
 * to the first box.
 */
export function OtpInput({ value, onChange, onComplete, disabled, invalid, wrongCodes = 0 }: OtpInputProps) {
  const boxes = useRef<(HTMLInputElement | null)[]>([])
  const focus = (i: number) => boxes.current[Math.max(0, Math.min(CODE_LENGTH - 1, i))]?.focus()

  useEffect(() => {
    if (wrongCodes > 0) boxes.current[0]?.focus()
  }, [wrongCodes])

  const commit = (next: string, focusAt: number) => {
    onChange(next)
    if (next.length === CODE_LENGTH) onComplete(next)
    else focus(focusAt)
  }

  // Autofill and typing: whatever lands in box i overwrites from i onwards.
  const handleInput = (i: number, raw: string) => {
    const digits = digitsFrom(raw)
    if (!digits) return
    const next = (value.slice(0, i) + digits).slice(0, CODE_LENGTH)
    commit(next, next.length)
  }

  const handlePaste = (i: number, e: ClipboardEvent<HTMLInputElement>) => {
    e.preventDefault()
    handleInput(i, e.clipboardData.getData('text'))
  }

  const handleKeyDown = (i: number, e: KeyboardEvent<HTMLInputElement>) => {
    if (e.key === 'Backspace') {
      e.preventDefault()
      if (value[i]) onChange(value.slice(0, i))
      else if (i > 0) {
        onChange(value.slice(0, i - 1))
        focus(i - 1)
      }
    } else if (e.key === 'ArrowLeft') {
      e.preventDefault()
      focus(i - 1)
    } else if (e.key === 'ArrowRight') {
      e.preventDefault()
      focus(i + 1)
    }
  }

  return (
    <div role="group" aria-label="6-digit code" className="flex gap-2">
      {POSITIONS.map((i) => (
        <input
          key={i}
          ref={(el) => {
            boxes.current[i] = el
          }}
          aria-label={`Digit ${i + 1} of ${CODE_LENGTH}`}
          aria-invalid={invalid || undefined}
          autoComplete="one-time-code"
          inputMode="numeric"
          pattern="[0-9]*"
          maxLength={CODE_LENGTH}
          disabled={disabled}
          value={value[i] ?? ''}
          onChange={(e) => handleInput(i, e.target.value)}
          onPaste={(e) => handlePaste(i, e)}
          onKeyDown={(e) => handleKeyDown(i, e)}
          onFocus={(e) => e.target.select()}
          className="size-12 rounded-md border border-input bg-background text-center text-xl font-semibold tabular-nums focus:border-ring focus:ring-[3px] focus:ring-ring/50 focus:outline-none aria-invalid:border-destructive disabled:opacity-50"
        />
      ))}
    </div>
  )
}
