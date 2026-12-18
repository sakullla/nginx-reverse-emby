// Scenario templates, local validation and section routing for the
// single-page service publisher (ServiceCreatePage + composer/*).
import { createEmptyDraft, hasInvalidPolicyOverlay, isValidHttpUrl, splitListText } from '../fields/serviceFormModel'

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
      web_backends: [{ url: 'http://127.0.0.1:8096' }],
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
      web_backends: [{ url: 'http://127.0.0.1:5000' }],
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
      web_backends: [{ url: 'http://127.0.0.1:8080' }],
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
      port_backends: [{ host: '127.0.0.1', port: '22' }],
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
      port_backends: [{ host: '127.0.0.1', port: '25565' }],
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
      port_backends: [{ host: '127.0.0.1', port: '30000' }],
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
      port_backends: [{ host: '127.0.0.1', port: '3306' }],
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
      sni_hosts_text: 'stream.example.com',
      sni_default: false,
      port_backends: [{ host: '127.0.0.1', port: '8443' }],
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

export function applyWizardTemplate(draft, templateId) {
  const template = WIZARD_TEMPLATES.find((item) => item.id === templateId)
  if (!template) return false
  const fresh = createEmptyDraft(template.kind, { entryAgentId: draft.entry_agent_id })
  fresh.service_agent_id = draft.service_agent_id || ''
  Object.assign(draft, fresh)
  for (const [key, value] of Object.entries(template.patch)) {
    draft[key] = value != null && typeof value === 'object'
      ? JSON.parse(JSON.stringify(value))
      : value
  }
  return true
}

export function hasValidPortBackend(draft) {
  return (draft?.port_backends || []).some((item) => {
    const host = String(item?.host || '').trim()
    const port = Number(item?.port)
    return Boolean(host) && Number.isInteger(port) && port >= 1 && port <= 65535
  })
}

function hasAnyPortBackendInput(draft) {
  return (draft?.port_backends || []).some((item) => String(item?.host || '').trim() || String(item?.port ?? '').trim())
}

function isValidPort(raw) {
  const port = Number(raw)
  return Number.isInteger(port) && port >= 1 && port <= 65535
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
 * in the summary). The automatic preview runs only when both are empty.
 */
export function validateComposerDraft(draft, t) {
  const errors = {}
  const missing = []
  if (!draft) return { errors, missing }
  const need = (field, key) => missing.push({ field, label: t(`serviceWizard.composer.missing.${key}`) })

  if (!String(draft.entry_agent_id || '').trim()) need('entry_agent_id', 'entryNode')

  if (draft.kind === 'web') {
    if (draft.web_backend_mode === 'plugin_provider') {
      if (!String(draft.plugin_provider?.instance_id || '').trim() || !String(draft.plugin_provider?.provider_id || '').trim()) {
        need('backends', 'pluginProvider')
      }
    } else {
      const backends = draft.web_backends || []
      const filled = backends.map((item) => String(item?.url || '').trim()).filter(Boolean)
      if (!filled.length) need('backends', 'backendUrl')
      backends.forEach((item, index) => {
        const url = String(item?.url || '').trim()
        if (url && !isValidHttpUrl(url)) errors[`backends[${index}].url`] = t('serviceWizard.validation.backendUrlRequired')
      })
    }
    const host = String(draft.frontend_host || '').trim().replace(/^https?:\/\//i, '')
    if (!host) {
      need('entry.frontend_url', 'frontendUrl')
    } else {
      const url = `${draft.frontend_protocol === 'http://' ? 'http://' : 'https://'}${host}`
      if (!isValidHttpUrl(url) || /\s/.test(host)) errors['entry.frontend_url'] = t('serviceWizard.validation.frontendUrlRequired')
    }
  } else {
    const rawPort = String(draft.listen_port ?? '').trim()
    if (!rawPort) need('entry.listen_port', 'listenPort')
    else if (!isValidPort(rawPort)) errors['entry.listen_port'] = t('serviceWizard.validation.portRequired')

    if (draft.listen_mode !== 'proxy') {
      if (!hasValidPortBackend(draft)) {
        if (hasAnyPortBackendInput(draft)) errors.backends = t('serviceWizard.validation.portBackendRequired')
        else need('backends', 'portBackend')
      }
    }
    if (draft.listen_mode === 'tls_sni') {
      if (draft.protocol !== 'tcp') errors['entry.listen_mode'] = t('serviceWizard.validation.udpSniUnsupported')
      if (!splitListText(draft.sni_hosts_text).length && !draft.sni_default) need('entry.sni_hosts', 'sniHosts')
    }
    if (draft.listen_mode === 'tcp' && draft.port_range_enabled) {
      const rawEnd = String(draft.listen_port_end ?? '').trim()
      if (!rawEnd) {
        need('entry.listen_port_end', 'listenPortEnd')
      } else {
        const start = Number(rawPort)
        const end = Number(rawEnd)
        if (!Number.isInteger(end) || end < start || end > 65535 || (end - start + 1) > PORT_RANGE_LIMIT) {
          errors['entry.listen_port_end'] = t('serviceWizard.validation.portRangeInvalid')
        }
      }
    }
    if (draft.listen_mode === 'proxy' && draft.proxy_entry_auth?.enabled && !String(draft.proxy_entry_auth.username || '').trim()) {
      errors['entry.proxy_entry_auth.username'] = t('serviceWizard.validation.proxyAuthUsernameRequired')
    }
  }

  if (hasInvalidPolicyOverlay(draft)) {
    errors.policy_ref = t('serviceFields.policyLogging.policyOverlayInvalid')
  }
  return { errors, missing }
}

function readLastEntryAgent() {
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
  const last = lastId ? list.find((agent) => agent.id === lastId) : null
  if (last) return last.id
  const online = list.find((agent) => agent.status === 'online')
  return (online || list[0]).id
}
