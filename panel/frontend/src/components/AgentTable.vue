<template>
  <ResourceList class="agent-table" :aria-label="t('agents.table.listAria')" data-testid="agent-table">
    <template v-if="selectable" #header>
      <label class="agent-table__select-all">
        <input
          type="checkbox"
          class="agent-table__checkbox"
          :aria-label="t('agents.table.selectAll')"
          :checked="allSelected"
          :indeterminate.prop="indeterminate"
          :disabled="!agents.length"
          data-testid="agent-table-select-all"
          @change="$emit('select-all')"
        />
        <span>{{ t('agents.table.selectAll') }}</span>
      </label>
    </template>

    <ResourceRow
      v-for="agent in agents"
      :key="agent.id"
      class="agent-table__row"
      :class="{ 'agent-table__row--selected': selectable && isSelected(agent) }"
      :title="agent.name"
      :selectable="selectable"
      :selected="selectable && isSelected(agent)"
      :select-label="t('agents.table.selectRowAria', { name: agent.name })"
      :clickable="clickable || selectable"
      :muted="getAgentStatus(agent) === 'offline'"
      :data-testid="`agent-row-${agent.id}`"
      @update:selected="$emit('select', agent)"
      @open="handleRowClick(agent)"
    >
      <template #leading>
        <span class="agent-table__icon" :class="`agent-table__icon--${statusTone(agent)}`">
          <span :class="agent.is_local ? 'i-ph-house-line' : 'i-ph-hard-drives'"></span>
        </span>
      </template>
      <template #title>
        <button
          type="button"
          class="resource-row__title agent-table__name"
          :aria-label="selectable ? t('agents.table.selectRowAria', { name: agent.name }) : t('agents.table.viewRowAria', { name: agent.name })"
          @click.stop="handleRowClick(agent)"
        >{{ agent.name }}</button>
      </template>
      <template #badges>
        <BaseBadge
          :tone="agent.is_local ? 'primary' : 'neutral'"
          subtone="secondary"
          size="sm"
          class="agent-table__kind"
          data-testid="agent-table-kind-badge"
        >{{ agent.is_local ? t('agents.table.localBadge') : t('agents.table.remoteBadge') }}</BaseBadge>
        <StatusPill
          v-if="isAgentNeedsUpgrade(agent)"
          status="blocked"
          size="sm"
          data-testid="agent-table-needs-upgrade"
        />
      </template>
      <template #subtitle>
        <span class="agent-table__endpoint">{{ getAgentEndpointLabel(agent) }}</span>
      </template>
      <template #meta>
        <BaseBadge tone="neutral" size="sm" class="agent-table__mode">{{ agentModeLabel(agent.mode, t) }}</BaseBadge>
        <span class="agent-table__services" data-testid="agent-table-services" :title="t('agents.table.colServices')">
          <span class="i-ph-stack agent-table__meta-icon" aria-hidden="true"></span>
          {{ t('agents.table.webShort', { count: getAgentWebServiceCount(agent) }) }} ·
          {{ t('agents.table.portShort', { count: getAgentPortServiceCount(agent) }) }}
        </span>
        <span v-if="listTags(agent.tags).length" class="agent-table__tags">
          <BaseBadge v-for="tag in listTags(agent.tags).slice(0, 2)" :key="tag" tone="neutral" size="sm">{{ tag }}</BaseBadge>
          <BaseBadge v-if="listTags(agent.tags).length > 2" tone="neutral" size="sm">+{{ listTags(agent.tags).length - 2 }}</BaseBadge>
        </span>
        <span class="agent-table__time" :title="t('agents.table.colLastSeen')">{{ timeAgo(agent.last_seen_at) }}</span>
      </template>
      <template #status>
        <AgentStatusBadge :agent="agent" />
      </template>
      <template v-if="showActions" #actions>
        <BaseIconButton
          :title="t('agents.table.renameAction')"
          :aria-label="t('agents.table.renameAria', { name: agent.name })"
          :disabled="selectable"
          class="agent-table__action"
          @click.stop="$emit('rename', agent)"
        >
          <span class="i-ph-pencil-simple" aria-hidden="true"></span>
        </BaseIconButton>
        <BaseIconButton
          v-if="!agent.is_local"
          tone="danger"
          :title="t('agents.table.deleteAction')"
          :aria-label="t('agents.table.deleteAria', { name: agent.name })"
          :disabled="selectable"
          class="agent-table__action agent-table__action--delete"
          @click.stop="$emit('delete', agent)"
        >
          <span class="i-ph-trash" aria-hidden="true"></span>
        </BaseIconButton>
      </template>
    </ResourceRow>
  </ResourceList>
</template>

<script setup>
import AgentStatusBadge from './AgentStatusBadge.vue'
import BaseBadge from './base/BaseBadge.vue'
import BaseIconButton from './base/BaseIconButton.vue'
import ResourceList from './base/ResourceList.vue'
import ResourceRow from './base/ResourceRow.vue'
import StatusPill from './base/StatusPill.vue'
import { getAgentEndpointLabel, getAgentStatus, timeAgo } from '../utils/agentHelpers.js'
import {
  getAgentPortServiceCount,
  getAgentWebServiceCount,
  isAgentNeedsUpgrade,
} from './agent/agentUpgrade.js'
import { agentModeLabel } from './agent/agentEdit.js'
import { listTags } from './agent/detail/agentDetailFormat.js'
import { useI18n } from '../i18n/index.js'

// Compact node rows (default nodes list view). Wide screens keep everything
// on one line; phones fold each node into 2–3 lines via ResourceRow.
const props = defineProps({
  agents: { type: Array, default: () => [] },
  showActions: { type: Boolean, default: true },
  clickable: { type: Boolean, default: false },
  selectable: { type: Boolean, default: false },
  selectedKeys: { type: [Object, Array], default: () => new Set() },
  allSelected: { type: Boolean, default: false },
  indeterminate: { type: Boolean, default: false },
})

const emit = defineEmits(['click', 'rename', 'delete', 'select', 'select-all'])

const { t } = useI18n()

const STATUS_TONE = { online: 'success', offline: 'neutral', failed: 'danger', pending: 'warning' }

function statusTone(agent) {
  if (isAgentNeedsUpgrade(agent)) return 'warning'
  return STATUS_TONE[getAgentStatus(agent)] || 'neutral'
}

function isSelected(agent) {
  const key = String(agent?.id ?? '')
  if (props.selectedKeys instanceof Set) return props.selectedKeys.has(key)
  if (Array.isArray(props.selectedKeys)) return props.selectedKeys.includes(key)
  return false
}

function handleRowClick(agent) {
  if (props.selectable) {
    emit('select', agent)
    return
  }
  if (props.clickable) emit('click', agent)
}
</script>

<style scoped>
.agent-table__select-all {
  display: inline-flex;
  align-items: center;
  gap: var(--space-2);
  cursor: pointer;
}

.agent-table__checkbox {
  width: 1rem;
  height: 1rem;
  margin: 0;
  accent-color: var(--color-primary);
  cursor: pointer;
}

.agent-table__icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 100%;
  height: 100%;
  border-radius: inherit;
  font-size: 1rem;
}

.agent-table__icon--success { background: var(--color-success-50); color: var(--color-success); }
.agent-table__icon--warning { background: var(--color-warning-50); color: var(--color-warning); }
.agent-table__icon--danger { background: var(--color-danger-50); color: var(--color-danger); }
.agent-table__icon--neutral { background: var(--color-bg-subtle); color: var(--color-text-tertiary); }

.agent-table__row :deep(.resource-row__leading) {
  background: transparent;
}

.agent-table__name {
  min-width: 0;
  max-width: 100%;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  color: var(--color-text-primary);
  padding: 0;
  border: 0;
  background: transparent;
  font: inherit;
  font-size: var(--text-base);
  font-weight: var(--font-semibold);
  text-align: left;
  cursor: pointer;
}

.agent-table__name:hover {
  color: var(--color-primary);
}

.agent-table__name:focus-visible {
  outline: none;
  border-radius: var(--radius-xs);
  box-shadow: var(--shadow-focus);
}

.agent-table__endpoint {
  font-family: var(--font-mono);
  font-size: var(--text-xs);
  font-variant-numeric: tabular-nums;
}

.agent-table__kind {
  flex-shrink: 0;
}

.agent-table__services,
.agent-table__time {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1);
  white-space: nowrap;
  font-variant-numeric: tabular-nums;
}

.agent-table__time {
  min-width: 4.5rem;
  justify-content: flex-end;
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
}

.agent-table__meta-icon {
  color: var(--color-text-muted);
}

.agent-table__tags {
  display: inline-flex;
  gap: var(--space-1);
  min-width: 0;
}

@media (max-width: 1100px) {
  .agent-table__tags {
    display: none;
  }
}

@media (max-width: 640px) {
  .agent-table__tags {
    display: inline-flex;
  }

  .agent-table__time {
    min-width: 0;
    justify-content: flex-start;
  }
}
</style>
