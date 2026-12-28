<template>
  <ResourceList
    class="agent-table"
    :class="{ 'agent-table--bulk': selectable, 'agent-table--actions': showActions && !selectable }"
    :aria-label="t('agents.table.listAria')"
    data-testid="agent-table"
  >
    <template #header>
      <label v-if="selectable" class="agent-table__select-all">
        <input
          type="checkbox"
          class="agent-table__checkbox"
          :checked="allSelected"
          :indeterminate.prop="indeterminate"
          :disabled="!agents.some(canDelete)"
          data-testid="agent-table-select-all"
          @change="$emit('select-all')"
        />
        {{ t('agents.table.selectAll') }}
      </label>
      <span v-else>{{ t('agents.table.colNode') }}</span>
      <span>{{ t('agents.table.colStatus') }}</span>
      <span class="agent-table__col-services">{{ t('agents.table.colServices') }}</span>
    </template>

    <li
      v-for="{ agent, name, endpoint, offline, lastSeen, services } in rows"
      :key="agent.id"
      class="agent-table__row resource-row"
      :class="{ 'is-selected': selectable && isSelected(agent) }"
      :data-testid="`agent-row-${agent.id}`"
    >
      <component
        :is="selectable ? 'label' : clickable ? 'button' : 'div'"
        class="agent-table__content"
        :type="!selectable && clickable ? 'button' : undefined"
        :title="selectable && !canDelete(agent) ? t('agents.page.localNodeCannotDelete') : undefined"
        @click="!selectable && clickable && $emit('click', agent)"
      >
        <input
          v-if="selectable"
          type="checkbox"
          class="agent-table__checkbox"
          :checked="isSelected(agent)"
          :disabled="!canDelete(agent)"
          :aria-label="canDelete(agent) ? t('agents.table.selectRowAria', { name }) : t('agents.page.localNodeCannotDelete')"
          data-testid="resource-row-select"
          @change="$emit('select', agent)"
        />
        <span class="agent-table__identity">
          <span class="agent-table__name" :title="name">{{ name }}</span>
          <span class="agent-table__address" :title="endpoint.full">
            <span v-if="agent.is_local" class="agent-table__local">{{ t('agents.table.localBadge') }}</span>
            <span v-if="endpoint.primary !== '—'" class="agent-table__endpoint">{{ endpoint.primary }}</span>
            <span v-if="endpoint.extraCount">+{{ endpoint.extraCount }}</span>
          </span>
        </span>
        <span class="agent-table__status">
          <AgentStatusBadge :agent="agent" />
          <span v-if="offline" class="agent-table__time" :title="agent.last_seen_at || undefined" data-testid="agent-table-last-seen">{{ lastSeen }}</span>
          <span
            v-if="isAgentNeedsUpgrade(agent)"
            class="agent-table__upgrade"
            :title="t('agents.card.upgradeHint')"
            data-testid="agent-table-needs-upgrade"
          >{{ t('agents.status.needsUpgrade') }}</span>
        </span>
        <span class="agent-table__services" :title="services.detail" data-testid="agent-table-services">
          <span aria-hidden="true">{{ services.total }}<span class="agent-table__unit">{{ t('agents.table.servicesUnit') }}</span></span>
          <span class="visually-hidden">{{ services.detail }}</span>
        </span>
      </component>
      <template v-if="showActions && !selectable">
        <BaseActionMenu
          :label="t('agents.table.actionsAria', { name })"
          :items="canDelete(agent) ? actions : localActions"
          data-testid="agent-row-actions"
          @select="item => $emit(item.id === 'edit' ? 'rename' : 'delete', agent)"
        />
      </template>
    </li>
  </ResourceList>
</template>

<script setup>
import { computed } from 'vue'
import AgentStatusBadge from './AgentStatusBadge.vue'
import BaseActionMenu from './base/BaseActionMenu.vue'
import ResourceList from './base/ResourceList.vue'
import { canDeleteAgent as canDelete, getAgentEndpointDisplay, getAgentStatus, timeAgoLong } from '../utils/agentHelpers.js'
import {
  getAgentPortServiceCount,
  getAgentTotalServiceCount,
  getAgentWebServiceCount,
  isAgentNeedsUpgrade,
} from './agent/agentUpgrade.js'
import { useI18n } from '../i18n/index.js'

const props = defineProps({
  agents: { type: Array, default: () => [] },
  showActions: { type: Boolean, default: true },
  clickable: { type: Boolean, default: false },
  selectable: { type: Boolean, default: false },
  selectedKeys: { type: [Object, Array], default: () => new Set() },
  allSelected: { type: Boolean, default: false },
  indeterminate: { type: Boolean, default: false },
})

defineEmits(['click', 'rename', 'delete', 'select', 'select-all'])

const { t } = useI18n()
const rows = computed(() => props.agents.map(agent => ({
  agent,
  name: agent.name || agent.id || t('agents.page.unnamed'),
  endpoint: getAgentEndpointDisplay(agent),
  offline: getAgentStatus(agent) === 'offline',
  lastSeen: lastSeenText(agent.last_seen_at),
  services: {
    total: getAgentTotalServiceCount(agent),
    detail: t('agents.card.servicesSummary', {
      web: getAgentWebServiceCount(agent),
      port: getAgentPortServiceCount(agent),
    }),
  },
})))
const actions = computed(() => [
  { id: 'edit', label: t('agents.table.renameAction') },
  { id: 'delete', label: t('agents.table.deleteAction'), tone: 'danger' },
])

const localActions = computed(() => actions.value.filter((item) => item.id === 'edit'))

function lastSeenText(value) {
  const time = timeAgoLong(value)
  return time === '—' ? t('agents.card.neverReported') : t('agents.card.lastOnline', { time })
}

function isSelected(agent) {
  const key = String(agent.id)
  if (props.selectedKeys instanceof Set) return props.selectedKeys.has(key)
  return Array.isArray(props.selectedKeys) && props.selectedKeys.includes(key)
}
</script>

<style scoped>
.agent-table {
  container-type: inline-size;
  --columns: minmax(0, 1fr) minmax(9.5rem, 14rem) 5.5rem;
  --action: 0px;
}

.agent-table--actions { --action: 2.25rem; }

.agent-table__col-services,
.agent-table__services {
  text-align: right;
}

.agent-table :deep(.resource-list__header),
.agent-table__content {
  display: grid;
  grid-template-columns: var(--columns);
  column-gap: var(--space-4);
  align-items: center;
  text-align: left;
  min-width: 0;
}

.agent-table :deep(.resource-list__header) { padding-right: var(--action); }

.agent-table__row {
  display: flex;
  align-items: center;
  transition: background-color var(--duration-fast) var(--ease-default), box-shadow var(--duration-fast) var(--ease-default);
}

.agent-table__row > :last-child:not(.agent-table__content) {
  width: var(--action);
  justify-content: flex-end;
}

.agent-table__content {
  flex: 1;
  background: transparent;
  border: 0;
  padding: var(--space-2-5) 0;
  box-sizing: border-box;
  font: inherit;
  font-size: var(--text-sm);
  line-height: 1.5;
  color: var(--color-text-secondary);
  font-variant-numeric: tabular-nums;
  position: relative;
}

button.agent-table__content,
label.agent-table__content,
.agent-table__select-all { cursor: pointer; }
label.agent-table__content:has(:disabled) { cursor: not-allowed; }

/* Same edge bleed as ResourceRow: text stays in line with the page title. */
@media (hover: hover) {
  .agent-table__row:hover {
    background: var(--color-bg-subtle);
    box-shadow: -0.5rem 0 0 var(--color-bg-subtle), 0.5rem 0 0 var(--color-bg-subtle);
  }
  button.agent-table__content:hover .agent-table__name { color: var(--color-primary); }
}

.agent-table__row.is-selected {
  background: var(--color-primary-50);
  box-shadow: -0.5rem 0 0 var(--color-primary-50), 0.5rem 0 0 var(--color-primary-50);
}
.agent-table__content:focus-visible { outline-offset: 1px; }
.agent-table__checkbox { width: 1rem; height: 1rem; margin: 0; accent-color: var(--color-primary); cursor: inherit; }
.agent-table__select-all { display: flex; gap: var(--space-3); align-items: center; }
.agent-table__content > .agent-table__checkbox { position: absolute; left: 0; }
.agent-table--bulk .agent-table__identity { padding-left: var(--space-7); }
.agent-table__identity,
.agent-table__status { display: grid; gap: 1px; min-width: 0; }
.agent-table__name,
.agent-table__endpoint { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.agent-table__name { color: var(--color-text-primary); font-size: var(--text-base); font-weight: var(--font-semibold); }
.agent-table__address { display: flex; align-items: center; gap: var(--space-1-5); min-width: 0; font-size: var(--text-xs); color: var(--color-text-tertiary); }
.agent-table__address:empty { display: none; }
.agent-table__local { white-space: nowrap; }
.agent-table__endpoint { font-family: var(--font-mono); }
.agent-table__time { color: var(--color-text-tertiary); font-size: var(--text-xs); }
.agent-table__upgrade { color: var(--color-warning-text); font-size: var(--text-xs); }
.agent-table__unit { display: none; }

@container (max-width: 39rem) {
  .agent-table :deep(.resource-list__header:not(:has(label))) { display: none; }
  .agent-table :deep(.resource-list__header > span) { display: none; }
  .agent-table__content {
    grid-template-columns: minmax(0, 1fr) auto;
    gap: 1px var(--space-3);
  }
  .agent-table--bulk .agent-table__content { padding-left: var(--space-7); }
  .agent-table--bulk .agent-table__identity { padding-left: 0; }
  .agent-table__identity { grid-row: 1 / span 2; }
  .agent-table__status { justify-items: end; }
  .agent-table__services { grid-column: 2; text-align: right; font-size: var(--text-xs); color: var(--color-text-tertiary); }
  .agent-table__unit { display: inline; margin-left: 0.25em; }
  .agent-table__row > :last-child:not(.agent-table__content) { min-height: 2.5rem; }
}
</style>
