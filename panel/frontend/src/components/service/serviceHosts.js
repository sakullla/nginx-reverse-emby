// Keep an explicitly bound loopback interface distinct from a node's
// advertised address. Neither wildcards nor loopback metadata are public.
export function isWildcardHost(value) {
  const host = String(value ?? '').trim()
  return !host || /^(?:0\.0\.0\.0|\[?::\]?|(?:0+:){7}0+|\*)$/.test(host)
}

export function normalizedHost(value) {
  const host = String(value ?? '').trim().replace(/^\[(.+)\]$/, '$1')
  if (!/^[a-z0-9:][a-z0-9.:-]*$/i.test(host)) return ''
  try {
    const parsed = new URL(`http://${host.includes(':') ? `[${host}]` : host}`)
    return isWildcardHost(parsed.hostname) ? '' : parsed.hostname
  } catch {
    return ''
  }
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
  return service?.kind === 'port' && isLoopbackHost(service.entry?.listen_host)
}
