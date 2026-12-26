const schemes = { socks: ['socks', 'socks5', 'socks5h'], http: ['http'] }

// URL.port hides an explicit :80 on HTTP URLs. The control plane requires
// an explicit port and compares the original string when retaining a secret.
export function parseProxyAddress(value) {
  const raw = String(value || '').trim()
  const parts = raw.match(/^([a-z][a-z\d+.-]*):\/\/([^/?#\\\s]+)(?:[/?#]|$)/i)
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
