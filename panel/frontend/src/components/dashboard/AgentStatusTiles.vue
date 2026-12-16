<template>
  <div class="agent-tiles" :class="{ 'agent-tiles--detailed': detailed }">
    <RouterLink
      v-for="agent in agents"
      :key="agent.id"
      :to="`/agents/${agent.id}`"
      class="agent-tile"
      :class="tileClass(agent)"
      :title="tileTitle(agent)"
      :aria-label="tileTitle(agent)"
      data-testid="agent-tile"
    >
      <span class="agent-tile__dot" aria-hidden="true"></span>
      <span class="agent-tile__body">
        <span class="agent-tile__name">{{ agent.name || agent.id }}</span>
        <span class="agent-tile__meta">
          <span class="agent-tile__status">{{ statusLabel(agent) }}</span>
          <span v-if="endpointLabel(agent)" class="agent-tile__endpoint">{{ endpointLabel(agent) }}</span>
        </span>
      </span>
      <span v-if="detailed" class="agent-tile__counts">
        <span>HTTP {{ agent.http_rules_count || 0 }}</span>
        <span>L4 {{ agent.l4_rules_count || 0 }}</span>
      </span>
    </RouterLink>
  </div>
</template>

<script setup>
import { getAgentSyncStatus } from '../../utils/syncStatus'
import { getAgentEndpointLabel } from '../../utils/agentHelpers'
import { locale } from '../../i18n/index.js'

defineProps({
  agents: { type: Array, default: () => [] },
  // 少量节点时切整行详细模式,避免宽卡里只有几个小磁贴
  detailed: { type: Boolean, default: false }
})

const STATUS_LABELS_ZH = {
  online: '已同步',
  pending: '待同步',
  failed: '同步失败',
  offline: '离线'
}

const STATUS_LABELS_EN = {
  online: 'Synced',
  pending: 'Pending Sync',
  failed: 'Sync Failed',
  offline: 'Offline'
}

function statusLabel(agent) {
  const en = locale.value === 'en-US'
  const map = en ? STATUS_LABELS_EN : STATUS_LABELS_ZH
  return map[getAgentSyncStatus(agent)] || (en ? 'Unknown' : '未知')
}

// 磁贴副信息展示节点入口地址:优先 DDNS 域名,其次 agent_url 主机名 / last_seen IP
function endpointLabel(agent) {
  const label = getAgentEndpointLabel(agent)
  return label === '—' ? '' : label
}

function tileTitle(agent) {
  const name = agent.name || agent.id
  const status = statusLabel(agent)
  const endpoint = endpointLabel(agent)
  const sep = locale.value === 'en-US' ? ', ' : '，'
  return endpoint ? `${name}${sep}${status}${sep}${endpoint}` : `${name}${sep}${status}`
}

function tileClass(agent) {
  const status = getAgentSyncStatus(agent)
  return {
    'agent-tile--offline': status === 'offline',
    'agent-tile--failed': status === 'failed',
    'agent-tile--pending': status === 'pending'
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
    transform var(--duration-fast) var(--ease-default);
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

.agent-tile--pending .agent-tile__dot {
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
}

.agent-tile__name {
  font-size: var(--text-sm);
  font-weight: 600;
  color: var(--color-text-primary);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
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
  font-variant-numeric: tabular-nums;
}

.agent-tile--offline .agent-tile__status,
.agent-tile--failed .agent-tile__status {
  color: var(--color-danger, #ef4444);
  font-weight: 600;
}

.agent-tile--pending .agent-tile__status {
  color: var(--color-warning, #fbbf24);
}
</style>
