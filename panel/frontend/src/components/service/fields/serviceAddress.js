import { isWildcardHost } from '../serviceHosts.js'

// The HTTP proxy routes by path prefix. A query on the configured URL would
// be replaced by the client's query. Reject it before URL() can normalize it.
const SCHEME_WORDS = /^(https?|ftp|ws|wss|mailto|tcp|udp)$/i
const HOST_PORT = /^(\[[^\]]+\]|[^:/\s]+):([0-9]+)$/

export function isValidPort(value) {
  const raw = String(value ?? '').trim()
  return /^\d{1,5}$/.test(raw) && Number(raw) >= 1 && Number(raw) <= 65535
}

export function parseWebAddress(value) {
  const raw = String(value ?? '').trim()
  const match = /^(https?):\/\/(\[[^\]]+\]|[^:/?#]+)(?::([0-9]+))?(\/.*)?$/i.exec(raw)
  if (!match || /[\s\\?#]/.test(raw)) return null
  const [, scheme, host, port, path = ''] = match
  if (/[@%*]/.test(host) || host.startsWith('.') || host.includes('..') || (port && !isValidPort(port))) return null
  try {
    const url = new URL(raw)
    // The URL constructor also accepts non-decimal and partial IPv4 literals.
    // Do not send a different host to the proxy than the user saw in the UI.
    if (/^\d+(\.\d+){3}$/.test(url.hostname) && url.hostname !== host) return null
    if (!url.hostname || url.hostname.includes('*')) return null
    if (/(^|\/)\.{1,2}(\/|$)|\/\//.test(decodeURIComponent(path)) || /%2f|%5c/i.test(path)) return null
    const protocol = scheme.toLowerCase()
    return {
      protocol, host, port: Number(port || (protocol === 'https' ? 443 : 80)), path,
      unspecifiedHost: isWildcardHost(url.hostname)
    }
  } catch {
    return null
  }
}

// A listener can bind to all interfaces. A client needs a concrete host.
export function parseWebClientAddress(value) {
  const parsed = parseWebAddress(value)
  return parsed?.unspecifiedHost ? null : parsed
}

export function normalizeWebBackendUrl(value) {
  const raw = String(value ?? '').trim()
  const match = HOST_PORT.exec(raw.split('/')[0])
  if (!match || SCHEME_WORDS.test(match[1])) return raw
  const withScheme = `http://${raw}`
  return parseWebAddress(withScheme) ? withScheme : raw
}

// A raw IPv6 address belongs in the host field. Only [IPv6]:port is a
// combined address. Never infer a port from the last IPv6 group.
export function isValidPortHost(value) {
  const raw = String(value ?? '').trim()
  if (!raw || /[\s\\/?#@%*]/.test(raw) || (raw.startsWith('[') && !raw.endsWith(']'))) return false
  const host = raw.includes(':') && !raw.startsWith('[') ? `[${raw}]` : raw
  return Boolean(parseWebAddress(`http://${host}`))
}

// Listener syntax is shared with the paste parser. Only a backend must
// identify a specific host that the connecting node can dial.
export function portBackendHostIssue({ host, conflict }) {
  if (conflict) return 'portConflict'
  if (host && isWildcardHost(host)) return 'unspecifiedPortBackend'
  return isValidPortHost(host) ? '' : 'portHost'
}

export function parseHostPort(value) {
  const match = HOST_PORT.exec(String(value ?? '').trim())
  if (!match || SCHEME_WORDS.test(match[1]) || !isValidPortHost(match[1]) || !isValidPort(match[2])) return null
  return { host: match[1].replace(/^\[|\]$/g, ''), port: String(Number(match[2])) }
}

// L4 uses net.JoinHostPort, so store an unbracketed IPv6 host. Preserve
// conflicting input so the user can reconcile both fields before submission.
export function portHost(value) {
  const raw = String(value ?? '').trim()
  return raw.startsWith('[') && isValidPortHost(raw) ? raw.slice(1, -1) : raw
}

export function portTarget(target) {
  const host = portHost(target?.host)
  const port = String(target?.port ?? '').trim()
  const parsed = parseHostPort(host)
  if (!parsed) return { host, port }
  if (port && (!isValidPort(port) || Number(parsed.port) !== Number(port))) return { host, port, conflict: true }
  return parsed
}
