<template>
  <ResourceList class="relay-list" :aria-label="t('infra.relay.listAria')" data-testid="relay-list">
    <template #header>
      <label v-if="selectable" class="relay-list__select-all">
        <input
          type="checkbox"
          :checked="allSelected"
          :indeterminate.prop="indeterminate"
          :disabled="!rows.some(row => !row.managed)"
          data-testid="relay-table-select-all"
          @change="$emit('select-all')"
        >
        {{ t('infra.common.selectAllPage') }}
      </label>
      <div v-else class="relay-list__head" aria-hidden="true">
        <span>{{ t('infra.relay.colName') }}</span>
        <span>{{ t('infra.relay.publicEndpointLabel') }}</span>
        <span>{{ t('infra.relay.colServices') }}</span>
        <span>{{ t('infra.relay.colStatus') }}</span>
      </div>
    </template>

    <ResourceRow
      v-for="row in rows"
      :key="row.key"
      :title="row.name"
      :selectable="selectable && !row.managed"
      :selected="selectable && !row.managed && isSelected(row.key)"
      :select-label="t('infra.relay.selectListenerAria', { id: row.listener.id })"
      :muted="!row.listener.enabled"
      :clickable="canWrite && !row.managed"
      :class="{ 'relay-list__row--open': expanded.has(row.key) }"
      data-testid="relay-row"
      @update:selected="$emit('select', row.listener)"
      @open="!row.managed && $emit(selectable ? 'select' : 'edit', row.listener)"
    >
      <template #title>
        <span class="relay-list__name" :title="row.name">{{ row.name }}</span>
        <RowDetailsToggle
          :open="expanded.has(row.key)"
          :controls="`${uid}-${row.key}`"
          :name="row.name"
          @toggle="toggleDetails(row.key)"
        />
      </template>
      <template #subtitle>
        <span class="relay-list__id">#{{ row.listener.id }}</span>
        <RelayTransport :transport="row.transport" data-testid="relay-row-transport" />
        <span v-if="!agent" class="relay-list__node">
          <span class="i-ph-hard-drives" aria-hidden="true"></span>
          <AgentBadge :item="row.listener" plain />
        </span>
      </template>

      <template #meta>
        <RelayEndpoint
          class="relay-list__endpoint"
          data-testid="relay-row-endpoint"
          :row="row"
          :selectable="selectable"
        />
        <RelayServiceLinks class="relay-list__refs" :row="row" />
        <div
          v-show="expanded.has(row.key)"
          :id="`${uid}-${row.key}`"
          class="relay-list__facts"
          data-testid="relay-row-details"
          @click.stop
        >
          <RelayFacts :row="row" :selectable="selectable" />
          <ResourceTags
            v-if="!selectable && row.tags.length"
            :tags="row.tags"
            card
            @select="$emit('select-tag', $event)"
          />
        </div>
      </template>

      <template #status>
        <span class="relay-list__state">{{ row.status }}</span>
        <BaseSwitch
          v-if="canWrite && !selectable && !row.managed"
          size="sm"
          :model-value="Boolean(row.listener.enabled)"
          :aria-label="row.toggleLabel + ' · ' + row.name"
          :disabled="pendingToggles.has(row.key)"
          :title="row.toggleLabel"
          data-testid="relay-row-toggle"
          @update:model-value="$emit('toggle', row.listener)"
        />
      </template>

      <template v-if="!selectable" #actions>
        <BaseActionMenu
          :items="row.managed || !canWrite ? managedMenu : menuItems"
          :label="t('common.moreActions') + ' · ' + row.name"
          data-testid="relay-row-menu"
          @select="onAction(row.listener, $event.id)"
        />
      </template>
    </ResourceRow>

    <li v-if="!listeners.length" class="relay-list__empty">{{ t('infra.common.noData') }}</li>
  </ResourceList>
</template>

<script setup>
import { useResourceAccess } from '../../context/resourceAccess.js'
import { computed, reactive, useId } from 'vue'
import { useI18n } from '../../i18n'
import { BaseActionMenu, BaseSwitch, ResourceList, ResourceRow } from '../base'
import AgentBadge from '../common/AgentBadge.vue'
import RelayEndpoint from './RelayEndpoint.vue'
import RelayTransport from './RelayTransport.vue'
import ResourceTags from '../common/ResourceTags.vue'
import RowDetailsToggle from '../certs/RowDetailsToggle.vue'
import RelayFacts from './RelayFacts.vue'
import RelayServiceLinks from './RelayServiceLinks.vue'
import { presentListener, relayActions } from './relayPresentation'

const props = defineProps({
  listeners: { type: Array, default: () => [] },
  agent: { type: Object, default: null },
  serviceLinksByListener: { type: Object, default: () => ({}) },
  selectable: { type: Boolean, default: false },
  selectedKeys: { type: [Object, Array], default: () => new Set() },
  allSelected: { type: Boolean, default: false },
  indeterminate: { type: Boolean, default: false },
  pendingToggles: { type: Object, default: () => new Set() }
})
const emit = defineEmits(['toggle', 'edit', 'delete', 'select', 'select-all', 'traffic-click', 'select-tag'])
const { t } = useI18n()
const { canWrite } = useResourceAccess()
const menuItems = computed(() => relayActions(t))
const managedMenu = computed(() => relayActions(t, true))
const rows = computed(() => props.listeners.map(listener =>
  presentListener(listener, t, props.serviceLinksByListener[listener.id])
))

const uid = useId()
const expanded = reactive(new Set())
function toggleDetails(key) {
  if (!expanded.delete(key)) expanded.add(key)
}

function isSelected(key) {
  if (props.selectedKeys instanceof Set) return props.selectedKeys.has(key)
  return Array.isArray(props.selectedKeys) && props.selectedKeys.includes(key)
}

function onAction(listener, id) {
  if (!canWrite.value && id !== 'traffic') return
  emit(id === 'traffic' ? 'traffic-click' : id, listener)
}
</script>

<style scoped>
.relay-list {
  container: relays / inline-size;
  --cols: minmax(9rem, 1.15fr) minmax(10.5rem, 1.45fr) minmax(7.5rem, 1fr) 7rem 2.25rem;
}

.relay-list__head,
.relay-list :deep(.resource-row) {
  display: grid;
  grid-template-columns: var(--cols);
  gap: 0 var(--space-4);
  align-items: center;
}

.relay-list__head { width: 100%; }

.relay-list :deep(.resource-row) {
  grid-template-areas:
    'main endpoint refs status actions'
    'facts facts facts facts facts';
  min-height: 4.5rem;
  padding-block: var(--space-3);
}

.relay-list :deep(.resource-row--selectable) {
  grid-template-columns: 1rem var(--cols);
  grid-template-areas:
    'check main endpoint refs status actions'
    '. facts facts facts facts facts';
}

.relay-list :deep(.resource-row__select) { grid-area: check; }
.relay-list :deep(.resource-row__main) { grid-area: main; grid-template-columns: minmax(0, 1fr); }
.relay-list :deep(.resource-row__title-line) { flex-wrap: nowrap; gap: var(--space-1); }
.relay-list :deep(.resource-row__meta) { display: contents; }
.relay-list :deep(.resource-row__actions) { grid-area: actions; }
.relay-list :deep(.resource-row__status) {
  grid-area: status;
  flex-direction: row-reverse;
  justify-content: flex-end;
  gap: var(--space-2);
}

.relay-list__state { color: var(--color-text-secondary); font-size: var(--text-sm); }
.relay-list__id { color: var(--color-text-secondary); font-variant-numeric: tabular-nums; }

.relay-list__select-all {
  display: inline-flex;
  align-items: center;
  gap: var(--space-2);
  cursor: pointer;
}

.relay-list__select-all input {
  width: 1rem;
  height: 1rem;
  margin: 0;
  accent-color: var(--color-primary);
}

.relay-list__name {
  min-width: 0;
  color: var(--color-text-primary);
  font-size: var(--text-base);
  font-weight: var(--font-semibold);
  overflow-wrap: break-word;
  word-break: normal;
}

.relay-list :deep(.resource-row__subtitle),
.relay-list__node {
  display: flex;
  align-items: center;
  gap: var(--space-1) var(--space-2);
  white-space: normal;
  overflow-wrap: break-word;
  word-break: normal;
  font-size: var(--text-xs);
  color: var(--color-text-secondary);
}
.relay-list :deep(.resource-row__subtitle) { flex-wrap: wrap; }
.relay-list__node { gap: var(--space-1); min-width: 0; max-width: 100%; }
.relay-list__node > span:first-child { flex-shrink: 0; }
.relay-list__node > :not(:first-child) { min-width: 0; }
.relay-list__endpoint { grid-area: endpoint; }
.relay-list__refs { grid-area: refs; }

.relay-list__facts {
  grid-area: facts;
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-2) var(--space-4);
  min-width: 0;
  margin-top: var(--space-2);
  padding: var(--space-2-5) var(--space-3);
  background: var(--color-bg-subtle);
  border-radius: var(--radius-md);
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  overflow-wrap: break-word;
  word-break: normal;
  cursor: auto;
}
.relay-list__facts > * { min-width: 0; max-width: 100%; }

@container relays (max-width: 46rem) {
  .relay-list :deep(.resource-list__header:has(.relay-list__head)) { display: none; }
  .relay-list :deep(.resource-list__header:has(.relay-list__head) + .resource-list__rows) { --resource-list-top-radius: calc(var(--radius-xl) - 1px); }
  .relay-list :deep(.resource-row) {
    grid-template-columns: minmax(0, 1fr) auto auto;
    grid-template-areas:
      'main status actions'
      'endpoint endpoint endpoint'
      'refs refs refs'
      'facts facts facts';
    gap: 0 var(--space-2);
    align-items: start;
  }
  .relay-list :deep(.resource-row--selectable) {
    grid-template-columns: 1rem minmax(0, 1fr) auto;
    grid-template-areas:
      'check main status'
      '. endpoint endpoint'
      '. refs refs'
      '. facts facts';
  }
  .relay-list :deep(.resource-row__status) { padding-block: 3px; flex-direction: column-reverse; gap: var(--space-1); }
  .relay-list :deep(.resource-row__subtitle) { margin-top: var(--space-1); }
  .relay-list__endpoint { margin-top: var(--space-1); }
  .relay-list :deep(.resource-row__actions) { margin-top: -4px; }
}
</style>
