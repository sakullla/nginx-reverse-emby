// URL normalizes both IPv4-mapped 0.0.0.0 and its hexadecimal forms to
// [::ffff:0:0]. Like [::], this can be a binding but never a destination.
const unspecifiedHosts = new Set(['0.0.0.0', '[::]', '[::ffff:0:0]'])

function canonicalHost(value) {
  const host = String(value ?? '').trim().replace(/^\[(.+)\]$/, '$1')
  if (!/^[a-z0-9:][a-z0-9.:-]*$/i.test(host)) return ''
  try {
    return new URL(`http://${host.includes(':') ? `[${host}]` : host}`).hostname
  } catch {
    return ''
  }
}

export function isWildcardHost(value) {
  const host = String(value ?? '').trim()
  return !host || host === '*' || unspecifiedHosts.has(host.includes(':') ? canonicalHost(host) : host)
}

export function normalizedHost(value) {
  const host = canonicalHost(value)
  return unspecifiedHosts.has(host) ? '' : host
}

export function isLoopbackHost(value) {
  const host = String(value ?? '').trim().toLowerCase()
  if (host === 'localhost' || host === 'localhost.') return true
  if (host.startsWith('127.')) return /^127\.\d+\.\d+\.\d+$/.test(normalizedHost(host))
  if (!host.includes(':')) return false
  const ipv6 = normalizedHost(host)
  return ipv6 === '[::1]' || /^\[::ffff:7f[0-9a-f]{2}:/.test(ipv6)
}

export function isLoopbackEntry(service) {
  if (service?.kind === 'port') return isLoopbackHost(service.entry?.listen_host)
  if (service?.kind !== 'web' || !service.entry?.frontend_url) return false
  try {
    return isLoopbackHost(new URL(service.entry.frontend_url).hostname)
  } catch {
    return false
  }
}
