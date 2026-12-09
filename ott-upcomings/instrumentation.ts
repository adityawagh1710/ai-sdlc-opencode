const INTERNAL_TOKEN_ENV = 'CATALOG_INTERNAL_TOKEN'
const TOKEN_BYTES = 32

// Page renders read the catalog over loopback on behalf of every visitor, so the
// Go API exempts them from per-IP rate limits when they carry this secret. It is
// generated per server start, before the Go process inherits the environment,
// and never leaves the machine. An operator-set value is kept as is.
export function register(): void {
  if (process.env.NEXT_RUNTIME !== 'nodejs' || process.env[INTERNAL_TOKEN_ENV]) return
  const bytes = crypto.getRandomValues(new Uint8Array(TOKEN_BYTES))
  process.env[INTERNAL_TOKEN_ENV] = Array.from(bytes, (b) => b.toString(16).padStart(2, '0')).join('')
}
