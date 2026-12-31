import { locale } from '../i18n/index.js'

export function canDeleteAgent(agent) {
  return Boolean(agent?.id) && !agent.is_local && agent.mode !== 'local'
}

export function isRevisionReportAckFailure(message) {
  const text = String(message || '').trim().toLowerCase()
  return !/[\r\n]/.test(text) &&
    (text.startsWith('revision request /api/agent-revisions/') || text.startsWith('post /api/agent-revisions/')) &&
    text.includes('/report failed')
}

export function agentApplyFailed(agent) {
  if (!agent) return false
  const applyStatus = agent.last_apply_status
  if (applyStatus == null || applyStatus === '' || applyStatus === 'success') return false
  if (isRevisionReportAckFailure(agent.last_apply_message)) {
    const current = normalizeRevision(agent.current_revision)
    const lastApply = normalizeRevision(agent.last_apply_revision, current)
    if (current > 0 && lastApply <= current) return false
  }
  return true
}

// The server's online bucket excludes connected nodes with pending or failed sync.
export function connectedAgentCount(counts) {
  if (Number.isFinite(counts?.all) && Number.isFinite(counts?.offline)) {
    return Math.max(0, counts.all - Math.max(0, counts.offline))
  }
  return Number.isFinite(counts?.online) ? counts.online : null
}

export function duplicateAgentNames(agents) {
  const seen = new Set()
  const duplicates = new Set()
  for (const agent of agents) {
    if (!agent.name) continue
    if (seen.has(agent.name)) duplicates.add(agent.name)
    seen.add(agent.name)
  }
  return duplicates
}

export function getAgentStatus(agent) {
  if (!agent || agent.status === 'offline') return 'offline'
  return agentSyncStatus(agent)
}

export function agentSyncStatus(agent) {
  const desired = normalizeRevision(agent.desired_revision)
  const current = normalizeRevision(agent.current_revision)
  const lastApplyRevision = normalizeRevision(agent.last_apply_revision, current)
  const applyFailed = agentApplyFailed(agent)

  if (desired > current) {
    if (applyFailed && lastApplyRevision >= desired) return 'failed'
    return 'pending'
  }

  if (applyFailed) return 'failed'
  return 'online'
}

export function agentSyncLabel(agent, t) {
  const state = agentSyncStatus(agent)
  if (state === 'failed' || state === 'pending') return t(`agents.status.${state}`)
  return t(Number(agent.current_revision) > 0 ? 'agents.status.synced' : 'agents.impact.unconfirmed')
}

export function agentLastSeen(agent, t, locale) {
  const time = Date.parse(agent?.last_seen_at)
  if (!Number.isFinite(time) || time > Date.now() || time <= 0) {
    return { absolute: '', relative: t('agents.impact.unknown') }
  }
  return {
    absolute: new Date(time).toLocaleString(locale, { month: 'short', day: 'numeric', hour: '2-digit', minute: '2-digit' }),
    relative: timeAgoLong(agent.last_seen_at)
  }
}

export function serviceImpactCount(resource) {
  const count = resource?.related_services_count
  return Number.isSafeInteger(count) && count >= 0 ? count : null
}

// A successful (or failed) attempt on a previous revision does not tell
// us whether the latest desired revision has been applied.
export function agentSyncState(agent) {
  const status = String(agent?.last_apply_status || '').trim()
  const desired = normalizeRevision(agent?.desired_revision)
  const current = normalizeRevision(agent?.current_revision)
  const last = normalizeRevision(agent?.last_apply_revision, current)
  const failure = status === 'failed' || status === 'error'
  if (desired > current && (!failure || last < desired)) return 'pending'
  if (failure && !agentApplyFailed(agent)) return 'success'
  return status
}

// One line for lists and cards; the detail page shows the whole message.
export function syncFailureReason(agent) {
  return String(agent?.last_apply_message || '').split(/[\r\n]+/).map((line) => line.trim()).find(Boolean) || ''
}

function normalizeRevision(value, fallback = 0) {
  const parsed = Number(value)
  return Number.isFinite(parsed) && parsed >= 0 ? parsed : fallback
}

export function getAgentStatusLabel(status) {
  const map = locale.value === 'en-US'
    ? { online: 'Online', offline: 'Offline', failed: 'Sync failed', pending: 'Syncing' }
    : { online: '在线', offline: '离线', failed: '同步失败', pending: '同步中' }
  return map[status] || '—'
}

export function getModeLabel(mode) {
  if (locale.value === 'en-US') {
    if (mode === 'local') return 'Local'
    if (mode === 'master') return 'Master'
    return 'Pull'
  }
  if (mode === 'local') return '本机'
  if (mode === 'master') return '主控'
  return '拉取'
}

export function getHostname(url) {
  try { return url ? new URL(url).hostname : '' } catch { return '' }
}

/**
 * Display address for agent list/cards.
 * Prefer configured DDNS domain over agent_url hostname / last_seen IP,
 * so nodes with DDNS keep showing the domain even when agent_url is an IP URL.
 */
export function getAgentEndpointLabel(agent) {
  if (!agent) return '—'
  const domain = typeof agent.ddns_domain === 'string' ? agent.ddns_domain.trim() : ''
  if (domain) return domain
  const host = getHostname(agent.agent_url)
  if (host) return host
  const ip = typeof agent.last_seen_ip === 'string' ? agent.last_seen_ip.trim() : ''
  if (ip) return ip
  return '—'
}

/**
 * Split the ddns_domain text field into individual domains.
 * Accepts comma / Chinese comma / newline separators, mirroring the backend.
 */
export function splitDdnsDomains(value) {
  if (typeof value !== 'string') return []
  const seen = new Set()
  const domains = []
  for (const part of value.split(/[,，\n\r]/)) {
    const domain = part.trim()
    if (!domain || seen.has(domain)) continue
    seen.add(domain)
    domains.push(domain)
  }
  return domains
}

/**
 * Compact endpoint display for dense tiles: the first domain plus the count
 * of additional ones, so multi-domain DDNS configs stay on a single line.
 * `full` keeps the complete label for tooltips.
 */
export function getAgentEndpointDisplay(agent) {
  const full = getAgentEndpointLabel(agent)
  const domains = splitDdnsDomains(agent && agent.ddns_domain)
  if (domains.length <= 1) return { primary: full, extraCount: 0, full }
  return { primary: domains[0], extraCount: domains.length - 1, full }
}

export function timeAgo(date) {
  if (!date) return '—'
  const seconds = Math.floor((Date.now() - new Date(date)) / 1000)
  if (!Number.isFinite(seconds)) return '—'
  if (seconds < 60) return locale.value === 'en-US' ? 'Just now' : '刚刚'
  const m = Math.floor(seconds / 60)
  if (m < 60) return `${m}m`
  const h = Math.floor(m / 60)
  if (h < 24) return `${h}h`
  return `${Math.floor(h / 24)}d`
}

export function timeAgoLong(date) {
  if (!date) return '—'
  const en = locale.value === 'en-US'
  const seconds = Math.floor((Date.now() - new Date(date)) / 1000)
  if (!Number.isFinite(seconds)) return '—'
  if (seconds < 60) return en ? 'Just now' : '刚刚'
  const minutes = Math.floor(seconds / 60)
  if (minutes < 60) return en ? `${minutes}m ago` : `${minutes} 分钟前`
  const hours = Math.floor(minutes / 60)
  if (hours < 24) return en ? `${hours}h ago` : `${hours} 小时前`
  const days = Math.floor(hours / 24)
  return en ? `${days}d ago` : `${days} 天前`
}
