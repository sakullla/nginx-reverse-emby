const BREAK_AFTER = new Set(['.', '/', '-', '_', '?', '&', '=', ':', '@'])
const MIN_TRAILING_SEGMENT = 3

function trailingCoreLength(part) {
  let end = part.length
  while (end > 0 && BREAK_AFTER.has(part[end - 1])) {
    end -= 1
  }
  return end
}

// Split text so long hostnames and URLs can wrap after punctuation
// instead of breaking in the middle of a word, while avoiding orphan
// wrap points before short TLDs, ports or 1-3 character tail segments.
export function softBreakParts(value) {
  const text = String(value ?? '')
  if (!text) return []
  const parts = []
  let buf = ''
  for (const ch of text) {
    buf += ch
    if (BREAK_AFTER.has(ch)) {
      parts.push(buf)
      buf = ''
    }
  }
  if (buf) parts.push(buf)

  while (parts.length > 1 && trailingCoreLength(parts[parts.length - 1]) <= MIN_TRAILING_SEGMENT) {
    const tail = parts.pop()
    parts[parts.length - 1] += tail
  }

  return parts
}
