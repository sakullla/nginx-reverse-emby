function normalizePort(raw) {
  const text = String(raw ?? '').trim()
  if (!text) return null
  if (!/^\d+$/.test(text)) return null
  const port = Number(text)
  if (!Number.isInteger(port) || port < 1 || port > 65535) return null
  return port
}

export function parsePublicEndpoint(value) {
  const input = String(value ?? '').trim()
  if (!input) {
    return {
      publicHost: '',
      publicPort: null,
      isValid: true
    }
  }

  if (input.startsWith('[')) {
    const closing = input.indexOf(']')
    if (closing <= 1) {
      return {
        publicHost: '',
        publicPort: null,
        isValid: false
      }
    }

    const host = input.slice(1, closing).trim()
    const rest = input.slice(closing + 1).trim()
    if (!host.includes(':')) {
      return { publicHost: '', publicPort: null, isValid: false }
    }
    if (!rest) {
      return {
        publicHost: host,
        publicPort: null,
        isValid: Boolean(host)
      }
    }
    if (!rest.startsWith(':')) {
      return {
        publicHost: '',
        publicPort: null,
        isValid: false
      }
    }

    const port = normalizePort(rest.slice(1))
    return {
      publicHost: host,
      publicPort: port,
      isValid: Boolean(host) && port != null
    }
  }

  if (/[\[\]]/.test(input)) {
    return { publicHost: '', publicPort: null, isValid: false }
  }
  const parts = input.split(':')
  if (parts.length === 1) {
    return {
      publicHost: parts[0].trim(),
      publicPort: null,
      isValid: Boolean(parts[0].trim())
    }
  }

  if (parts.length > 2) {
    return {
      publicHost: input,
      publicPort: null,
      isValid: true
    }
  }

  if (parts.length !== 2) {
    return {
      publicHost: '',
      publicPort: null,
      isValid: false
    }
  }

  const host = parts[0].trim()
  const port = normalizePort(parts[1])
  return {
    publicHost: host,
    publicPort: port,
    isValid: Boolean(host) && port != null
  }
}

export function buildPublicEndpoint(state = {}) {
  const host = String(state?.public_host ?? '').trim().replace(/^\[([^\]]+)\]$/, '$1')
  const port = normalizePort(state?.public_port)
  if (!host) return ''
  if (port == null) return host
  if (host.includes(':')) return `[${host}]:${port}`
  return `${host}:${port}`
}

// An unspecified bind address accepts connections locally but is never a dialable endpoint.
export function listenerEndpoint(listener = {}) {
  const hosts = [
    listener.public_host,
    ...normalizeBindHosts(listener.bind_hosts),
    listener.listen_host
  ]
  const host = hosts.map(value => String(value ?? '').trim())
    .find(value => value && !['-', '—', '*', '0.0.0.0', '::', '[::]'].includes(value))
  return buildPublicEndpoint({
    public_host: host,
    public_port: normalizePort(listener.public_port) ?? listener.listen_port
  })
}

export function normalizeBindHosts(value) {
  const rows = Array.isArray(value)
    ? value
    : String(value ?? '').split(/\r?\n/)
  const deduped = []
  const seen = new Set()
  for (const row of rows) {
    const host = String(row ?? '').trim()
    if (!host || seen.has(host)) continue
    seen.add(host)
    deduped.push(host)
  }
  return deduped
}

export function buildBindHostsText(bindHosts) {
  return normalizeBindHosts(bindHosts).join('\n')
}

export function isConcreteCertificateHost(value) {
  const host = String(value || '').trim().replace(/^\[|\]$/g, '')
  const ipv4 = parseIPv4CertificateHost(host)
  if (ipv4) return ipv4 !== '0.0.0.0'
  if (/^\d+(?:\.\d+){3}$/.test(host)) return false
  if (host.includes(':')) {
    if (!/^[\da-f:.]+$/i.test(host)) return false
    try {
      const parsed = new URL(`http://[${host}]/`)
      return parsed.hostname !== '[::]'
    } catch {
      return false
    }
  }
  const dnsHost = host.toLowerCase().replace(/\.$/, '')
  if (!dnsHost || dnsHost.length > 253) return false
  return dnsHost.split('.').every((label) => (
    label.length > 0
    && label.length <= 63
    && /^[a-z0-9](?:[a-z0-9-]*[a-z0-9])?$/.test(label)
  ))
}

function parseIPv4CertificateHost(host) {
  const labels = host.split('.')
  if (labels.length !== 4 || labels.some((label) => !/^\d{1,3}$/.test(label))) return ''
  const octets = labels.map(Number)
  if (octets.some((octet) => octet > 255)) return ''
  return octets.join('.')
}

// Never echo userinfo, paths or query strings in a paste suggestion. A URL
// without an explicit port keeps the listener's own port.
export function suggestPublicEndpoint(raw) {
  const match = /^https?:\/\/([^/?#\s\\]+)(?:[/?#]|$)/i.exec(String(raw || '').trim())
  if (!match || match[1].includes('@')) return ''
  const { publicHost, publicPort, isValid } = parsePublicEndpoint(match[1])
  if (!isValid || !isConcreteCertificateHost(publicHost)) return ''
  return buildPublicEndpoint({ public_host: publicHost, public_port: publicPort })
}

// A wildcard bind already includes every concrete address of its family.
// Keep the user's choice of interfaces until they explicitly remove a duplicate.
export function redundantBindHost(hosts) {
  const ipv4 = hosts.includes('0.0.0.0')
  const ipv6 = hosts.includes('::')
  if (!ipv4 && !ipv6) return null
  for (const host of hosts) {
    if (ipv4 && host !== '0.0.0.0' && parseIPv4CertificateHost(host)) return { wildcard: '0.0.0.0', host }
    if (ipv6 && host.includes(':') && isConcreteCertificateHost(host)) return { wildcard: '::', host }
  }
  return null
}
