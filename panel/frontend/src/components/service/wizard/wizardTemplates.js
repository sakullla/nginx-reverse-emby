// Scenario templates and step validation/routing helpers for the service wizard.
import { createEmptyDraft, hasInvalidPolicyOverlay, isValidHttpUrl, splitListText } from '../fields/serviceFormModel'

export const WIZARD_STEPS = Object.freeze([
  'type',
  'backend',
  'entry',
  'pathHttps',
  'confirm',
  'progress'
])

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
  if (!template) return
  const fresh = createEmptyDraft(template.kind, { entryAgentId: draft.entry_agent_id })
  Object.assign(draft, fresh)
  for (const [key, value] of Object.entries(template.patch)) {
    draft[key] = value != null && typeof value === 'object'
      ? JSON.parse(JSON.stringify(value))
      : value
  }
}

export function hasValidPortBackend(draft) {
  return (draft?.port_backends || []).some((item) => {
    const host = String(item?.host || '').trim()
    const port = Number(item?.port)
    return Boolean(host) && Number.isInteger(port) && port >= 1 && port <= 65535
  })
}

/** Map a backend/servicespec field path to the wizard step where the user fixes it. */
export function stepForFieldError(field) {
  const key = String(field || '')
  if (!key) return 'entry'
  if (key === 'kind') return 'type'
  if (key === 'entry_agent_id' || key === 'service_agent_id' || key === 'backends' || key.startsWith('backends[')) {
    return 'backend'
  }
  if (key === 'entry.redirect_http_to_https' || key === 'entry.redirect_http_status' || key === 'entry.http3_enabled') {
    return 'pathHttps'
  }
  if (key.startsWith('routing.') || key === 'egress_profile_id' || key === 'policy_ref' || key.startsWith('policy_ref.') || key.startsWith('options.')) {
    return 'pathHttps'
  }
  if (key.startsWith('entry.') || key === 'name') {
    return 'entry'
  }
  return 'entry'
}

/** Local validation for the current wizard step before advancing. Returns field->message map. */
export function validateWizardStep(stepId, draft, t) {
  const errors = {}
  if (stepId === 'backend') {
    if (!String(draft.entry_agent_id || '').trim()) {
      errors.entry_agent_id = t('serviceWizard.validation.entryAgentRequired')
    }
    if (draft.kind === 'web') {
      if (draft.web_backend_mode !== 'plugin_provider') {
        const urls = (draft.web_backends || []).map((item) => String(item?.url || '').trim()).filter(Boolean)
        if (!urls.length) {
          errors.backends = t('serviceWizard.validation.backendUrlRequired')
        } else {
          draft.web_backends.forEach((item, index) => {
            const url = String(item?.url || '').trim()
            if (url && !isValidHttpUrl(url)) {
              errors[`backends[${index}].url`] = t('serviceWizard.validation.backendUrlRequired')
            }
          })
        }
      }
    } else if (draft.listen_mode !== 'proxy') {
      if (!hasValidPortBackend(draft)) {
        errors.backends = t('serviceWizard.validation.portBackendRequired')
      }
    }
  } else if (stepId === 'entry') {
    if (draft.kind === 'web') {
      const host = String(draft.frontend_host || '').trim()
      const url = host ? `${draft.frontend_protocol === 'http://' ? 'http://' : 'https://'}${host.replace(/^https?:\/\//i, '')}` : ''
      if (!isValidHttpUrl(url)) {
        errors['entry.frontend_url'] = t('serviceWizard.validation.frontendUrlRequired')
      }
    } else {
      if (draft.listen_mode !== 'proxy' && !hasValidPortBackend(draft)) {
        errors.backends = t('serviceWizard.validation.portBackendRequired')
      }
      const port = Number(draft.listen_port)
      if (!Number.isInteger(port) || port < 1 || port > 65535) {
        errors['entry.listen_port'] = t('serviceWizard.validation.portRequired')
      }
      if (draft.listen_mode === 'tls_sni') {
        if (draft.protocol !== 'tcp') {
          errors['entry.listen_mode'] = t('serviceWizard.validation.udpSniUnsupported')
        }
        const hosts = splitListText(draft.sni_hosts_text)
        if (!hosts.length && !draft.sni_default) {
          errors['entry.sni_hosts'] = t('serviceWizard.validation.sniRequired')
        }
      }
      if (draft.listen_mode === 'tcp' && draft.port_range_enabled) {
        const end = Number(draft.listen_port_end)
        if (!Number.isInteger(end) || end < port || end > 65535 || (end - port + 1) > 1000) {
          errors['entry.listen_port_end'] = t('serviceWizard.validation.portRangeInvalid')
        }
      }
      if (draft.listen_mode === 'proxy' && draft.proxy_entry_auth?.enabled && !String(draft.proxy_entry_auth.username || '').trim()) {
        errors['entry.proxy_entry_auth.username'] = t('serviceWizard.validation.proxyAuthUsernameRequired')
      }
    }
  } else if (stepId === 'pathHttps') {
    if (hasInvalidPolicyOverlay(draft)) {
      errors.policy_ref = t('serviceFields.policyLogging.policyOverlayInvalid')
    }
  }
  return errors
}
