<template>
  <ResourceList class="relay-list" :aria-label="t('infra.relay.listAria')" data-testid="relay-list">
    <template #header>
      <label v-if="selectable" class="relay-list__select-all">
        <input
          type="checkbox"
          :checked="allSelected"
          :indeterminate.prop="indeterminate"
          :disabled="!listeners.length"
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
      :selectable="selectable"
      :selected="selectable && isSelected(row.key)"
      :select-label="t('infra.relay.selectListenerAria', { id: row.listener.id })"
      :muted="!row.listener.enabled"
      clickable
      :class="{ 'relay-list__row--open': expanded.has(row.key) }"
      data-testid="relay-row"
      @update:selected="$emit('select', row.listener)"
      @open="selectable ? $emit('select', row.listener) : $emit('edit', row.listener)"
    >
      <template #title>
        <span class="relay-list__name" :title="row.name">{{ row.name }}</span>
        <span
          v-if="row.transport"
          class="relay-list__transport"
          :data-transport="transportTone(row.transport)"
          data-testid="relay-row-transport"
        >{{ row.transport }}</span>
        <RowDetailsToggle
          :open="expanded.has(row.key)"
          :controls="`${uid}-${row.key}`"
          :name="row.name"
          @toggle="toggleDetails(row.key)"
        />
      </template>
      <template v-if="!agent" #subtitle>
        <AgentBadge :item="row.listener" plain />
      </template>

      <template #meta>
        <div class="relay-list__endpoint" data-testid="relay-row-endpoint">
          <span v-if="row.endpoint" :title="row.endpoint">{{ row.endpoint }}</span>
          <span v-else class="visually-hidden">{{ t('infra.common.none') }}</span>
          <CopyButton
            v-if="!selectable"
            :value="row.endpoint"
            :label="t('infra.relay.copyEndpointLabel')"
            :success-message="t('infra.relay.copyEndpointSuccess')"
            class="relay-list__copy"
            data-testid="relay-copy-endpoint"
          />
        </div>
        <RelayServiceLinks class="relay-list__refs" :row="row" />
        <div
          v-show="expanded.has(row.key)"
          :id="`${uid}-${row.key}`"
          class="relay-list__facts"
          data-testid="relay-row-details"
          @click.stop
        >
          <RelayFacts :row="row" />
          <ResourceTags
            v-if="!selectable && row.tags.length"
            :tags="row.tags"
            card
            @select="$emit('select-tag', $event)"
          />
        </div>
      </template>

      <template #status>
        <span :class="row.listener.enabled ? 'visually-hidden' : 'relay-list__state'">{{ row.status }}</span>
        <BaseSwitch
          v-if="!selectable"
          size="sm"
          :model-value="Boolean(row.listener.enabled)"
          :aria-label="row.toggleLabel + ' · ' + row.name"
          :disabled="pendingToggles.has(row.key)"
          data-testid="relay-row-toggle"
          @update:model-value="$emit('toggle', row.listener)"
        />
      </template>

      <template v-if="!selectable" #actions>
        <BaseActionMenu
          :items="menuItems"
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
import { computed, reactive, useId } from 'vue'
import { useI18n } from '../../i18n'
import { BaseActionMenu, BaseSwitch, ResourceList, ResourceRow } from '../base'
import AgentBadge from '../common/AgentBadge.vue'
import CopyButton from '../common/CopyButton.vue'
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
const menuItems = computed(() => relayActions(t))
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
  emit(id === 'traffic' ? 'traffic-click' : id, listener)
}

function transportTone(transport) {
  const value = String(transport || '').toLowerCase()
  if (value.includes('quic')) return 'quic'
  if (value.includes('ws')) return 'wss'
  if (value.includes('tls') || value.includes('tcp')) return 'tls'
  return 'relay'
}
</script>

<style scoped>
.relay-list {
  container: relays / inline-size;
  --cols: minmax(9rem, 1.05fr) minmax(10rem, 1.35fr) minmax(7rem, 1fr) 5.5rem 2.25rem;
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
  min-height: 3.75rem;
  padding-block: var(--space-2-5);
}

.relay-list :deep(.resource-row--selectable) {
  grid-template-columns: 1rem var(--cols);
  grid-template-areas:
    'check main endpoint refs status actions'
    '. facts facts facts facts facts';
}

.relay-list :deep(.resource-row__select) { grid-area: check; }
.relay-list :deep(.resource-row__main) { grid-area: main; }
.relay-list :deep(.resource-row__title-line) { flex-wrap: nowrap; gap: var(--space-1); }
.relay-list :deep(.resource-row__meta) { display: contents; }
.relay-list :deep(.resource-row__actions) { grid-area: actions; }
.relay-list :deep(.resource-row__status) {
  grid-area: status;
  flex-direction: row-reverse;
  justify-content: flex-end;
  gap: var(--space-2);
}

.relay-list__state { color: var(--color-text-tertiary); font-size: var(--text-xs); }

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
  overflow-wrap: anywhere;
}

.relay-list__transport {
  display: inline-flex;
  align-items: center;
  height: 1.25rem;
  padding: 0 0.5rem;
  border: 1px solid var(--color-proto-relay-border);
  border-radius: var(--radius-sm);
  background: var(--color-proto-relay-bg);
  color: var(--color-proto-relay-text);
  font-family: var(--font-mono);
  font-size: 0.6875rem;
  font-weight: var(--font-semibold);
  letter-spacing: 0.01em;
  white-space: nowrap;
  flex-shrink: 0;
}

.relay-list__transport[data-transport='quic'] {
  background: var(--color-proto-quic-bg);
  border-color: var(--color-proto-quic-border);
  color: var(--color-proto-quic-text);
}

.relay-list__transport[data-transport='tls'] {
  background: var(--color-proto-sni-bg);
  border-color: var(--color-proto-sni-border);
  color: var(--color-proto-sni-text);
}

.relay-list__transport[data-transport='wss'] {
  background: var(--color-proto-proxy-bg);
  border-color: var(--color-proto-proxy-border);
  color: var(--color-proto-proxy-text);
}

.relay-list__endpoint {
  grid-area: endpoint;
  display: flex;
  align-items: center;
  gap: var(--space-1);
  min-width: 0;
  color: var(--color-text-primary);
  font-family: var(--font-mono);
  font-size: var(--text-xs);
  font-variant-numeric: tabular-nums;
  line-height: 1.6;
  overflow-wrap: anywhere;
}

.relay-list__refs { grid-area: refs; }

.relay-list__facts {
  grid-area: facts;
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-1) var(--space-4);
  min-width: 0;
  padding-top: var(--space-2);
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
  overflow-wrap: anywhere;
  cursor: auto;
}

@media (hover: hover) {
  .relay-list :deep(.resource-row:not(:hover, :focus-within) .relay-list__copy) { opacity: 0; }
}

/* Without hover the copy button comes with the opened details, not on every row. */
@media (hover: none) {
  .relay-list :deep(.resource-row:not(.relay-list__row--open) .relay-list__copy) { display: none; }
}

@container relays (max-width: 44rem) {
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
  .relay-list :deep(.resource-row__status) { padding-block: 3px; }
  .relay-list :deep(.resource-row__actions) { margin-top: -4px; }
}
</style>
