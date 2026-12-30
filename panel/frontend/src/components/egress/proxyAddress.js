const proxyPrefix = /^([a-z][a-z\d+.-]*):\/\/([^/?#\\\s]+)(?=[/?#]|$)/i
const schemes = { socks: ['socks', 'socks5', 'socks5h'], http: ['http'] }

// URL.port hides an explicit :80 on HTTP URLs. The control plane requires
// an explicit port and compares the original string when retaining a secret.
export function parseProxyAddress(value) {
  const raw = String(value || '').trim()
  const parts = raw.match(proxyPrefix)
  if (!parts || /[\r\n\t]/.test(raw)) return null
  const hostPort = parts[2].slice(parts[2].lastIndexOf('@') + 1)
  const port = Number(hostPort.match(/:(\d+)$/)?.[1])
  try {
    const parsed = new URL(raw)
    if (!parsed.hostname || !port || port > 65535) return null
    const scheme = parts[1].toLowerCase()
    return {
      scheme,
      address: scheme + '://' + hostPort,
      authenticated: Boolean(parsed.username || parsed.password),
      redacted: decodeURIComponent(parsed.password) === 'xxxxx'
    }
  } catch {
    return null
  }
}

export function proxyAddressError(type, value, original) {
  const raw = String(value || '').trim()
  if (!raw) return 'proxyUrlRequired'
  const proxy = parseProxyAddress(raw)
  if (!proxy) return 'proxyInvalid'
  if (!schemes[type]?.includes(proxy.scheme)) return type === 'http' ? 'httpScheme' : 'socksScheme'
  if (proxy.redacted && raw !== String(original || '').trim()) return 'proxyPasswordRequired'
  return ''
}

// Descriptions and error messages may contain a pasted URL. Even an
// invalid proxy address must not reveal its userinfo, path, or query.
export function safeProxyText(value) {
  return String(value ?? '').trim().replace(/(?:socks(?:5h?)?|https?):\/\/[^\s]+/gi,
    text => parseProxyAddress(text)?.address || '…')
}

export function proxyCredentials(value) {
  try {
    const parsed = new URL(value)
    return { username: decodeURIComponent(parsed.username), password: decodeURIComponent(parsed.password) }
  } catch {
    return null
  }
}

// Replace only the userinfo. Serializing the URL itself would strip an explicit
// HTTP port 80 and could change an otherwise untouched, redacted URL.
export function replaceProxyCredentials(value, username, password) {
  const raw = String(value || '').trim()
  const parts = raw.match(proxyPrefix)
  if (!parts) return raw
  const start = parts[1].length + 3
  const host = start + parts[2].lastIndexOf('@') + 1
  let account = ''
  if (username || password) {
    const secret = password ? ':' + encodeURIComponent(password) : ''
    account = encodeURIComponent(username) + secret + '@'
  }
  return raw.slice(0, start) + account + raw.slice(host)
}

export function proxySuggestion(type, value) {
  const text = String(value || '').trim()
  if (!text || text.includes('://') || /[@?#/\\\s]/.test(text)) return ''
  const candidate = (type === 'http' ? 'http://' : 'socks5://') + text
  return parseProxyAddress(candidate)?.address || ''
}
