import { normalizeServiceReference, normalizeServiceReferences, resourceInUseDetails } from '../../api/serviceReferences.js'

function positiveInt(value) {
  const num = Number(value)
  return Number.isInteger(num) && num > 0 ? num : null
}

function toRef(service) {
  if (!service || typeof service !== 'object') return null
  const normalized = normalizeServiceReference(service)
  if (!normalized) return null
  return normalized
}

export function extractListenerIdsFromService(service) {
  const ids = new Set()
  if (!service || typeof service !== 'object') return ids
  const routing = service.routing && typeof service.routing === 'object' ? service.routing : {}
  const managedId = positiveInt(routing.managed_listener_id ?? service.managed_listener_id)
  if (managedId) ids.add(managedId)
  const layers = Array.isArray(routing.relay_layers)
    ? routing.relay_layers
    : (Array.isArray(service.relay_layers) ? service.relay_layers : [])
  for (const layer of layers) {
    if (!Array.isArray(layer)) continue
    for (const raw of layer) {
      const id = positiveInt(raw)
      if (id) ids.add(id)
    }
  }
  return ids
}

export function resolveListenerServiceLinks(listener, services = []) {
  const listenerId = positiveInt(listener?.id)
  const allServices = Array.isArray(services) ? services : []
  const byId = new Map()
  for (const svc of allServices) {
    const ref = toRef(svc)
    if (ref) byId.set(ref.id, { ref, raw: svc })
  }

  // Managed owner: prefer explicit managed_by_service_id on listener, else a service whose routing.managed_listener_id matches.
  let managedBy = null
  const explicitOwnerId = positiveInt(listener?.managed_by_service_id)
  if (explicitOwnerId) {
    managedBy = byId.get(explicitOwnerId)?.ref || {
      id: explicitOwnerId,
      name: String(listener?.managed_by_service_name || '').trim(),
      kind: '',
      entry_agent_id: ''
    }
  } else if (listenerId) {
    for (const { ref, raw } of byId.values()) {
      const managedId = positiveInt(raw?.routing?.managed_listener_id ?? raw?.managed_listener_id)
      if (managedId === listenerId) {
        managedBy = ref
        break
      }
    }
  }

  // Referencing services: combine explicit backend fields + services referencing this listener in routing.
  const refsById = new Map()
  for (const ref of normalizeServiceReferences(listener?.referenced_by_services)) {
    refsById.set(ref.id, ref)
  }
  for (const ref of normalizeServiceReferences(listener?.used_by_services)) {
    if (!refsById.has(ref.id)) refsById.set(ref.id, ref)
  }
  if (listenerId) {
    for (const { ref, raw } of byId.values()) {
      if (extractListenerIdsFromService(raw).has(listenerId)) {
        refsById.set(ref.id, ref)
      }
    }
  }
  if (managedBy && !refsById.has(managedBy.id)) {
    refsById.set(managedBy.id, managedBy)
  }

  const referencedBy = [...refsById.values()].sort((a, b) => a.id - b.id)
  return { managedBy, referencedBy }
}

export function resolveCertificateServiceLinks(cert) {
  return normalizeServiceReferences(cert?.used_by_services)
}

export function resolveEgressServiceLinks(profile, services = []) {
  const profileId = positiveInt(profile?.id)
  const refsById = new Map()
  for (const ref of normalizeServiceReferences(profile?.used_by_services)) {
    refsById.set(ref.id, ref)
  }
  if (profileId && Array.isArray(services)) {
    for (const svc of services) {
      const svcEgressId = positiveInt(svc?.egress_profile_id ?? svc?.routing?.egress_profile_id)
      if (svcEgressId !== profileId) continue
      const ref = toRef(svc)
      if (ref) refsById.set(ref.id, ref)
    }
  }
  return [...refsById.values()].sort((a, b) => a.id - b.id)
}

export function formatServiceDisplayName(ref, t) {
  const name = String(ref?.name || '').trim()
  if (name) return name
  const id = positiveInt(ref?.id)
  return id ? t('infra.common.serviceFallbackName', { id }) : '—'
}

export function formatResourceInUseError(error, fallbackMessage, t) {
  const details = resourceInUseDetails(error)
  if (!details) {
    return String(error?.response?.data?.message || error?.message || '').trim() || fallbackMessage
  }
  const parts = []
  if (details.message) parts.push(details.message)
  if (details.services.length) {
    const names = details.services.map((svc) => formatServiceDisplayName(svc, t)).join(', ')
    parts.push(t('infra.common.inUseServicesSuffix', { names }))
  }
  if (details.hidden_services_count > 0) {
    parts.push(t('infra.common.inUseHiddenServices', { count: details.hidden_services_count }))
  }
  return parts.join(' · ') || fallbackMessage
}
