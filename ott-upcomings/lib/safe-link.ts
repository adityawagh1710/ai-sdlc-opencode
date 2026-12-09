import curated from '../internal/linkhosts/link-hosts.json'

const hosts = {
  reference: new Set(curated.hosts),
  trailer: new Set(['www.youtube.com', 'youtube.com', 'm.youtube.com', 'youtu.be']),
  attribution: new Set(['www.themoviedb.org', 'www.justwatch.com', 'www.watchmode.com', 'api.watchmode.com']),
}

export type LinkKind = keyof typeof hosts

export function safeLink(raw: string | null, kind: LinkKind) {
  if (!raw) return null
  const authority = /^https:\/\/([a-z\d.-]+)(?:[/?#]|$)/i.exec(raw.trim())?.[1]?.toLowerCase()
  if (!authority || !hosts[kind].has(authority)) return null
  try {
    const url = new URL(raw)
    return url.protocol === 'https:' && url.hostname === authority ? url.href : null
  } catch {
    return null
  }
}
