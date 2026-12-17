<template>
  <div class="agent-tiles" :class="{ 'agent-tiles--detailed': detailed }">
    <RouterLink
      v-for="agent in agents"
      :key="agent.id"
      :to="`/agents/${encodeURIComponent(agent.id)}`"
      class="agent-tile"
      :class="tileClass(agent)"
      :title="tileTitle(agent)"
      :aria-label="tileTitle(agent)"
      data-testid="agent-tile"
    >
      <span class="agent-tile__dot" aria-hidden="true"></span>
      <span class="agent-tile__body">
        <span class="agent-tile__name-row">
          <span class="agent-tile__name">{{ agent.name || agent.id }}</span>
          <span v-if="isNeedsUpgrade(agent)" class="agent-tile__upgrade" data-testid="agent-tile-upgrade">
            {{ t('overview.tiles.needsUpgrade') }}
          </span>
        </span>
        <span class="agent-tile__meta">
          <span class="agent-tile__status">{{ statusLabel(agent) }}</span>
          <span v-if="endpointLabel(agent)" class="agent-tile__endpoint">{{ endpointLabel(agent) }}</span>
        </span>
      </span>
      <span v-if="detailed" class="agent-tile__counts">
        <span>{{ t('overview.tiles.webCount', { count: serviceCount(agent, 'web') }) }}</span>
        <span>{{ t('overview.tiles.portCount', { count: serviceCount(agent, 'port') }) }}</span>
      </span>
    </RouterLink>
  </div>
</template>

<script setup>
import { RouterLink } from 'vue-router'
import { getAgentSyncStatus } from '../../utils/syncStatus'
import { getAgentEndpointLabel } from '../../utils/agentHelpers'
import { AGENT_CONFIG_BLOCKED_NEEDS_UPGRADE } from '../../api/serviceReferences'
import { useI18n } from '../../i18n'

defineProps({
  agents: { type: Array, default: () => [] },
  detailed: { type: Boolean, default: false }
})

const { locale, t } = useI18n()

function isNeedsUpgrade(agent) {
  return agent?.needs_upgrade === true || agent?.config_blocked === AGENT_CONFIG_BLOCKED_NEEDS_UPGRADE
}

function serviceCount(agent, kind) {
  if (agent?.services_count && typeof agent.services_count === 'object') {
    return Number(agent.services_count[kind]) || 0
  }
  return kind === 'web' ? (Number(agent?.http_rules_count) || 0) : (Number(agent?.l4_rules_count) || 0)
}

function statusLabel(agent) {
  const status = getAgentSyncStatus(agent)
  if (status === 'online') return t('overview.tiles.synced')
  if (status === 'pending') return t('overview.tiles.pending')
  if (status === 'failed') return t('overview.tiles.failed')
  if (status === 'offline') return t('overview.tiles.offline')
  return t('overview.tiles.unknown')
}

function endpointLabel(agent) {
  const label = getAgentEndpointLabel(agent)
  return label === '—' ? '' : label
}

function tileTitle(agent) {
  const name = agent.name || agent.id
  const status = isNeedsUpgrade(agent) ? `${statusLabel(agent)} (${t('overview.tiles.needsUpgrade')})` : statusLabel(agent)
  const endpoint = endpointLabel(agent)
  const sep = locale.value === 'en-US' ? ', ' : '，'
  return endpoint ? `${name}${sep}${status}${sep}${endpoint}` : `${name}${sep}${status}`
}

function tileClass(agent) {
  const status = getAgentSyncStatus(agent)
  return {
    'agent-tile--offline': status === 'offline',
    'agent-tile--failed': status === 'failed',
    'agent-tile--pending': status === 'pending',
    'agent-tile--upgrade': isNeedsUpgrade(agent)
  }
}
</script>

<style scoped>
.agent-tiles {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(180px, 1fr));
  gap: var(--space-3);
  align-content: start;
}

.agent-tiles--detailed {
  grid-template-columns: 1fr;
}

.agent-tiles--detailed .agent-tile {
  padding: var(--space-3) var(--space-4);
}

.agent-tile__counts {
  display: inline-flex;
  align-items: center;
  gap: var(--space-3);
  margin-left: auto;
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
  font-variant-numeric: tabular-nums;
  white-space: nowrap;
  flex-shrink: 0;
}

.agent-tile {
  display: flex;
  align-items: center;
  gap: var(--space-3);
  padding: var(--space-2-5) var(--space-3);
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-lg);
  text-decoration: none;
  min-width: 0;
  transition: background var(--duration-fast) var(--ease-default),
    border-color var(--duration-fast) var(--ease-default),
    box-shadow var(--duration-fast) var(--ease-default);
}

.agent-tile:hover {
  border-color: var(--color-border-strong);
  box-shadow: var(--shadow-sm);
}

.agent-tile__dot {
  width: var(--space-2);
  height: var(--space-2);
  border-radius: 50%;
  background: var(--color-success, #34d399);
  box-shadow: 0 0 0 3px var(--color-success-subtle);
  flex-shrink: 0;
}

.agent-tile--pending .agent-tile__dot,
.agent-tile--upgrade .agent-tile__dot {
  background: var(--color-warning, #fbbf24);
  box-shadow: 0 0 0 3px var(--color-warning-subtle);
}

.agent-tile--failed .agent-tile__dot {
  background: var(--color-danger, #ef4444);
  box-shadow: 0 0 0 3px var(--color-danger-subtle);
}

.agent-tile--offline .agent-tile__dot {
  background: var(--color-text-muted);
  box-shadow: 0 0 0 3px var(--color-bg-active);
}

.agent-tile__body {
  display: flex;
  flex-direction: column;
  gap: 0.15rem;
  min-width: 0;
  flex: 1;
}

.agent-tile__name-row {
  display: flex;
  align-items: center;
  gap: var(--space-1-5);
  min-width: 0;
}

.agent-tile__name {
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.agent-tile__upgrade {
  display: inline-flex;
  align-items: center;
  padding: 0 var(--space-1-5);
  height: 1.125rem;
  border-radius: var(--radius-full);
  background: var(--color-warning-50);
  border: 1px solid color-mix(in srgb, var(--color-warning) 22%, transparent);
  color: var(--color-warning);
  font-size: var(--text-2xs);
  font-weight: var(--font-semibold);
  white-space: nowrap;
  flex-shrink: 0;
}

.agent-tile__meta {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
  min-width: 0;
}

.agent-tile__status {
  flex-shrink: 0;
}

.agent-tile__endpoint {
  min-width: 0;
  flex: 1 1 auto;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-family: var(--font-mono);
  font-variant-numeric: tabular-nums;
}

.agent-tile--offline .agent-tile__status,
.agent-tile--failed .agent-tile__status {
  color: var(--color-danger, #ef4444);
  font-weight: var(--font-semibold);
}

.agent-tile--pending .agent-tile__status {
  color: var(--color-warning, #d97706);
}
</style>
