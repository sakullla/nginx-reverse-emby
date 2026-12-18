// Shared node edit helpers (list page and detail page use one edit modal).

const SUPPORTED_OUTBOUND_PROXY_SCHEMES = new Set(['socks:', 'socks4:', 'socks4a:', 'socks5:', 'socks5h:', 'http:'])

// Returns a localized error for a malformed outbound proxy URL, or '' when the
// value is empty or acceptable. `t` is the i18n translate function.
export function validateOutboundProxyInput(raw, t) {
  const trimmed = String(raw || '').trim()
  if (!trimmed) return ''
  let parsed
  try {
    parsed = new URL(trimmed)
  } catch {
    return t('agents.edit.outboundInvalidUrl')
  }
  if (!SUPPORTED_OUTBOUND_PROXY_SCHEMES.has(parsed.protocol.toLowerCase())) {
    return t('agents.edit.outboundInvalidScheme')
  }
  if (!parsed.hostname) {
    return t('agents.edit.outboundMissingHost')
  }
  const authority = trimmed.slice(trimmed.indexOf('://') + 3).split(/[/?#]/)[0]
  const hostPort = authority.includes('@') ? authority.slice(authority.lastIndexOf('@') + 1) : authority
  const portMatch = hostPort.match(/:(\d+)$/)
  if (!portMatch) {
    return t('agents.edit.outboundMissingPort')
  }
  const portNum = Number(portMatch[1])
  if (!Number.isInteger(portNum) || portNum < 1 || portNum > 65535) {
    return t('agents.edit.outboundInvalidPort')
  }
  return ''
}

export function agentModeLabel(mode, t) {
  if (mode === 'local') return t('agents.mode.local')
  if (mode === 'master') return t('agents.mode.master')
  return t('agents.mode.pull')
}
