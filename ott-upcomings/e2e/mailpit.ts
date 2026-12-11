// Reads the local Mailpit inbox through its API (scripts/mailpit.mjs).
export const MAILPIT_URL = `http://127.0.0.1:${process.env.E2E_MAILPIT_HTTP_PORT ?? '8125'}`

interface Address {
  Address: string
  Name: string
}

export interface MailSummary {
  ID: string
  To: Address[]
  Subject: string
  Created: string
}

export interface Mail extends MailSummary {
  Text: string
  HTML: string
}

async function api<T>(path: string, init?: RequestInit): Promise<T> {
  const res = await fetch(`${MAILPIT_URL}/api/v1${path}`, init)
  if (!res.ok) throw new Error(`mailpit ${path}: ${res.status}`)
  return (await res.json()) as T
}

/** Messages sent to `to`, newest first. */
export async function messagesTo(to: string): Promise<MailSummary[]> {
  const { messages } = await api<{ messages: MailSummary[] }>(`/search?query=${encodeURIComponent(`to:"${to}"`)}`)
  return messages
}

export async function message(id: string): Promise<Mail> {
  return api<Mail>(`/message/${encodeURIComponent(id)}`)
}

/** Waits for the newest message to `to` that `matches`, and returns it in full. */
async function waitForMatch(to: string, matches: (m: MailSummary) => boolean, timeoutMs: number): Promise<Mail> {
  const deadline = Date.now() + timeoutMs
  while (Date.now() < deadline) {
    const [latest] = (await messagesTo(to)).filter(matches)
    if (latest) return message(latest.ID)
    await new Promise((resolve) => setTimeout(resolve, 200))
  }
  throw new Error(`no email to ${to} within ${timeoutMs} ms`)
}

/** Waits for the newest message to `to` created after `since`, and returns it in full. */
export async function waitForMessage(to: string, since = new Date(0), timeoutMs = 10_000): Promise<Mail> {
  return waitForMatch(to, (m) => new Date(m.Created) > since, timeoutMs)
}

/** Waits for a message to `to` whose ID is not in `known`, and returns it in full. */
export async function waitForNewMessage(to: string, known: ReadonlySet<string>, timeoutMs = 10_000): Promise<Mail> {
  return waitForMatch(to, (m) => !known.has(m.ID), timeoutMs)
}

/** A message's headers, each with all its values. */
export async function headers(id: string): Promise<Record<string, string[]>> {
  return api<Record<string, string[]>>(`/message/${encodeURIComponent(id)}/headers`)
}

/** The 6-digit code in a sign-in email. */
export function codeIn(mail: Mail): string {
  const match = /\b(\d{6})\b/.exec(mail.Text)
  if (!match?.[1]) throw new Error('no 6-digit code in the email')
  return match[1]
}
