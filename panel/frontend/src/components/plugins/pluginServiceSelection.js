// Shared service-selection helpers for plugin deployment and instance
// configuration. Reads exclusively from the unified /services API
// (one fetchServicesPage page) and supports both:
//   - service_id fields (options_source: 'service'|'web_service'|'port_service' or id/binding 'service_id')
//   - legacy rule_ref fields (options_source: 'http_rule' synthesized by pluginSecurity)
import * as hostApi from '../../api'
import { resolvePointer } from '../../api/pluginCondition'

const SERVICE_OPTION_SOURCES = new Set(['service', 'web_service', 'port_service', 'http_rule', 'l4_rule'])

export function walkUIComponents(components, visit) {
  for (const component of components || []) {
    if (!component || typeof component !== 'object' || Array.isArray(component)) continue
    visit(component)
    if (Array.isArray(component.children)) walkUIComponents(component.children, visit)
  }
}

export function isServiceIdComponent(component) {
  if (!component || typeof component !== 'object') return false
  if (['service', 'web_service', 'port_service', 'l4_rule'].includes(component.options_source)) return true
  if (component.id === 'service_id' || component.binding === '/service_id') {
    return !Array.isArray(component.options) || component.options.length === 0 || Boolean(component.options_source)
  }
  return false
}

export function isServiceSelectComponent(component) {
  if (!component || typeof component !== 'object') return false
  return SERVICE_OPTION_SOURCES.has(component.options_source) || isServiceIdComponent(component)
}

export function documentNeedsServiceOptions(document) {
  let needed = false
  walkUIComponents(document?.components, (component) => {
    if (isServiceSelectComponent(component)) needed = true
  })
  return needed
}

export function serviceFrontendURL(service) {
  return String(
    service?.entry?.frontend_url
    || service?.frontend_url
    || service?.frontend
    || ''
  ).trim()
}

export function serviceEntrySummary(service) {
  const url = serviceFrontendURL(service)
  if (url) return url
  const entry = service?.entry || {}
  const protocol = String(entry.protocol || '').trim().toLowerCase()
  const port = Number(entry.listen_port)
  const portEnd = Number(entry.listen_port_end)
  if (Number.isInteger(port) && port > 0) {
    const range = Number.isInteger(portEnd) && portEnd > port ? `${port}-${portEnd}` : `${port}`
    return protocol ? `${protocol}/${range}` : `:${range}`
  }
  return ''
}

export function serviceOptionLabel(service, fallbackValue) {
  if (service?.label != null && String(service.label).trim()) return String(service.label).trim()
  const named = String(service?.name || '').trim()
  const summary = serviceEntrySummary(service)
  if (named && summary && named !== summary) {
    const shortSummary = summary.replace(/^https?:\/\//i, '')
    return named === shortSummary ? named : `${named} · ${shortSummary}`
  }
  if (named) return named
  const tag = Array.isArray(service?.tags) ? String(service.tags[0] || '').trim() : ''
  if (tag) return tag
  if (summary) {
    try {
      return new URL(summary).host || summary
    } catch {
      return summary.replace(/^https?:\/\//i, '')
    }
  }
  const agentName = String(service?.agent_name || service?.agentName || service?.entry_agent_id || '').trim()
  if (agentName) return `${agentName} · ${fallbackValue}`
  return String(fallbackValue)
}

function serviceFilterKindForComponent(component) {
  const source = component?.options_source
  if (source === 'http_rule' || source === 'web_service') return 'web'
  if (source === 'l4_rule' || source === 'port_service') return 'port'
  return ''
}

export function serviceSelectOptions(services, { mode = 'service_id', kind = '' } = {}) {
  const seen = new Set()
  const options = []
  for (const service of Array.isArray(services) ? services : []) {
    if (!service || typeof service !== 'object') continue
    const serviceKind = String(service.kind || '').trim().toLowerCase()
    if (kind && serviceKind && serviceKind !== kind) continue

    let value
    if (mode === 'http_rule') {
      if (service.value != null) {
        value = String(service.value).trim()
      } else {
        const frontend = serviceFrontendURL(service)
        if (frontend && frontend.length <= 128) {
          value = frontend
        } else {
          const id = String(service.id ?? service.service_id ?? '').trim()
          const agentID = String(service.entry_agent_id || service.agent_id || service.agentId || '').trim()
          const compact = agentID && id ? `${agentID}:${id}` : id
          value = compact.length <= 128 ? compact : ''
        }
      }
    } else {
      const rawID = service.value ?? service.id ?? service.service_id
      const numID = Number(rawID)
      if (Number.isInteger(numID) && numID > 0) {
        value = numID
      } else {
        const textID = String(rawID ?? '').trim()
        value = textID || ''
      }
    }

    const dedupeKey = String(value)
    if (value === '' || value == null || seen.has(dedupeKey)) continue
    seen.add(dedupeKey)
    options.push({
      value,
      label: serviceOptionLabel(service, value)
    })
  }
  return options
}

export function mergeServiceOptions(primary, extras) {
  const seen = new Set()
  const options = []
  for (const option of [...(primary || []), ...(extras || [])]) {
    const raw = option?.value
    const key = raw == null ? '' : String(raw).trim()
    if (!key || seen.has(key)) continue
    seen.add(key)
    options.push({ value: raw, label: String(option.label || key) })
  }
  return options
}

export function collectBoundServiceValues(components, model, base = '', acc = []) {
  for (const component of components || []) {
    if (!component || typeof component !== 'object') continue
    const pointer = base + (component.binding || '')
    if (isServiceSelectComponent(component)) {
      const current = resolvePointer(model, pointer)
      if (typeof current === 'string' && current.trim()) acc.push(current.trim())
      else if (typeof current === 'number' && Number.isInteger(current) && current > 0) acc.push(current)
    }
    if (component.type === 'array') {
      const items = resolvePointer(model, pointer)
      if (Array.isArray(items) && Array.isArray(component.children)) {
        items.forEach((_, index) => collectBoundServiceValues(component.children, model, `${pointer}/${index}`, acc))
      }
    } else if (Array.isArray(component.children)) {
      collectBoundServiceValues(component.children, model, base, acc)
    }
  }
  return acc
}

export function hasMissingRequiredService(components, model, base = '') {
  for (const component of components || []) {
    if (!component || typeof component !== 'object') continue
    const pointer = base + (component.binding || '')
    if (isServiceSelectComponent(component) && component.required) {
      const current = resolvePointer(model, pointer)
      const present = typeof current === 'number'
        ? Number.isFinite(current) && current > 0
        : (typeof current === 'string' && Boolean(current.trim()))
      if (!present) return true
    }
    if (component.type === 'array') {
      const items = resolvePointer(model, pointer)
      if (Array.isArray(items) && Array.isArray(component.children)) {
        for (const index of items.keys()) {
          if (hasMissingRequiredService(component.children, model, `${pointer}/${index}`)) return true
        }
      }
    } else if (Array.isArray(component.children) && hasMissingRequiredService(component.children, model, base)) {
      return true
    }
  }
  return false
}

function serviceOptionExtraFromValue(current) {
  if (typeof current === 'string' && current.trim()) {
    const trimmed = current.trim()
    return { value: trimmed, label: trimmed }
  }
  if (typeof current === 'number' && Number.isInteger(current) && current > 0) {
    return { value: current, label: String(current) }
  }
  return null
}

export function bindServiceOptionsToDocument(document, services, { config = null, emptyDescription = '' } = {}) {
  const next = JSON.parse(JSON.stringify(document || {}))

  function applyComponentOptions(component, extras) {
    const mode = component.options_source === 'http_rule' ? 'http_rule' : 'service_id'
    const kind = serviceFilterKindForComponent(component)
    const primary = serviceSelectOptions(services, { mode, kind })
    const options = mergeServiceOptions(primary, extras)
    component.type = 'select'
    component.options = options
    // Rendered with PluginServicePicker (server-side search and paging over
    // every visible service) where the host provides PLUGIN_SERVICE_PICKER_KEY.
    component.service_picker = { mode, kind }
    if (!options.length && emptyDescription && !component.description) {
      component.description = emptyDescription
    }
  }

  function bindList(components, base = '') {
    for (const component of components || []) {
      if (!component || typeof component !== 'object' || Array.isArray(component)) continue
      const pointer = base + (component.binding || '')
      if (isServiceSelectComponent(component)) {
        const extra = config ? serviceOptionExtraFromValue(resolvePointer(config, pointer)) : null
        applyComponentOptions(component, extra ? [extra] : [])
      }
      if (component.type === 'array' && Array.isArray(component.children)) {
        const items = config ? resolvePointer(config, pointer) : null
        const bindArrayChildren = (children, childBase = '') => {
          for (const child of children || []) {
            if (!child || typeof child !== 'object' || Array.isArray(child)) continue
            const relPointer = childBase + (child.binding || '')
            if (isServiceSelectComponent(child)) {
              const extras = []
              if (Array.isArray(items)) {
                items.forEach((_, index) => {
                  const extra = serviceOptionExtraFromValue(resolvePointer(config, `${pointer}/${index}${relPointer}`))
                  if (extra) extras.push(extra)
                })
              }
              applyComponentOptions(child, extras)
            }
            if (Array.isArray(child.children)) bindArrayChildren(child.children, relPointer)
          }
        }
        bindArrayChildren(component.children)
      } else if (Array.isArray(component.children)) {
        bindList(component.children, base)
      }
    }
  }

  bindList(next.components)
  return next
}

export function documentHasEmptyServiceSelect(document) {
  let hasEmpty = false
  walkUIComponents(document?.components, (component) => {
    if (!isServiceSelectComponent(component)) return
    if (!Array.isArray(component.options) || component.options.length === 0) {
      hasEmpty = true
    }
  })
  return hasEmpty
}

export function packageRuntime(pkg) {
  if (!pkg || typeof pkg !== 'object') return null
  const topRuntime = pkg.runtime && typeof pkg.runtime === 'object' ? pkg.runtime : null
  const manifestRuntime = pkg.manifest && typeof pkg.manifest === 'object' && pkg.manifest.runtime && typeof pkg.manifest.runtime === 'object'
    ? pkg.manifest.runtime
    : null
  if (!topRuntime && !manifestRuntime) return null
  return { ...(topRuntime || {}), ...(manifestRuntime || {}) }
}

export function runtimeDeclaresHostScope(runtime, scope) {
  const target = String(scope || '').trim().toLowerCase()
  if (!runtime || typeof runtime !== 'object' || !target) return false
  if (String(runtime.host_scope || '').trim().toLowerCase() === target) return true
  if (Array.isArray(runtime.host_scopes)) {
    return runtime.host_scopes.some((item) => String(item || '').trim().toLowerCase() === target)
  }
  return false
}

export function packageSupportsAgentRPCBindings(pkg) {
  const runtime = packageRuntime(pkg)
  if (!runtime) return false
  return String(runtime.kind || '').trim().toLowerCase() === 'rpc-service'
    && runtimeDeclaresHostScope(runtime, 'agent')
}

export function packageExtensionPoints(pkg) {
  if (!pkg || typeof pkg !== 'object') return []
  const manifest = pkg.manifest && typeof pkg.manifest === 'object' ? pkg.manifest : {}
  const raw = manifest.extension_points || pkg.extension_points
  if (!Array.isArray(raw)) return []
  return raw.map((point) => String(point || '').trim()).filter(Boolean)
}

export function packageSupportedBindingKinds(pkg) {
  const points = packageExtensionPoints(pkg)
  const kinds = new Set()
  if (points.includes('http.request') || points.includes('http.response')) kinds.add('web')
  if (points.includes('l4.accept')) kinds.add('port')
  return kinds
}

export function normalizeBindingRequest(binding) {
  if (!binding || typeof binding !== 'object') return null
  const consumer = binding.consumer
  if (!consumer || typeof consumer !== 'object') return null
  const kind = String(consumer.kind || '').trim().toLowerCase()
  const id = String(consumer.id ?? '').trim()
  const targetAgentID = String(binding.target_agent_id || '').trim()
  if (!kind || !id || !targetAgentID) return null
  return {
    consumer: { kind, id },
    target_agent_id: targetAgentID
  }
}

export function filterAndNormalizeBindings(bindings, allowedTargets) {
  const targetSet = new Set(
    (Array.isArray(allowedTargets) ? allowedTargets : [...(allowedTargets || [])])
      .map((id) => String(id || '').trim())
      .filter(Boolean)
  )
  if (!targetSet.size) return []
  const seen = new Set()
  const result = []
  for (const raw of Array.isArray(bindings) ? bindings : []) {
    const normalized = normalizeBindingRequest(raw)
    if (!normalized || !targetSet.has(normalized.target_agent_id)) continue
    const key = `${normalized.target_agent_id}\u0000${normalized.consumer.kind}\u0000${normalized.consumer.id}`
    if (seen.has(key)) continue
    seen.add(key)
    result.push(normalized)
  }
  return result
}

export function serviceToBinding(service, fallbackAgentID = '') {
  const id = Number(service?.id ?? service?.service_id)
  if (!Number.isInteger(id) || id <= 0) return null
  const targetAgentID = String(service?.entry_agent_id || service?.agent_id || fallbackAgentID || '').trim()
  if (!targetAgentID) return null
  const kind = String(service?.kind || '').trim().toLowerCase() === 'port' ? 'l4_rule' : 'http_rule'
  return {
    consumer: { kind, id: String(id) },
    target_agent_id: targetAgentID
  }
}

function hostApiFn(name) {
  try {
    const fn = hostApi[name]
    return typeof fn === 'function' ? fn : null
  } catch {
    return null
  }
}

// Plugin hosts read one name-sorted /services page (never the unpaged full
// list), within the server's 100 page_size cap. It seeds the declarative
// service selects (their first options and the "no services" check) and the
// bound-service checklist. The selects themselves search and page every
// service through PluginServicePicker, which reports each pick to the host
// through PLUGIN_SERVICE_PICKER_KEY so it joins the field's allowed options.
export const PLUGIN_SERVICE_OPTIONS_LIMIT = 100
export const PLUGIN_SERVICE_PICKER_KEY = Symbol('plugin-service-picker')

/** Service rows of `primary` followed by unseen rows of `extra` (by id). */
export function mergeServiceRows(primary, extra) {
  const seen = new Set()
  const rows = []
  for (const service of [...(Array.isArray(primary) ? primary : []), ...(Array.isArray(extra) ? extra : [])]) {
    const key = String(service?.id ?? service?.service_id ?? service?.value ?? '').trim()
    if (key && seen.has(key)) continue
    if (key) seen.add(key)
    rows.push(service)
  }
  return rows
}

/**
 * The service kind every service select of the document filters on ('web' or
 * 'port'), or '' when they are mixed or unfiltered; the host then seeds the
 * selects with services of that kind only.
 */
export function documentServiceKind(document) {
  const kinds = new Set()
  walkUIComponents(document?.components, (component) => {
    if (isServiceSelectComponent(component)) kinds.add(serviceFilterKindForComponent(component))
  })
  return kinds.size === 1 ? [...kinds][0] : ''
}

export async function fetchVisibleServicePage({ kind = '', agentId = '', q = '', page = 1 } = {}) {
  const fetchPage = hostApiFn('fetchServicesPage')
  if (!fetchPage) return { items: [], total: 0, more: false }
  const result = await fetchPage({
    ...(kind ? { kind } : {}), ...(agentId ? { agentId } : {}), ...(q ? { q } : {}),
    page, pageSize: PLUGIN_SERVICE_OPTIONS_LIMIT, sort: 'name'
  })
  const items = Array.isArray(result?.items)
    ? result.items
    : (Array.isArray(result?.services) ? result.services : (Array.isArray(result) ? result : []))
  const total = Number(result?.total) || items.length
  const size = Number(result?.page_size) || PLUGIN_SERVICE_OPTIONS_LIMIT
  return { items, total, more: items.length > 0 && page * size < total }
}

export async function fetchVisibleServices(options = {}) {
  return (await fetchVisibleServicePage(options)).items
}

export function bindingServicesForTargets(services, targets, kinds) {
  const targetSet = new Set(targets)
  if (!targetSet.size) return []
  return services.filter(service => {
    const id = Number(service?.id ?? service?.service_id)
    if (!Number.isInteger(id) || id <= 0) return false
    const kind = String(service?.kind || 'web').trim().toLowerCase()
    if (kinds.size && !kinds.has(kind)) return false
    const agentID = String(service?.entry_agent_id || service?.agent_id || '').trim()
    return agentID && targetSet.has(agentID)
  })
}
