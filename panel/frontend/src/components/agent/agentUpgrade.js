// Helpers shared across agent list, table, card, and detail views.
import { AGENT_CONFIG_BLOCKED_NEEDS_UPGRADE } from '../../api/serviceReferences.js'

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

const DDNS_STATUS_TONE = Object.freeze({
  ok: 'success',
  error: 'danger',
  disabled: 'neutral',
  idle: 'warning'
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
