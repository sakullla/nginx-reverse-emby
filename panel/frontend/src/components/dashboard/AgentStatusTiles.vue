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
  gap: 0 var(--space-4);
  grid-template-columns: repeat(auto-fit, minmax(min(100%, 17rem), 1fr));
}
.agent-tiles--detailed { grid-template-columns: minmax(0, 1fr); }

.agent-tile {
  --tone: var(--color-success);
  --dot: var(--color-success-solid);
  display: flex;
  align-items: center;
  gap: var(--space-2-5);
  min-width: 0;
  padding: var(--space-2) var(--space-1);
  min-height: 2.625rem;
  box-sizing: border-box;
  color: var(--color-text-primary);
  border-radius: var(--radius-sm);
  text-decoration: none;
  transition: background var(--duration-fast);
}
.agent-tile--offline { --tone: var(--color-text-secondary); --dot: var(--color-text-muted); }
.agent-tile--pending { --tone: var(--color-warning); --dot: var(--color-warning-solid); }
.agent-tile--failed { --tone: var(--color-danger); --dot: var(--color-danger-solid); }
.agent-tile:hover { background: var(--color-bg-subtle); }

.agent-tile__dot {
  flex: 0 0 auto;
  width: 7px;
  height: 7px;
  border-radius: 50%;
  background: var(--dot);
}
.agent-tile__body, .agent-tile__name-row, .agent-tile__meta {
  display: flex;
  min-width: 0;
  align-items: center;
  gap: var(--space-2);
}
.agent-tile__body { flex: 1; justify-content: space-between; }
.agent-tile__name-row { flex: 1 1 auto; }
.agent-tile__name, .agent-tile__endpoint {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.agent-tile__name { font-size: var(--text-sm); font-weight: var(--font-medium); }
.agent-tile__upgrade { color: var(--color-warning); font-size: var(--text-xs); flex-shrink: 0; }
.agent-tile__meta { flex-direction: row-reverse; font-size: var(--text-xs); max-width: 65%; }
.agent-tile__counts { display: grid; gap: 2px; font-size: var(--text-xs); color: var(--color-text-secondary); }
.agent-tile__endpoint { font-family: var(--font-mono); color: var(--color-text-tertiary); }
.agent-tile__status { color: var(--tone); flex-shrink: 0; font-weight: var(--font-medium); }
.agent-tile__arrow { font-size: 0.875rem; color: var(--color-text-muted); flex-shrink: 0; }
.agent-tile:hover .agent-tile__arrow { color: var(--color-primary); }

@container (max-width: 296px) {
  .agent-tile__body { align-items: flex-start; flex-direction: column; gap: 1px; }
  .agent-tile__meta { max-width: 100%; flex-direction: row; }
  .agent-tile__name-row { max-width: 100%; }
}
</style>
