// Helpers shared across agent list, table, card, and detail views.
import { AGENT_CONFIG_BLOCKED_NEEDS_UPGRADE } from '../../api/serviceReferences.js'

export function packageDigest(value) {
  const digest = String(value || '').trim().toLowerCase()
  return /^[0-9a-f]{64}$/.test(digest) ? digest : ''
}

// The original join label may predate several hot restarts. Prefer the
// executable's identity and never display an unconfirmed target as running.
export function runningPackageLabel(agent, t) {
  const digest = packageDigest(agent?.runtime_package_sha256)
  if (!digest || agent.is_local) return agent?.runtime_package_version || agent?.version || '—'
  const desired = String(agent.desired_version || '').trim()
  const aligned = digest === packageDigest(agent.desired_package_sha256)
  if (aligned && desired && !desired.startsWith('sha256:')) return desired
  const key = aligned && !desired ? 'panelBuild' : 'runningBuild'
  return t(`agents.detail.system.${key}`, { id: digest.slice(0, 8) })
}

export function isAgentNeedsUpgrade(agent) {
  if (!agent || typeof agent !== 'object') return false
  if (agent.needs_upgrade === true) return true
  return String(agent.config_blocked || '').trim() === AGENT_CONFIG_BLOCKED_NEEDS_UPGRADE
}

export function getAgentWebServiceCount(agent) {
  return Number(agent?.services_count?.web ?? agent?.http_rules_count) || 0
}

export function getAgentPortServiceCount(agent) {
  return Number(agent?.services_count?.port ?? agent?.l4_rules_count) || 0
}

export function getAgentTotalServiceCount(agent) {
  return getAgentWebServiceCount(agent) + getAgentPortServiceCount(agent)
}

export function entryServiceCount(agent) {
  if (agent?.entry_count_unknown) return null
  if (agent?.services_count || agent?.http_rules_count != null || agent?.l4_rules_count != null) {
    return getAgentTotalServiceCount(agent)
  }
  return Number.isSafeInteger(agent?.services_total) ? agent.services_total : null
}

const DDNS_STATUS_TONE = Object.freeze({
  ok: 'success',
  error: 'danger',
  disabled: 'neutral',
  idle: 'info'
})

export function localizedDdnsStatusBadge(status, t) {
  const key = String(status || '').trim()
  if (!key) return { label: '—', tone: 'neutral' }
  const i18nKey = `agents.ddns.statusLabel.${key}`
  const translated = t(i18nKey)
  return {
    label: translated !== i18nKey ? translated : key,
    tone: DDNS_STATUS_TONE[key] || 'neutral'
  }
}
