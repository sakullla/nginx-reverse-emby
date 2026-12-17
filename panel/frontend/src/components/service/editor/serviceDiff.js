// Pure diff calculator for ServiceSettingsEditor (before/after ServiceInput).

function stableValue(value) {
  if (value === undefined || value === null) return null
  if (Array.isArray(value)) return value.map(stableValue)
  if (typeof value === 'object') {
    const sorted = {}
    for (const key of Object.keys(value).sort()) {
      const next = stableValue(value[key])
      if (next !== null && next !== '' && !(Array.isArray(next) && next.length === 0)) {
        sorted[key] = next
      }
    }
    return Object.keys(sorted).length ? sorted : null
  }
  return value
}

function equalValues(a, b) {
  return JSON.stringify(stableValue(a)) === JSON.stringify(stableValue(b))
}

export function formatDiffValue(value, emptyLabel = '—') {
  if (value === undefined || value === null || value === '') return emptyLabel
  if (typeof value === 'boolean') return value ? 'true' : 'false'
  if (Array.isArray(value)) {
    if (value.length === 0) return emptyLabel
    if (value.every((item) => typeof item !== 'object')) return value.join(', ')
    return JSON.stringify(value)
  }
  if (typeof value === 'object') {
    const clean = stableValue(value)
    return clean ? JSON.stringify(clean) : emptyLabel
  }
  return String(value)
}

const TRACKED_PATHS = [
  { key: 'name', get: (s) => s?.name, metaOnly: true },
  { key: 'tags', get: (s) => s?.tags || [], metaOnly: true },
  { key: 'enabled', get: (s) => s?.enabled },
  { key: 'entry_agent_id', get: (s) => s?.entry_agent_id, isEntryChange: true, isNodeMove: true },
  { key: 'service_agent_id', get: (s) => s?.service_agent_id || '' },
  { key: 'entry', get: (s) => s?.entry, isEntryChange: true },
  { key: 'backends', get: (s) => s?.backends || [] },
  { key: 'load_balancing', get: (s) => s?.load_balancing },
  { key: 'routing', get: (s) => s?.routing },
  { key: 'options.basic_auth', get: (s) => s?.options?.basic_auth },
  { key: 'options.custom_headers', get: (s) => s?.options?.custom_headers },
  { key: 'options.response_headers', get: (s) => s?.options?.response_headers },
  { key: 'options.security_headers', get: (s) => s?.options?.security_headers },
  { key: 'options.cors', get: (s) => s?.options?.cors },
  { key: 'options.upstream_tls', get: (s) => s?.options?.upstream_tls },
  { key: 'options.timeouts', get: (s) => s?.options?.timeouts },
  { key: 'options.pass_proxy_headers', get: (s) => s?.options?.pass_proxy_headers },
  { key: 'options.proxy_redirect', get: (s) => s?.options?.proxy_redirect },
  { key: 'options.rillight_acceleration', get: (s) => s?.options?.rillight_acceleration },
  { key: 'options.user_agent', get: (s) => s?.options?.user_agent },
  { key: 'options.trusted_proxy_ranges', get: (s) => s?.options?.trusted_proxy_ranges },
  { key: 'options.tuning', get: (s) => s?.options?.tuning },
  { key: 'policy_ref', get: (s) => s?.policy_ref },
  { key: 'egress_profile_id', get: (s) => s?.egress_profile_id ?? null },
  { key: 'access_log_enabled', get: (s) => s?.access_log_enabled ?? null }
]

/**
 * Compare original and candidate ServiceInput objects.
 * Returns { changes, hasChanges, hasEntryChange, hasNodeMove, isMetaOnly }.
 */
export function computeServiceDiff(original, next) {
  const changes = []
  let hasEntryChange = false
  let hasNodeMove = false
  let hasRuntimeChange = false

  for (const field of TRACKED_PATHS) {
    const before = field.get(original)
    const after = field.get(next)
    if (equalValues(before, after)) continue
    changes.push({
      key: field.key,
      before,
      after,
      isEntryChange: Boolean(field.isEntryChange),
      metaOnly: Boolean(field.metaOnly)
    })
    if (field.isEntryChange) hasEntryChange = true
    if (field.isNodeMove) hasNodeMove = true
    if (!field.metaOnly) hasRuntimeChange = true
  }

  return {
    changes,
    hasChanges: changes.length > 0,
    hasEntryChange,
    hasNodeMove,
    isMetaOnly: changes.length > 0 && !hasRuntimeChange
  }
}
