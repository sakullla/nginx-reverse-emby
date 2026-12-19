// Pure form draft model for Service creation wizard and Service advanced editor.
// Converts between ServiceView (API) <-> editable draft <-> ServiceInput (POST/PUT).
import { serviceInputFromView } from '../../../api/serviceModel'

export const SECURITY_HEADER_PRESETS = Object.freeze({
  off: {
    hsts: false,
    hsts_max_age: 31536000,
    hsts_include_subdomains: false,
    hsts_preload: false,
    x_frame_options: '',
    referrer_policy: ''
  },
  standard: {
    hsts: true,
    hsts_max_age: 31536000,
    hsts_include_subdomains: true,
    hsts_preload: false,
    x_frame_options: 'SAMEORIGIN',
    referrer_policy: 'strict-origin-when-cross-origin'
  },
  strict: {
    hsts: true,
    hsts_max_age: 63072000,
    hsts_include_subdomains: true,
    hsts_preload: true,
    x_frame_options: 'DENY',
    referrer_policy: 'no-referrer'
  }
})

export const REFERRER_POLICY_OPTIONS = Object.freeze([
  '',
  'no-referrer',
  'no-referrer-when-downgrade',
  'origin',
  'origin-when-cross-origin',
  'same-origin',
  'strict-origin',
  'strict-origin-when-cross-origin',
  'unsafe-url'
])

export const USER_AGENT_PRESETS = Object.freeze([
  { id: 'pass', value: '' },
  { id: 'chrome', value: 'Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/128.0.0.0 Safari/537.36' },
  { id: 'emby', value: 'Emby/4.8.0' },
  { id: 'curl', value: 'curl/8.7.1' }
])

function clone(value) {
  return value == null ? value : JSON.parse(JSON.stringify(value))
}

function text(value) {
  return value == null ? '' : String(value).trim()
}

export function splitListText(raw) {
  if (Array.isArray(raw)) return raw.map(text).filter(Boolean)
  return text(raw)
    .split(/[\r\n,]+/)
    .map((item) => item.trim())
    .filter(Boolean)
}

export function joinListText(list) {
  return Array.isArray(list) ? list.map(text).filter(Boolean).join('\n') : ''
}

export function tristateFromBool(value) {
  if (value === true) return 'on'
  if (value === false) return 'off'
  return 'inherit'
}

export function boolFromTristate(value) {
  if (value === 'on') return true
  if (value === 'off') return false
  return null
}

export function splitFrontendUrl(raw = '') {
  const value = text(raw)
  if (/^http:\/\//i.test(value)) return { protocol: 'http://', hostPath: value.slice(7) }
  if (/^https:\/\//i.test(value)) return { protocol: 'https://', hostPath: value.slice(8) }
  return { protocol: 'https://', hostPath: value }
}

export function composeFrontendUrl(protocol, hostPath) {
  const cleanHost = text(hostPath).replace(/^https?:\/\//i, '')
  if (!cleanHost) return ''
  const proto = protocol === 'http://' ? 'http://' : 'https://'
  return `${proto}${cleanHost}`
}

export function isHttpsUrl(url) {
  return /^https:\/\/[^\s/]+/i.test(text(url))
}

export function isValidHttpUrl(url) {
  try {
    const parsed = new URL(text(url))
    return (parsed.protocol === 'http:' || parsed.protocol === 'https:') && Boolean(parsed.host)
  } catch {
    return false
  }
}

export function createEmptyDraft(kind = 'web', { entryAgentId = '' } = {}) {
  const normalizedKind = kind === 'port' ? 'port' : 'web'
  return {
    kind: normalizedKind,
    name: '',
    entry_agent_id: text(entryAgentId),
    service_agent_id: '',
    enabled: true,
    tags_text: '',
    cutover_mode: 'replace',

    // Web entry
    frontend_protocol: 'https://',
    frontend_host: '',
    redirect_http_to_https: true,
    redirect_http_status: 301,
    http3_mode: 'inherit',

    // Port entry
    protocol: 'tcp',
    listen_mode: 'tcp',
    listen_host: '0.0.0.0',
    listen_port: '',
    port_range_enabled: false,
    listen_port_end: '',
    backend_port_mode: 'offset',
    sni_hosts_text: '',
    sni_default: false,
    proxy_entry_auth: {
      enabled: false,
      username: '',
      password: ''
    },

    // Backends & load balancing
    web_backend_mode: 'url',
    web_backends: [{ url: '' }],
    plugin_provider: {
      instance_id: '',
      provider_id: ''
    },
    port_backends: [{ host: '', port: '' }],
    load_balancing_strategy: 'adaptive',

    // Routing
    path_mode: 'auto',
    relay_layers: [],
    relay_obfs: false,
    relay_listen_port: '',
    relay_public_host: '',
    egress_profile_id: '',

    // Web options
    basic_auth: {
      enabled: false,
      realm: 'Restricted',
      users: []
    },
    custom_headers: [],
    response_headers: [],
    security_headers: { ...SECURITY_HEADER_PRESETS.off },
    cors: {
      enabled: false,
      allow_origins_text: '',
      allow_methods_text: 'GET, POST, PUT, DELETE, OPTIONS',
      allow_headers_text: '',
      expose_headers_text: '',
      allow_credentials: false,
      max_age: 600
    },
    upstream_tls: {
      insecure_skip_verify: false,
      server_name: ''
    },
    timeouts: {
      dial_ms: '',
      tls_handshake_ms: '',
      response_header_ms: ''
    },
    pass_proxy_headers: false,
    proxy_redirect: true,
    rillight_acceleration: false,
    user_agent: '',
    trusted_proxy_ranges_text: '',

    // Port options
    proxy_protocol: {
      decode: false,
      send: false,
      trusted_peers_text: ''
    },

    // Policy & logging
    policy_ref_id: '',
    policy_ref_overlay_text: '',
    _original_policy_ref: null,
    access_log_mode: 'inherit',
    legacy_unmapped: null
  }
}

export function draftFromServiceView(view = {}) {
  const input = serviceInputFromView(view)
  const draft = createEmptyDraft(input.kind || 'web', { entryAgentId: input.entry_agent_id })
  draft.name = text(input.name)
  draft.service_agent_id = text(input.service_agent_id)
  draft.enabled = input.enabled !== false
  draft.tags_text = (input.tags || []).join(', ')

  const entry = input.entry || {}
  if (draft.kind === 'web') {
    const split = splitFrontendUrl(entry.frontend_url)
    draft.frontend_protocol = split.protocol
    draft.frontend_host = split.hostPath
    draft.redirect_http_to_https = entry.redirect_http_to_https === true
    draft.redirect_http_status = Number(entry.redirect_http_status) === 308 ? 308 : 301
    draft.http3_mode = tristateFromBool(entry.http3_enabled)

    const backends = Array.isArray(input.backends) ? input.backends : []
    const pluginBackend = backends.find((item) => item?.kind === 'plugin_provider' || item?.plugin_provider)
    if (pluginBackend?.plugin_provider) {
      draft.web_backend_mode = 'plugin_provider'
      draft.plugin_provider = {
        instance_id: text(pluginBackend.plugin_provider.instance_id),
        provider_id: text(pluginBackend.plugin_provider.provider_id)
      }
      draft.web_backends = [{ url: '' }]
    } else {
      draft.web_backend_mode = 'url'
      draft.web_backends = backends.length
        ? backends.map((item) => ({ url: text(item?.url) }))
        : [{ url: '' }]
    }
  } else {
    draft.protocol = text(entry.protocol).toLowerCase() === 'udp' ? 'udp' : 'tcp'
    draft.listen_mode = ['tcp', 'tls_sni', 'proxy'].includes(text(entry.listen_mode).toLowerCase())
      ? text(entry.listen_mode).toLowerCase()
      : 'tcp'
    draft.listen_host = text(entry.listen_host) || '0.0.0.0'
    draft.listen_port = entry.listen_port ? String(entry.listen_port) : ''
    const portEnd = Number(entry.listen_port_end) || 0
    draft.port_range_enabled = draft.listen_mode === 'tcp' && portEnd > Number(entry.listen_port || 0)
    draft.listen_port_end = draft.port_range_enabled ? String(portEnd) : ''
    draft.backend_port_mode = text(entry.backend_port_mode).toLowerCase() === 'fixed' ? 'fixed' : 'offset'
    draft.sni_hosts_text = joinListText(entry.sni_hosts)
    draft.sni_default = entry.sni_default === true
    draft.proxy_entry_auth = {
      enabled: entry.proxy_entry_auth?.enabled === true,
      username: text(entry.proxy_entry_auth?.username),
      password: ''
    }

    const backends = Array.isArray(input.backends) ? input.backends : []
    draft.port_backends = backends.length
      ? backends.map((item) => ({ host: text(item?.host), port: item?.port ? String(item.port) : '' }))
      : [{ host: '', port: '' }]
  }

  draft.load_balancing_strategy = ['adaptive', 'round_robin', 'random'].includes(input.load_balancing?.strategy)
    ? input.load_balancing.strategy
    : 'adaptive'

  const routing = input.routing || {}
  draft.path_mode = ['auto', 'direct', 'relay', 'custom'].includes(routing.path_mode) ? routing.path_mode : 'auto'
  draft.relay_layers = Array.isArray(routing.relay_layers)
    ? routing.relay_layers.map((layer) => (Array.isArray(layer) ? layer.map((id) => Number(id)).filter((id) => id > 0) : [])).filter((layer) => layer.length > 0)
    : []
  draft.relay_obfs = routing.relay_obfs === true
  draft.relay_listen_port = routing.relay_listen_port ? String(routing.relay_listen_port) : ''
  draft.relay_public_host = text(routing.relay_public_host)
  draft.egress_profile_id = input.egress_profile_id != null ? String(input.egress_profile_id) : ''

  const options = input.options || {}
  if (options.basic_auth) {
    draft.basic_auth = {
      enabled: options.basic_auth.enabled === true,
      realm: text(options.basic_auth.realm) || 'Restricted',
      users: Array.isArray(options.basic_auth.users)
        ? options.basic_auth.users.map((user) => ({ username: text(user?.username), password: '', existing: true }))
        : []
    }
  }
  draft.custom_headers = Array.isArray(options.custom_headers)
    ? options.custom_headers.map((item) => ({ name: text(item?.name), value: String(item?.value ?? '') }))
    : []
  draft.response_headers = Array.isArray(options.response_headers)
    ? options.response_headers.map((item) => ({
      name: text(item?.name),
      value: String(item?.value ?? ''),
      operation: ['set', 'add', 'delete'].includes(item?.operation) ? item.operation : 'set'
    }))
    : []
  if (options.security_headers) {
    draft.security_headers = {
      hsts: options.security_headers.hsts === true,
      hsts_max_age: Number(options.security_headers.hsts_max_age) || 31536000,
      hsts_include_subdomains: options.security_headers.hsts_include_subdomains === true,
      hsts_preload: options.security_headers.hsts_preload === true,
      x_frame_options: text(options.security_headers.x_frame_options).toUpperCase(),
      referrer_policy: text(options.security_headers.referrer_policy).toLowerCase()
    }
  }
  if (options.cors) {
    draft.cors = {
      enabled: options.cors.enabled === true,
      allow_origins_text: joinListText(options.cors.allow_origins),
      allow_methods_text: joinListText(options.cors.allow_methods),
      allow_headers_text: joinListText(options.cors.allow_headers),
      expose_headers_text: joinListText(options.cors.expose_headers),
      allow_credentials: options.cors.allow_credentials === true,
      max_age: Number(options.cors.max_age) || 0
    }
  }
  if (options.upstream_tls) {
    draft.upstream_tls = {
      insecure_skip_verify: options.upstream_tls.insecure_skip_verify === true,
      server_name: text(options.upstream_tls.server_name)
    }
  }
  if (options.timeouts) {
    draft.timeouts = {
      dial_ms: options.timeouts.dial_ms ? String(options.timeouts.dial_ms) : '',
      tls_handshake_ms: options.timeouts.tls_handshake_ms ? String(options.timeouts.tls_handshake_ms) : '',
      response_header_ms: options.timeouts.response_header_ms ? String(options.timeouts.response_header_ms) : ''
    }
  }
  draft.pass_proxy_headers = options.pass_proxy_headers === true
  draft.proxy_redirect = options.proxy_redirect !== false
  draft.rillight_acceleration = options.rillight_acceleration === true
  draft.user_agent = text(options.user_agent)
  draft.trusted_proxy_ranges_text = joinListText(options.trusted_proxy_ranges)

  const pp = options.tuning?.proxy_protocol
  if (pp) {
    draft.proxy_protocol = {
      decode: pp.decode === true,
      send: pp.send === true,
      trusted_peers_text: joinListText(pp.trusted_peers)
    }
  }

  if (input.policy_ref) {
    draft._original_policy_ref = clone(input.policy_ref)
    draft.policy_ref_id = text(input.policy_ref.id)
    if (input.policy_ref.overlay !== undefined && input.policy_ref.overlay !== null) {
      draft.policy_ref_overlay_text = typeof input.policy_ref.overlay === 'string'
        ? input.policy_ref.overlay
        : JSON.stringify(input.policy_ref.overlay, null, 2)
    }
  }
  draft.access_log_mode = tristateFromBool(input.access_log_enabled)
  if (options.legacy_unmapped && Object.keys(options.legacy_unmapped).length > 0) {
    draft.legacy_unmapped = clone(options.legacy_unmapped)
  }

  return draft
}

/**
 * Clone an existing ServiceView into a new-service draft:
 * - Preserves non-conflicting configuration (backends, advanced options, nodes, tags, routing).
 * - Clears conflict-prone entry identifiers (web domain, port listen port/range, TLS SNI hosts/default, relay listen port).
 * - Appends a copy suffix to the name when present.
 * - Drops control-plane/legacy-migration artifacts and marks basic_auth users as non-existing so passwords can be re-entered if needed.
 */
export function cloneDraftFromServiceView(view = {}, { copySuffix = ' (Copy)' } = {}) {
  const draft = draftFromServiceView(view)
  draft.enabled = true
  const baseName = text(draft.name)
  const suffix = typeof copySuffix === 'string' && copySuffix ? copySuffix : ' (Copy)'
  if (baseName) {
    draft.name = baseName.endsWith(suffix) ? baseName : `${baseName}${suffix}`
  }
  if (draft.kind === 'web') {
    draft.frontend_host = ''
  } else {
    draft.listen_port = ''
    draft.listen_port_end = ''
    if (draft.listen_mode === 'tls_sni') {
      draft.sni_hosts_text = ''
      draft.sni_default = false
    }
  }
  draft.relay_listen_port = ''
  draft.legacy_unmapped = null
  draft._original_policy_ref = null
  if (draft.basic_auth && Array.isArray(draft.basic_auth.users)) {
    draft.basic_auth.users = draft.basic_auth.users.map((user) => ({
      username: text(user?.username),
      password: '',
      existing: false
    }))
  }
  return draft
}

function parseOptionalInt(raw) {
  const s = text(raw)
  if (!s) return 0
  const n = Number(s)
  return Number.isInteger(n) ? n : 0
}

export function parsePolicyOverlay(raw) {
  const trimmed = text(raw)
  if (!trimmed) return { ok: true, value: undefined }
  try {
    return { ok: true, value: JSON.parse(trimmed) }
  } catch {
    return { ok: false, value: undefined }
  }
}

export function hasInvalidPolicyOverlay(draft) {
  if (!draft || !text(draft.policy_ref_id)) return false
  return !parsePolicyOverlay(draft.policy_ref_overlay_text).ok
}

export function canUseRelayObfs(draft) {
  if (!draft) return false
  if (draft.kind === 'port' && draft.protocol === 'udp') return false
  if (draft.path_mode === 'relay') return true
  if (draft.path_mode === 'custom') {
    return (draft.relay_layers || []).some((layer) => Array.isArray(layer) && layer.some((id) => Number(id) > 0))
  }
  return false
}

export function draftToServiceInput(draft, { includeCutover = false } = {}) {
  const kind = draft.kind === 'port' ? 'port' : 'web'
  const input = {
    kind,
    name: text(draft.name),
    entry_agent_id: text(draft.entry_agent_id),
    enabled: draft.enabled !== false,
    tags: splitListText(draft.tags_text),
    entry: {},
    backends: [],
    load_balancing: {
      strategy: ['adaptive', 'round_robin', 'random'].includes(draft.load_balancing_strategy)
        ? draft.load_balancing_strategy
        : 'adaptive'
    },
    routing: {
      path_mode: ['auto', 'direct', 'relay', 'custom'].includes(draft.path_mode) ? draft.path_mode : 'auto'
    },
    options: {}
  }

  const serviceAgent = text(draft.service_agent_id)
  if (serviceAgent && serviceAgent !== input.entry_agent_id) {
    input.service_agent_id = serviceAgent
  }

  if (kind === 'web') {
    const frontendUrl = composeFrontendUrl(draft.frontend_protocol, draft.frontend_host)
    const https = isHttpsUrl(frontendUrl)
    input.entry = {
      frontend_url: frontendUrl
    }
    if (https && draft.redirect_http_to_https) {
      input.entry.redirect_http_to_https = true
      input.entry.redirect_http_status = Number(draft.redirect_http_status) === 308 ? 308 : 301
    }
    const http3 = boolFromTristate(draft.http3_mode)
    if (https && http3 !== null) {
      input.entry.http3_enabled = http3
    }

    if (draft.web_backend_mode === 'plugin_provider') {
      const instanceId = text(draft.plugin_provider?.instance_id)
      const providerId = text(draft.plugin_provider?.provider_id)
      if (instanceId || providerId) {
        input.backends = [{
          kind: 'plugin_provider',
          plugin_provider: { instance_id: instanceId, provider_id: providerId }
        }]
      }
    } else {
      input.backends = (draft.web_backends || [])
        .map((item) => text(item?.url))
        .filter(Boolean)
        .map((url) => ({ url }))
    }

    const options = {
      proxy_redirect: draft.proxy_redirect !== false,
      pass_proxy_headers: draft.pass_proxy_headers === true
    }
    if (draft.rillight_acceleration) options.rillight_acceleration = true
    if (text(draft.user_agent)) options.user_agent = text(draft.user_agent)

    const trustedRanges = splitListText(draft.trusted_proxy_ranges_text)
    if (trustedRanges.length) options.trusted_proxy_ranges = trustedRanges

    const customHeaders = (draft.custom_headers || [])
      .map((item) => ({ name: text(item?.name), value: String(item?.value ?? '') }))
      .filter((item) => item.name)
    if (customHeaders.length) options.custom_headers = customHeaders

    const responseHeaders = (draft.response_headers || [])
      .map((item) => ({
        name: text(item?.name),
        value: item?.operation === 'delete' ? '' : String(item?.value ?? ''),
        operation: ['set', 'add', 'delete'].includes(item?.operation) ? item.operation : 'set'
      }))
      .filter((item) => item.name)
    if (responseHeaders.length) options.response_headers = responseHeaders

    const ba = draft.basic_auth
    if (ba && (ba.enabled || (ba.users || []).some((u) => text(u?.username)))) {
      options.basic_auth = {
        enabled: ba.enabled === true,
        realm: text(ba.realm) || 'Restricted',
        users: (ba.users || [])
          .filter((u) => text(u?.username))
          .map((u) => {
            const entryUser = { username: text(u.username) }
            if (u.password) entryUser.password = String(u.password)
            return entryUser
          })
      }
    }

    const sec = draft.security_headers
    if (sec && (sec.hsts || text(sec.x_frame_options) || text(sec.referrer_policy))) {
      options.security_headers = {
        hsts: sec.hsts === true,
        hsts_max_age: sec.hsts ? (Number(sec.hsts_max_age) || 31536000) : 0,
        hsts_include_subdomains: sec.hsts === true && sec.hsts_include_subdomains === true,
        hsts_preload: sec.hsts === true && sec.hsts_preload === true,
        x_frame_options: text(sec.x_frame_options).toUpperCase(),
        referrer_policy: text(sec.referrer_policy).toLowerCase()
      }
    }

    const cors = draft.cors
    if (cors && cors.enabled) {
      options.cors = {
        enabled: true,
        allow_origins: splitListText(cors.allow_origins_text),
        allow_methods: splitListText(cors.allow_methods_text),
        allow_headers: splitListText(cors.allow_headers_text),
        expose_headers: splitListText(cors.expose_headers_text),
        allow_credentials: cors.allow_credentials === true,
        max_age: Math.max(0, Number(cors.max_age) || 0)
      }
    }

    const tls = draft.upstream_tls
    if (tls && (tls.insecure_skip_verify || text(tls.server_name))) {
      options.upstream_tls = {
        insecure_skip_verify: tls.insecure_skip_verify === true,
        server_name: text(tls.server_name)
      }
    }

    const dial = parseOptionalInt(draft.timeouts?.dial_ms)
    const tlsHs = parseOptionalInt(draft.timeouts?.tls_handshake_ms)
    const respHdr = parseOptionalInt(draft.timeouts?.response_header_ms)
    if (dial > 0 || tlsHs > 0 || respHdr > 0) {
      options.timeouts = {}
      if (dial > 0) options.timeouts.dial_ms = dial
      if (tlsHs > 0) options.timeouts.tls_handshake_ms = tlsHs
      if (respHdr > 0) options.timeouts.response_header_ms = respHdr
    }

    if (draft.legacy_unmapped && Object.keys(draft.legacy_unmapped).length > 0) {
      options.legacy_unmapped = clone(draft.legacy_unmapped)
    }
    input.options = options
  } else {
    const protocol = draft.protocol === 'udp' ? 'udp' : 'tcp'
    const listenMode = ['tcp', 'tls_sni', 'proxy'].includes(draft.listen_mode) ? draft.listen_mode : 'tcp'
    const listenPort = parseOptionalInt(draft.listen_port)
    const entry = {
      protocol,
      listen_host: text(draft.listen_host) || '0.0.0.0',
      listen_port: listenPort,
      listen_mode: listenMode
    }

    if (listenMode === 'tcp' && draft.port_range_enabled) {
      const endPort = parseOptionalInt(draft.listen_port_end)
      if (endPort > 0) {
        entry.listen_port_end = endPort
        entry.backend_port_mode = draft.backend_port_mode === 'fixed' ? 'fixed' : 'offset'
      }
    }
    if (listenMode === 'tls_sni') {
      entry.sni_hosts = splitListText(draft.sni_hosts_text)
      entry.sni_default = draft.sni_default === true
    }
    if (listenMode === 'proxy' && draft.proxy_entry_auth?.enabled) {
      const auth = {
        enabled: true,
        username: text(draft.proxy_entry_auth.username)
      }
      if (draft.proxy_entry_auth.password) {
        auth.password = String(draft.proxy_entry_auth.password)
      }
      entry.proxy_entry_auth = auth
    }
    input.entry = entry

    if (listenMode === 'proxy') {
      input.backends = []
    } else {
      input.backends = (draft.port_backends || [])
        .map((item) => ({ host: text(item?.host), port: parseOptionalInt(item?.port) }))
        .filter((item) => item.host || item.port > 0)
    }

    const options = {}
    if (protocol === 'tcp' && draft.proxy_protocol) {
      const trustedPeers = splitListText(draft.proxy_protocol.trusted_peers_text)
      if (draft.proxy_protocol.decode || draft.proxy_protocol.send || trustedPeers.length > 0) {
        options.tuning = {
          proxy_protocol: {
            decode: draft.proxy_protocol.decode === true,
            send: draft.proxy_protocol.send === true,
            ...(trustedPeers.length ? { trusted_peers: trustedPeers } : {})
          }
        }
      }
    }
    if (draft.legacy_unmapped && Object.keys(draft.legacy_unmapped).length > 0) {
      options.legacy_unmapped = clone(draft.legacy_unmapped)
    }
    input.options = options
  }

  // Routing
  const cleanLayers = (draft.relay_layers || [])
    .map((layer) => (Array.isArray(layer) ? layer.map((id) => Number(id)).filter((id) => Number.isInteger(id) && id > 0) : []))
    .filter((layer) => layer.length > 0)
  if ((input.routing.path_mode === 'custom' || input.routing.path_mode === 'relay') && cleanLayers.length) {
    input.routing.relay_layers = cleanLayers
  }
  const relayPort = parseOptionalInt(draft.relay_listen_port)
  if (relayPort > 0) input.routing.relay_listen_port = relayPort
  if (text(draft.relay_public_host)) input.routing.relay_public_host = text(draft.relay_public_host)
  const canObfs = (kind === 'web' || input.entry.protocol === 'tcp') &&
    (input.routing.path_mode === 'relay' || (input.routing.path_mode === 'custom' && cleanLayers.length > 0))
  if (draft.relay_obfs && canObfs) {
    input.routing.relay_obfs = true
  }

  // Egress profile
  const egressId = parseOptionalInt(draft.egress_profile_id)
  if (egressId > 0) input.egress_profile_id = egressId

  // Policy ref
  const policyId = text(draft.policy_ref_id)
  if (policyId) {
    const parsedOverlay = parsePolicyOverlay(draft.policy_ref_overlay_text)
    const orig = draft._original_policy_ref
    const overlayChanged = orig
      ? text(draft.policy_ref_overlay_text) !== (orig.overlay != null ? (typeof orig.overlay === 'string' ? orig.overlay : JSON.stringify(orig.overlay, null, 2)) : '')
      : true
    if (orig && orig.id === policyId && !overlayChanged) {
      input.policy_ref = clone(orig)
    } else {
      input.policy_ref = { id: policyId }
      if (parsedOverlay.ok && parsedOverlay.value !== undefined) {
        input.policy_ref.overlay = parsedOverlay.value
      }
    }
  }

  // Access log
  const accessLog = boolFromTristate(draft.access_log_mode)
  if (accessLog !== null) input.access_log_enabled = accessLog

  if (includeCutover && ['replace', 'parallel'].includes(draft.cutover_mode)) {
    input.cutover_mode = draft.cutover_mode
  }

  return input
}

/** The 5 unified advanced WorkbenchSection keys shared by create, clone, and edit modes. */
export const WORKBENCH_SECTION_KEYS = Object.freeze([
  'accessSecurity',
  'headersCors',
  'protocolUpstream',
  'routingRelay',
  'loggingMeta'
])

/**
 * Count customized items across the 5 unified advanced workbench sections
 * (isomorphic between web & port, create & edit).
 */
export function computeWorkbenchCustomizations(draft) {
  if (!draft) {
    return {
      accessSecurity: 0,
      headersCors: 0,
      protocolUpstream: 0,
      routingRelay: 0,
      loggingMeta: 0
    }
  }
  const hasCrossNode = Boolean(text(draft.service_agent_id) && text(draft.service_agent_id) !== text(draft.entry_agent_id))
  const routingRelay =
    (hasCrossNode ? 1 : 0) +
    (draft.path_mode !== 'auto' ? 1 : 0) +
    ((draft.relay_layers || []).some((layer) => Array.isArray(layer) && layer.length > 0) ? 1 : 0) +
    (draft.relay_obfs && canUseRelayObfs(draft) ? 1 : 0) +
    (parseOptionalInt(draft.relay_listen_port) > 0 || text(draft.relay_public_host) ? 1 : 0) +
    (parseOptionalInt(draft.egress_profile_id) > 0 ? 1 : 0)

  const loggingMeta =
    (draft.access_log_mode !== 'inherit' ? 1 : 0) +
    (splitListText(draft.tags_text).length > 0 ? 1 : 0) +
    (draft.legacy_unmapped && Object.keys(draft.legacy_unmapped).length > 0 ? 1 : 0)

  if (draft.kind === 'web') {
    const sec = draft.security_headers || {}
    const accessSecurity =
      (draft.basic_auth?.enabled ? 1 : 0) +
      ((sec.hsts || text(sec.x_frame_options) || text(sec.referrer_policy)) ? 1 : 0) +
      (splitListText(draft.trusted_proxy_ranges_text).length > 0 ? 1 : 0) +
      (text(draft.policy_ref_id) ? 1 : 0)

    const headersCors =
      ((draft.custom_headers || []).some((h) => text(h.name)) ? 1 : 0) +
      ((draft.response_headers || []).some((h) => text(h.name)) ? 1 : 0) +
      (draft.cors?.enabled ? 1 : 0)

    const multiBackends = draft.web_backend_mode === 'plugin_provider' ||
      (draft.web_backends || []).filter((b) => text(b.url)).length > 1
    const protocolUpstream =
      (draft.http3_mode !== 'inherit' ? 1 : 0) +
      (draft.rillight_acceleration ? 1 : 0) +
      (draft.proxy_redirect === false ? 1 : 0) +
      (draft.pass_proxy_headers === true ? 1 : 0) +
      (text(draft.user_agent) ? 1 : 0) +
      (multiBackends ? 1 : 0) +
      (draft.load_balancing_strategy !== 'adaptive' ? 1 : 0) +
      ((draft.upstream_tls?.insecure_skip_verify || text(draft.upstream_tls?.server_name)) ? 1 : 0) +
      ((parseOptionalInt(draft.timeouts?.dial_ms) > 0 || parseOptionalInt(draft.timeouts?.tls_handshake_ms) > 0 || parseOptionalInt(draft.timeouts?.response_header_ms) > 0) ? 1 : 0)

    return {
      accessSecurity,
      headersCors,
      protocolUpstream,
      routingRelay,
      loggingMeta
    }
  }

  // Port service (same 5 isomorphic keys; headersCors is always 0 for port)
  const accessSecurity = text(draft.policy_ref_id) ? 1 : 0
  const proxyProtocolCount = draft.protocol === 'tcp'
    ? ((draft.proxy_protocol?.decode ? 1 : 0) +
      (draft.proxy_protocol?.send ? 1 : 0) +
      (splitListText(draft.proxy_protocol?.trusted_peers_text).length > 0 ? 1 : 0))
    : 0
  const protocolUpstream =
    (text(draft.listen_host) && text(draft.listen_host) !== '0.0.0.0' ? 1 : 0) +
    ((draft.port_backends || []).filter((b) => text(b.host)).length > 1 ? 1 : 0) +
    (draft.load_balancing_strategy !== 'adaptive' ? 1 : 0) +
    proxyProtocolCount

  return {
    accessSecurity,
    headersCors: 0,
    protocolUpstream,
    routingRelay,
    loggingMeta
  }
}

/**
 * Map a backend or local validation field path to either 'core' (first screen)
 * or one of the 5 unified advanced workbench sections so errors auto-expand and focus.
 */
export function workbenchSectionForFieldError(field, kind = 'web') {
  const key = text(field)
  if (!key) return 'core'
  if (
    key.startsWith('options.basic_auth') ||
    key.startsWith('options.security_headers') ||
    key.startsWith('options.trusted_proxy_ranges') ||
    key === 'policy_ref' ||
    key.startsWith('policy_ref.')
  ) {
    return 'accessSecurity'
  }
  if (
    key.startsWith('options.custom_headers') ||
    key.startsWith('options.response_headers') ||
    key.startsWith('options.cors')
  ) {
    return 'headersCors'
  }
  if (
    key === 'entry.http3_enabled' ||
    (kind === 'port' && key === 'entry.listen_host') ||
    key === 'options.rillight_acceleration' ||
    key === 'options.proxy_redirect' ||
    key === 'options.pass_proxy_headers' ||
    key === 'options.user_agent' ||
    key.startsWith('options.upstream_tls') ||
    key.startsWith('options.timeouts') ||
    key.startsWith('options.tuning') ||
    key === 'load_balancing' ||
    key.startsWith('load_balancing.')
  ) {
    return 'protocolUpstream'
  }
  if (
    key === 'entry_agent_id' ||
    key === 'service_agent_id' ||
    key === 'routing' ||
    key.startsWith('routing.') ||
    key === 'egress_profile_id'
  ) {
    return 'routingRelay'
  }
  if (
    key === 'access_log_enabled' ||
    key === 'tags' ||
    key.startsWith('tags[') ||
    key.startsWith('options.legacy_unmapped')
  ) {
    return 'loggingMeta'
  }
  return 'core'
}

/** Count customized advanced items per thematic editor section for badges & summaries. */
export function computeEditorCustomizations(draft) {
  if (!draft) return {}
  const unified = computeWorkbenchCustomizations(draft)
  if (draft.kind === 'web') {
    const protocolPerf =
      (draft.http3_mode !== 'inherit' ? 1 : 0) +
      (draft.rillight_acceleration ? 1 : 0) +
      (draft.proxy_redirect === false ? 1 : 0) +
      (draft.pass_proxy_headers === true ? 1 : 0) +
      (text(draft.user_agent) ? 1 : 0)

    const multiBackends = draft.web_backend_mode === 'plugin_provider' ||
      (draft.web_backends || []).filter((b) => text(b.url)).length > 1
    const backendsLb =
      (multiBackends ? 1 : 0) +
      (draft.load_balancing_strategy !== 'adaptive' ? 1 : 0)
    const upstreamTimeouts =
      ((draft.upstream_tls?.insecure_skip_verify || text(draft.upstream_tls?.server_name)) ? 1 : 0) +
      ((parseOptionalInt(draft.timeouts?.dial_ms) > 0 || parseOptionalInt(draft.timeouts?.tls_handshake_ms) > 0 || parseOptionalInt(draft.timeouts?.response_header_ms) > 0) ? 1 : 0)

    return {
      ...unified,
      protocolPerf,
      backendsLb,
      upstreamTimeouts
    }
  }

  // Port service sections (includes 5 unified keys + legacy keys for existing editor)
  const portEntryMode =
    (draft.listen_mode !== 'tcp' ? 1 : 0) +
    (draft.port_range_enabled ? 1 : 0) +
    (text(draft.listen_host) && text(draft.listen_host) !== '0.0.0.0' ? 1 : 0) +
    (draft.listen_mode === 'proxy' && draft.proxy_entry_auth?.enabled ? 1 : 0)

  const portBackends =
    ((draft.port_backends || []).filter((b) => text(b.host)).length > 1 ? 1 : 0) +
    (draft.load_balancing_strategy !== 'adaptive' ? 1 : 0)

  const proxyProtocol =
    (draft.proxy_protocol?.decode ? 1 : 0) +
    (draft.proxy_protocol?.send ? 1 : 0) +
    (splitListText(draft.proxy_protocol?.trusted_peers_text).length > 0 ? 1 : 0)

  return {
    ...unified,
    portEntryMode,
    portBackends,
    proxyProtocol
  }
}

export function countExpandedRelayPaths(layers) {
  if (!Array.isArray(layers) || layers.length === 0) return 0
  let paths = 1
  for (const layer of layers) {
    const count = Array.isArray(layer) ? layer.filter((id) => Number(id) > 0).length : 0
    if (count > 0) paths *= count
  }
  return paths
}
