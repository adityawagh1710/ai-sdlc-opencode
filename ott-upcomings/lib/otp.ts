export const CODE_LENGTH = 6

/** The digits of `text` in order, at most 6: what a pasted code fills in. */
export function digitsFrom(text: string): string {
  let out = ''
  for (const ch of text) {
    if (ch >= '0' && ch <= '9') {
      out += ch
      if (out.length === CODE_LENGTH) break
    }
  }
  return out
}
