const REDACTED = '[REDACTED]'

export function redactText(value) {
  return String(value ?? '')
    .replace(/Bearer\s+[^\s,;]+/gi, 'Bearer [REDACTED]')
    .replace(/([a-z][a-z0-9+.-]*:\/\/[^\s/:@]+:)[^\s/@]+@/gi, '$1[REDACTED]@')
    .replace(/((?:["'])(?:authorization|cookie|credential|password|private[_-]?key|secret|token|api[_-]?key)(?:["'])\s*:\s*)(["'])(?:\\.|(?!\2)[^\\])*\2/gi, (_, prefix, quote) => `${prefix}${quote}${REDACTED}${quote}`)
    .replace(/((?:authorization|cookie|credential|password|private[_-]?key|secret|token|api[_-]?key)\s*[:=]\s*)[^\s,;]+/gi, '$1[REDACTED]')
    .replace(/-----BEGIN [^-]*PRIVATE KEY-----[\s\S]*?-----END [^-]*PRIVATE KEY-----/gi, REDACTED)
}
