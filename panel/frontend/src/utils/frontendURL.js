export function hasPrivateURLParts(value) {
  const raw = String(value || '').trim()
  const authority = raw.replace(/^https?:\/\//i, '').split(/[/?#]/, 1)[0]
  return authority.includes('@') || raw.includes('#')
}

export function parseFrontendURL(value, useHTTPS) {
  const raw = String(value || '').trim()
  const https = useHTTPS == null ? !/^http:\/\//i.test(raw) : Boolean(useHTTPS)
  const invalid = { raw, href: '', https, host: '' }
  if (!raw || hasPrivateURLParts(raw) || /[\s\\]/.test(raw)) return invalid
  const endpoint = raw.replace(/^https?:\/\//i, '')
  if (/^[/?#]|^[a-z][a-z0-9+.-]*:\/\//i.test(endpoint) || /^https?:(?!\/\/)/i.test(raw)) return invalid

  // Use the selected scheme before parsing. Otherwise URL() could strip a
  // port that was the previous protocol's default, e.g. http://host:80.
  try {
    const url = new URL((https ? 'https://' : 'http://') + endpoint)
    if (url.username || url.password || url.port === '0') return invalid
    const path = url.pathname + url.search
    return {
      raw,
      href: url.origin + (path === '/' ? '' : path),
      https,
      host: url.host
    }
  } catch {
    return invalid
  }
}

export function buildFrontendURL(value, https) {
  return parseFrontendURL(value, https).href
}
