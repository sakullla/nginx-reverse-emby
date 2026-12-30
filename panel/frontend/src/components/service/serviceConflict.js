// servicespec.FieldError carries only field and message. Match the complete
// known conflict messages before removing URL fragments, which would also
// remove the # in a service number. Never build a link from free-form text.
const conflictFormats = [
  ['domain', /^frontend_url conflicts with existing service #(?<id>[1-9]\d*)$/],
  ['redirect', /^redirect_http_to_https conflicts with existing service #(?<id>[1-9]\d*) on port 80$/],
  ['redirect', /^https listener on port 80 conflicts with redirect_http_to_https of service #(?<id>[1-9]\d*)$/],
  ['redirect', /^redirect_http_to_https conflicts with https listener on port 80: service #(?<id>[1-9]\d*)$/],
  ['port', /^listen (?<protocol>tcp|udp|tcp_udp):(?<address>[\w.:%[\]-]+) conflicts with service #(?<id>[1-9]\d*)$/i],
  ['port', /^(?<protocol>tcp|udp|tcp_udp)\/(?<address>\d+) is already used by service #(?<id>[1-9]\d*)$/i],
  ['sni', /^tls_sni listen (?<protocol>tcp):(?<address>[\w.:%[\]-]+) has conflicting SNI route with service #(?<id>[1-9]\d*)$/i],
  ['relayPort', /^port (?<address>\d+) is already used by service #(?<id>[1-9]\d*) on node [\w.-]+$/],
  ['port', /^(?:HTTP https? ingress|service #\d+) conflicts with service #(?<id>[1-9]\d*) on (?<protocol>tcp|udp) (?<address>[\w.:%[\]-]+)$/i]
]

export function parseServiceConflict(message) {
  for (const [key, pattern] of conflictFormats) {
    const match = pattern.exec(message)
    if (!match) continue
    const { id, protocol, address } = match.groups
    const label = protocol?.toUpperCase().replace('TCP_UDP', 'TCP + UDP')
    return { key, id, address: [label, address].filter(Boolean).join(' ') }
  }
  return null
}
