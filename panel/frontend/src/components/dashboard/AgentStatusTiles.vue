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
      <span v-if="detailed" class="agent-tile__counts tabular-nums">
        <span>{{ t('overview.tiles.webCount', { count: serviceCount(agent, 'web') }) }}</span>
        <span>{{ t('overview.tiles.portCount', { count: serviceCount(agent, 'port') }) }}</span>
      </span>
      <span class="agent-tile__arrow i-ph-caret-right" aria-hidden="true"></span>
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
  grid-template-columns: repeat(auto-fill, minmax(15rem, 1fr));
  gap: var(--space-2);
  align-content: start;
}

.agent-tiles--detailed {
  grid-template-columns: 1fr;
}

.agent-tile {
  display: flex;
  align-items: center;
  gap: var(--space-3);
  min-width: 0;
  min-height: 3.25rem;
  padding: var(--space-2-5) var(--space-3);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
  text-decoration: none;
  transition:
    background var(--duration-fast) var(--ease-default),
    border-color var(--duration-fast) var(--ease-default),
    box-shadow var(--duration-fast) var(--ease-default);
}

.agent-tile:hover {
  background: var(--color-bg-hover);
  border-color: var(--color-border-strong);
  box-shadow: var(--shadow-xs);
}

.agent-tile:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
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

.agent-tile__arrow {
  width: 0.875rem;
  height: 0.875rem;
  color: var(--color-text-muted);
  flex-shrink: 0;
  opacity: 0.65;
  transition: transform var(--duration-fast) var(--ease-default), opacity var(--duration-fast) var(--ease-default);
}

.agent-tile:hover .agent-tile__arrow {
  opacity: 1;
  color: var(--color-primary);
  transform: translateX(2px);
}

.agent-tile__dot {
  width: 0.5rem;
  height: 0.5rem;
  border-radius: 50%;
  background: var(--color-success-solid, var(--color-success));
  box-shadow: 0 0 0 3px var(--color-success-soft, var(--color-success-subtle));
  flex-shrink: 0;
}

.agent-tile--pending .agent-tile__dot,
.agent-tile--upgrade .agent-tile__dot {
  background: var(--color-warning-solid, var(--color-warning));
  box-shadow: 0 0 0 3px var(--color-warning-soft, var(--color-warning-subtle));
}

.agent-tile--failed .agent-tile__dot {
  background: var(--color-danger-solid, var(--color-danger));
  box-shadow: 0 0 0 3px var(--color-danger-soft, var(--color-danger-subtle));
}

.agent-tile--offline .agent-tile__dot {
  background: var(--color-text-muted);
  box-shadow: 0 0 0 3px var(--color-bg-active);
}

.agent-tile__body {
  display: flex;
  flex-direction: column;
  gap: 2px;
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
  padding: 0 var(--space-2);
  height: 1.25rem;
  border: 1px solid var(--color-warning-border);
  border-radius: var(--radius-pill);
  background: var(--color-warning-soft, var(--color-warning-subtle));
  color: var(--color-warning-text, var(--color-warning));
  font-size: var(--text-xs);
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
  color: var(--color-danger-text, var(--color-danger));
  font-weight: var(--font-semibold);
}

.agent-tile--pending .agent-tile__status {
  color: var(--color-warning-text, var(--color-warning));
}
</style>
