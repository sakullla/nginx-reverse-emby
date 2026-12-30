// Keep pasted URLs out of certificate names. Only use an extracted host after
// the user accepts the suggestion, without echoing the URL or its credentials.
function isIpAddress(value) {
  if (/^\d{1,3}(\.\d{1,3}){3}$/.test(value)) return value.split('.').every(part => Number(part) < 256)
  if (!value.includes(':') || !/^[a-f\d:.]+$/i.test(value)) return false
  try {
    return new URL('http://[' + value + ']/').hostname.startsWith('[')
  } catch {
    return false
  }
}

export function certificateHostProblem(value) {
  const text = value.trim()
  if (!text) return 'domainRequired'
  if (isIpAddress(text)) return ''
  if (/^[\d.]+$/.test(text) && text.split('.').length === 4) return 'invalidIp'
  if (/[\s/?#@,:[\]\\]/.test(text) || text.startsWith('.') || text.includes('..')) return 'hostOnly'
  if (text.includes('*') && !/^\*\.[^*]+$/.test(text)) return 'wildcardPosition'
  return ''
}

export function certificateHostFix({ domain, scope, issuer_mode, certificate_type }) {
  const text = domain.trim()
  if (!text) return null
  let host = text
  if (!isIpAddress(text) && /[/:@?#\[\]]/.test(text)) {
    try {
      const withScheme = /^[a-z][\w+.-]*:\/\//i.test(text)
      const url = new URL(withScheme ? text : 'https://' + text.replace(/^\/\//, ''))
      host = url.hostname.replace(/^\[|\]$/g, '')
      if (!host || certificateHostProblem(host)) return null
    } catch {
      return null
    }
  }
  if (certificateHostProblem(host)) return null
  const nextScope = isIpAddress(host) ? 'ip' : 'domain'
  const needsDns = host.startsWith('*.') && certificate_type === 'acme' && issuer_mode === 'local_http01'
  const mode = nextScope === 'ip' ? 'local_http01' : needsDns ? 'master_cf_dns' : issuer_mode
  const changes = { domain: host, scope: nextScope, issuer_mode: mode }
  if (text !== host) return { reason: 'urlDetected', action: 'useHost', changes }
  if (needsDns) return { reason: 'wildcardDns', action: 'useDns', changes }
  if (scope === nextScope) return null
  return nextScope === 'ip'
    ? { reason: 'ipDetected', action: 'useIp', changes }
    : { reason: 'domainDetected', action: 'useDomain', changes }
}

// Only check the container and the destination field. Certificate parsing,
// matching and trust decisions belong to the control plane.
export function materialProblem(field, value, fromFile = false) {
  const key = field === 'private_key_pem'
  const text = value.trim()
  const isKey = /-----BEGIN (?:[A-Z0-9]+ )*PRIVATE KEY-----/.test(text)
  const isCert = text.includes('-----BEGIN CERTIFICATE-----')
  if (isKey && !key) return 'privateInCertificate'
  if (isCert && key) return 'certificateInPrivate'
  if (!fromFile && !text.includes('-----BEGIN ')) return ''
  const complete = key
    ? isKey && /-----END (?:[A-Z0-9]+ )*PRIVATE KEY-----/.test(text)
    : isCert && text.includes('-----END CERTIFICATE-----')
  return complete ? '' : 'invalidPemFile'
}
