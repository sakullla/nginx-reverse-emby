// Scenario templates, local validation and section routing for the
// single-page service publisher (ServiceCreatePage + composer/*).
import { createEmptyDraft, hasInvalidPolicyOverlay, isValidHttpUrl, splitListText } from '../fields/serviceFormModel'
import { isValidPort, isValidPortHost, normalizeWebBackendUrl, parseWebAddress, parseWebClientAddress, portBackendHostIssue, portTarget } from '../fields/serviceAddress'

/** Publisher sections, in page order. */
export const COMPOSER_SECTIONS = Object.freeze(['type', 'target', 'nodes', 'more'])

/** Debounce before the automatic POST /services/preview. */
export const PREVIEW_DEBOUNCE_MS = 600

/** localStorage key holding the last entry node used to publish. */
export const LAST_ENTRY_AGENT_KEY = 'nre_service_composer_last_entry'

/** Port range cap enforced by servicespec. */
export const PORT_RANGE_LIMIT = 1000

export const WIZARD_TEMPLATES = Object.freeze([
  {
    id: 'webEmby',
    kind: 'web',
    patch: {
      frontend_protocol: 'https://',
      redirect_http_to_https: true,
      redirect_http_status: 301,
      rillight_acceleration: true,
      proxy_redirect: true,
      pass_proxy_headers: false,
      tags_text: 'media'
    }
  },
  {
    id: 'webNas',
    kind: 'web',
    patch: {
      frontend_protocol: 'https://',
      redirect_http_to_https: true,
      redirect_http_status: 301,
      rillight_acceleration: false,
      pass_proxy_headers: false,
      tags_text: 'nas'
    }
  },
  {
    id: 'webSite',
    kind: 'web',
    patch: {
      frontend_protocol: 'https://',
      redirect_http_to_https: true,
      redirect_http_status: 301,
      rillight_acceleration: false,
      pass_proxy_headers: false,
      tags_text: 'web'
    }
  },
  {
    id: 'webCustom',
    kind: 'web',
    patch: {
      frontend_protocol: 'https://',
      redirect_http_to_https: true,
      redirect_http_status: 301,
      rillight_acceleration: false,
      pass_proxy_headers: false,
      web_backends: [{ url: '' }],
      tags_text: ''
    }
  },
  {
    id: 'portSsh',
    kind: 'port',
    patch: {
      protocol: 'tcp',
      listen_mode: 'tcp',
      listen_host: '0.0.0.0',
      listen_port: '2222',
      port_range_enabled: false,
      listen_port_end: '',
      port_backends: [{ host: '', port: '22' }],
      tags_text: 'ssh'
    }
  },
  {
    id: 'portGameTcp',
    kind: 'port',
    patch: {
      protocol: 'tcp',
      listen_mode: 'tcp',
      listen_host: '0.0.0.0',
      listen_port: '25565',
      port_range_enabled: false,
      listen_port_end: '',
      port_backends: [{ host: '', port: '25565' }],
      tags_text: 'game'
    }
  },
  {
    id: 'portRange',
    kind: 'port',
    patch: {
      protocol: 'tcp',
      listen_mode: 'tcp',
      listen_host: '0.0.0.0',
      listen_port: '30000',
      port_range_enabled: true,
      listen_port_end: '30050',
      backend_port_mode: 'offset',
      port_backends: [{ host: '', port: '30000' }],
      tags_text: 'range'
    }
  },
  {
    id: 'portDatabase',
    kind: 'port',
    patch: {
      protocol: 'tcp',
      listen_mode: 'tcp',
      listen_host: '0.0.0.0',
      listen_port: '3306',
      port_range_enabled: false,
      listen_port_end: '',
      port_backends: [{ host: '', port: '3306' }],
      tags_text: 'database'
    }
  },
  {
    id: 'portTlsSni',
    kind: 'port',
    patch: {
      protocol: 'tcp',
      listen_mode: 'tls_sni',
      listen_host: '0.0.0.0',
      listen_port: '443',
      port_range_enabled: false,
      listen_port_end: '',
      sni_hosts_text: '',
      sni_default: false,
      port_backends: [{ host: '', port: '8443' }],
      tags_text: 'tls-sni'
    }
  },
  {
    id: 'portProxy',
    kind: 'port',
    patch: {
      protocol: 'tcp',
      listen_mode: 'proxy',
      listen_host: '0.0.0.0',
      listen_port: '1080',
      port_range_enabled: false,
      listen_port_end: '',
      proxy_entry_auth: { enabled: true, username: '', password: '' },
      port_backends: [{ host: '', port: '' }],
      tags_text: 'proxy'
    }
  }
])

// Template fields that carry what the user typed (backends, ports, hosts,
// tags). A template fills them only while they are empty and never replaces
// user input. The other template fields are presets (protocol, access mode,
// redirect, tuning switches) that the template sets.
const TEMPLATE_CONTENT_KEYS = Object.freeze(['web_backends', 'port_backends', 'listen_port', 'sni_hosts_text', 'tags_text'])

function cloneValue(value) {
  return value != null && typeof value === 'object' ? JSON.parse(JSON.stringify(value)) : value
}

function sameValue(left, right) {
  return JSON.stringify(left) === JSON.stringify(right)
}

function hasUserContent(key, value) {
  if (key === 'web_backends') return (value || []).some((item) => String(item?.url || '').trim())
  if (key === 'port_backends') {
    return (value || []).some((item) => String(item?.host || '').trim() || String(item?.port ?? '').trim())
  }
  return String(value ?? '').trim() !== ''
}

/** Streamlined website scene preset IDs shown at the top of the unified workbench. */
export const WEB_SCENE_PRESET_IDS = Object.freeze(['webEmby', 'webNas', 'webSite'])

/** Lightweight single-port quick-fill presets (no overlap with access mode cards). */
export const PORT_QUICK_PRESETS = Object.freeze([
  {
    id: 'portSsh',
    labelKey: 'serviceWizard.workbench.quickPorts.ssh',
    listen_port: '2222',
    backend_port: '22',
    tags_text: 'ssh'
  },
  {
    id: 'portGameTcp',
    labelKey: 'serviceWizard.workbench.quickPorts.game',
    listen_port: '25565',
    backend_port: '25565',
    tags_text: 'game'
  },
  {
    id: 'portDatabase',
    labelKey: 'serviceWizard.workbench.quickPorts.database',
    listen_port: '3306',
    backend_port: '3306',
    tags_text: 'database'
  }
])

/** Beginner scenario starter cards shown in the empty Services list state. */
export const EMPTY_STARTER_CARDS = Object.freeze([
  // A broad goal does not imply Emby tuning or a particular game port.
  { id: 'web', kind: 'web', templateId: '' },
  { id: 'port', kind: 'port', templateId: '' },
  { id: 'proxy', kind: 'port', templateId: 'portProxy' }
])

export function getWebScenePresets() {
  return WEB_SCENE_PRESET_IDS.map((id) => findWizardTemplate(id)).filter(Boolean)
}

/**
 * Fill empty single-port fields from a lightweight quick preset without
 * clobbering user-typed port/host values.
 */
export function applyPortQuickPreset(draft, presetId) {
  const preset = PORT_QUICK_PRESETS.find((item) => item.id === presetId)
  if (!preset || !draft) return false
  draft.kind = 'port'
  draft.protocol = 'tcp'
  draft.listen_mode = 'tcp'
  draft.port_range_enabled = false
  if (!String(draft.listen_port ?? '').trim()) draft.listen_port = preset.listen_port
  const firstBackend = Array.isArray(draft.port_backends) && draft.port_backends[0]
    ? draft.port_backends[0]
    : { host: '', port: '' }
  const nextHost = String(firstBackend.host || '').trim()
  const nextPort = String(firstBackend.port ?? '').trim() || preset.backend_port
  if (!Array.isArray(draft.port_backends) || draft.port_backends.length === 0) {
    draft.port_backends = [{ host: nextHost, port: nextPort }]
  } else if (!String(firstBackend.host || '').trim() || !String(firstBackend.port ?? '').trim()) {
    draft.port_backends[0] = { host: nextHost, port: nextPort }
  }
  if (!String(draft.tags_text || '').trim()) draft.tags_text = preset.tags_text
  return true
}

export function findWizardTemplate(templateId) {
  return WIZARD_TEMPLATES.find((item) => item.id === templateId) || null
}

/**
 * Undo the values a template wrote that the user has not changed since, so
 * leaving a template (another template or another type) does not carry its
 * presets along. Values the user edited stay.
 */
export function revertWizardTemplate(draft, templateId, before = null) {
  const template = findWizardTemplate(templateId)
  if (!template || !draft) return false
  const defaults = before || createEmptyDraft(template.kind)
  for (const [key, value] of Object.entries(template.patch)) {
    if (key === 'frontend_protocol' && (draft.frontend_host || draft._protocol_selected)) continue
    if (sameValue(draft[key], value)) draft[key] = cloneValue(defaults[key])
  }
  return true
}

/**
 * Apply a scenario template on top of the current draft without discarding
 * input: fields the template does not cover (domain, name, nodes, advanced
 * options) are untouched, and content the user already typed (backends,
 * port, SNI hosts, tags) wins over the template's example values. Presets of
 * `previousTemplateId` that the user did not change are reverted first.
 */
export function applyWizardTemplate(draft, templateId, { previousTemplateId = '' } = {}) {
  const template = findWizardTemplate(templateId)
  if (!template) return false
  if (previousTemplateId) revertWizardTemplate(draft, previousTemplateId)
  draft.kind = template.kind
  let keptListenPort = false
  for (const [key, value] of Object.entries(template.patch)) {
    if (key === 'frontend_protocol' && (draft.frontend_host || draft._protocol_selected)) continue
    if (TEMPLATE_CONTENT_KEYS.includes(key) && hasUserContent(key, draft[key])) {
      if (key === 'listen_port') keptListenPort = true
      continue
    }
    if (key === 'proxy_entry_auth') {
      const current = draft.proxy_entry_auth || {}
      draft.proxy_entry_auth = {
        ...cloneValue(value),
        username: String(current.username || '') || value.username,
        password: String(current.password || '') || value.password
      }
      continue
    }
    draft[key] = cloneValue(value)
  }
  // A range template on top of a typed start port keeps the template's width.
  if (keptListenPort && template.patch.port_range_enabled) {
    const start = Number(draft.listen_port)
    const width = Number(template.patch.listen_port_end) - Number(template.patch.listen_port)
    if (Number.isInteger(start) && start >= 1) draft.listen_port_end = String(Math.min(65535, start + width))
  }
  return true
}

export function hasValidPortBackend(draft) {
  return (draft?.port_backends || []).some(item => {
    const target = portTarget(item)
    return !portBackendHostIssue(target) && isValidPort(target.port)
  })
}

function hasAnyPortBackendInput(draft) {
  return (draft?.port_backends || []).some((item) => String(item?.host || '').trim() || String(item?.port ?? '').trim())
}

function webAddressError(value, t, fallback) {
  const parsed = parseWebAddress(value)
  if (parsed?.unspecifiedHost) {
    const key = fallback === 'backendUrlRequired' ? 'unspecifiedWebBackend' : 'unspecifiedWebHost'
    return t(`serviceWizard.validation.${key}`, { host: parsed.host })
  }
  if (/[?#]/.test(value)) return t('serviceWizard.validation.unsupportedQuery')
  if (/^[^/]*\/\/[^/]*@/.test(value)) return t('serviceWizard.validation.credentials')
  if (/^https?:\/\/(\[[^\]]+\]|[^/:]+):[^/]*(?:\/|$)/i.test(value)) {
    const port = value.match(/^https?:\/\/(?:\[[^\]]+\]|[^/:]+):([^/]*)/i)?.[1]
    if (!isValidPort(port)) return t('serviceWizard.validation.portRequired')
  }
  return t(`serviceWizard.validation.${fallback}`)
}

/**
 * Map a backend/servicespec field path to the publisher section where the
 * user fixes it: type, target (what to publish / where it is accessed),
 * nodes (entry/service node and path), or more (optional settings).
 */
export function sectionForFieldError(field) {
  const key = String(field || '')
  if (!key) return 'target'
  if (key === 'kind') return 'type'
  if (key === 'entry_agent_id' || key === 'service_agent_id' || key.startsWith('routing.') || key === 'routing' || key === 'egress_profile_id') {
    return 'nodes'
  }
  if (
    key === 'name' ||
    key === 'tags' ||
    key.startsWith('tags[') ||
    key === 'entry.redirect_http_to_https' ||
    key === 'entry.redirect_http_status' ||
    key === 'entry.http3_enabled' ||
    key.startsWith('options.') ||
    key === 'options' ||
    key === 'policy_ref' ||
    key.startsWith('policy_ref.') ||
    key === 'load_balancing' ||
    key.startsWith('load_balancing.') ||
    key === 'access_log_enabled'
  ) {
    return 'more'
  }
  return 'target'
}

/**
 * Local checks for the whole draft. `errors` are invalid values shown next to
 * their fields; `missing` lists required fields that are still empty (shown
 * in the summary). Do not block unrelated edits to a historical address
 * that the control plane already accepted.
 */
export function validateComposerDraft(draft, t, original = null) {
  const errors = {}
  const missing = []
  if (!draft) return { errors, missing }
  const need = (field, key) => missing.push({ field, label: t(`serviceWizard.composer.missing.${key}`) })

  if (draft.kind === 'web') {
    const host = String(draft.frontend_host || '').trim()
    if (!host) {
      need('entry.frontend_url', 'frontendUrl')
    } else {
      const url = `${draft.frontend_protocol}${host}`
      const parsed = parseWebClientAddress(url)
      if (/^[a-z][\w+.-]*:\/\//i.test(host)) {
        errors['entry.frontend_url'] = t('serviceWizard.validation.protocolConflict')
      } else if (!parsed && url !== original?.entry?.frontend_url) {
        errors['entry.frontend_url'] = webAddressError(url, t, 'frontendUrlRequired')
      } else if (parsed?.protocol === 'https' && parsed.port === 80 && draft.redirect_http_to_https) {
        errors['entry.redirect_http_to_https'] = t('serviceWizard.validation.redirectConflict')
      }
    }

    if (draft.web_backend_mode === 'plugin_provider') {
      if (!String(draft.plugin_provider?.instance_id || '').trim() || !String(draft.plugin_provider?.provider_id || '').trim()) {
        need('backends', 'pluginProvider')
      }
    } else {
      const backends = draft.web_backends || []
      const filled = backends.map((item) => String(item?.url || '').trim()).filter(Boolean)
      if (!filled.length) need('backends', 'backendUrl')
      backends.forEach((item, index) => {
        const url = normalizeWebBackendUrl(item?.url)
        if (url && !isValidHttpUrl(url) && url !== original?.backends?.[index]?.url) {
          errors[`backends[${index}].url`] = webAddressError(url, t, 'backendUrlRequired')
        } else if (!url && backends.length > 1) {
          errors[`backends[${index}].url`] = t('serviceWizard.validation.backendUrlRequired')
        }
      })
    }
  } else {
    const rawPort = String(draft.listen_port ?? '').trim()
    const rawHost = String(draft.listen_host || '').trim()
    if (!rawPort) need('entry.listen_port', 'listenPort')
    else if (!isValidPort(rawPort)) errors['entry.listen_port'] = t('serviceWizard.validation.portRequired')
    if (rawHost && rawHost !== original?.entry?.listen_host && !isValidPortHost(rawHost)) {
      errors['entry.listen_host'] = t('serviceWizard.validation.listenHost')
    }

    let offset = 0
    if (draft.listen_mode === 'tcp' && draft.port_range_enabled) {
      const rawEnd = String(draft.listen_port_end ?? '').trim()
      if (!rawEnd) {
        need('entry.listen_port_end', 'listenPortEnd')
      } else {
        const start = Number(rawPort)
        const end = Number(rawEnd)
        if (!isValidPort(rawEnd) || end < start || (end - start + 1) > PORT_RANGE_LIMIT) {
          errors['entry.listen_port_end'] = t('serviceWizard.validation.portRangeInvalid')
        } else if (draft.backend_port_mode !== 'fixed' && isValidPort(rawPort)) {
          offset = end - start
        }
      }
    }

    if (draft.listen_mode === 'tls_sni') {
      if (draft.protocol !== 'tcp') errors['entry.listen_mode'] = t('serviceWizard.validation.udpSniUnsupported')
      if (!splitListText(draft.sni_hosts_text).length && !draft.sni_default) need('entry.sni_hosts', 'sniHosts')
    }

    if (draft.listen_mode === 'proxy') {
      if (draft.protocol === 'tcp_udp') errors['entry.protocol'] = t('serviceWizard.validation.proxyTcpUdpUnsupported')
      if (draft.proxy_entry_auth?.enabled && !String(draft.proxy_entry_auth.username || '').trim()) {
        need('entry.proxy_entry_auth.username', 'proxyUsername')
      }
    }

    if (draft.listen_mode !== 'proxy') {
      if (!hasAnyPortBackendInput(draft)) {
        need('backends', 'portBackend')
      } else {
        draft.port_backends.forEach((target, index) => {
          const parsed = portTarget(target)
          const { host, port } = parsed
          const hostIssue = portBackendHostIssue(parsed)
          const saved = original?.backends?.[index]
          const unchanged = saved && host === saved.host && Number(port) === saved.port
          const prefix = `backends[${index}]`
          if (!host && draft.port_backends.length === 1) need(`${prefix}.host`, 'portHost')
          else if (hostIssue && (parsed.conflict || !unchanged)) {
            errors[`${prefix}.host`] = t(`serviceWizard.validation.${hostIssue}`, { host })
          }
          if (!port && draft.port_backends.length === 1) need(`${prefix}.port`, 'portNumber')
          else if (!isValidPort(port)) errors[`${prefix}.port`] = t('serviceWizard.validation.portRequired')
          else if (Number(port) + offset > 65535) {
            errors[`${prefix}.port`] = t('serviceWizard.validation.portOffset', { max: 65535 - offset })
          }
        })
      }
    }
  }

  if (!String(draft.entry_agent_id || '').trim()) need('entry_agent_id', 'entryNode')
  if (draft.path_mode === 'custom' && !draft.legacy_routing_preserved &&
    (!draft.relay_layers?.length || draft.relay_layers.some(layer => !layer?.length))) {
    errors['routing.relay_layers'] = t('serviceWizard.validation.emptyRelay')
  }

  if (hasInvalidPolicyOverlay(draft)) {
    errors.policy_ref = t('serviceFields.policyLogging.policyOverlayInvalid')
  }
  return { errors, missing }
}

export function readLastEntryAgent() {
  try {
    return String(globalThis.localStorage?.getItem(LAST_ENTRY_AGENT_KEY) || '')
  } catch {
    return ''
  }
}

export function rememberEntryAgent(agentId) {
  try {
    if (agentId) globalThis.localStorage?.setItem(LAST_ENTRY_AGENT_KEY, String(agentId))
  } catch {
    // ignore storage errors
  }
}

/**
 * Default entry node: the online local node, then the last node used to
 * publish (if it still exists), then the first online node, then the first.
 */
export function pickDefaultEntryAgent(agents = [], lastId = readLastEntryAgent()) {
  const list = Array.isArray(agents) ? agents.filter((agent) => agent?.id) : []
  if (!list.length) return ''
  const local = list.find((agent) => agent.id === 'local' && agent.status === 'online')
  if (local) return local.id
  const last = lastId ? list.find((agent) => agent.id === lastId && agent.status === 'online') : null
  if (last) return last.id
  const online = list.find((agent) => agent.status === 'online')
  return (online || list[0]).id
}
