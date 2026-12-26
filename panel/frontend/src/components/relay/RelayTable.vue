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
        <span>{{ t('infra.relay.colTransport') }}</span>
        <span>{{ t('infra.relay.colServices') }}</span>
        <span>{{ t('infra.relay.colStatus') }}</span>
        <span>{{ t('infra.relay.colActions') }}</span>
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
      data-testid="relay-row"
      @update:selected="$emit('select', row.listener)"
      @open="selectable ? $emit('select', row.listener) : $emit('edit', row.listener)"
    >
      <template #title>
        <span class="relay-list__name" :title="row.name">{{ row.name }}</span>
      </template>
      <template v-if="!agent" #subtitle>
        <AgentBadge :item="row.listener" plain />
      </template>

      <template #meta>
        <div class="relay-list__endpoint" data-testid="relay-row-endpoint">
          <span :title="row.endpoint">{{ row.endpoint || '—' }}</span>
          <CopyButton
            v-if="!selectable"
            :value="row.endpoint"
            :label="t('infra.relay.copyEndpointLabel')"
            :success-message="t('infra.relay.copyEndpointSuccess')"
            class="relay-list__copy"
            data-testid="relay-copy-endpoint"
          />
        </div>
        <details class="relay-list__transport" @click.stop>
          <summary :title="t('infra.certs.details')">
            {{ row.transport }}
            <span class="i-ph-caret-down" aria-hidden="true"></span>
          </summary>
          <div class="relay-list__facts">
            <span>#{{ row.listener.id }} · {{ row.trust }}</span>
            <RouterLink
              v-if="row.listener.certificate_id"
              :to="{ path: '/certs', query: { search: '#id=' + row.listener.certificate_id } }"
            >{{ row.certificate }}</RouterLink>
            <span v-else>{{ row.certificate }}</span>
            <span v-if="row.options">{{ row.options }}</span>
            <ResourceTags
              v-if="!selectable && row.tags.length"
              :tags="row.tags"
              card
              @select="$emit('select-tag', $event)"
            />
          </div>
        </details>
        <RelayServiceLinks class="relay-list__refs" :row="row" />
      </template>

      <template #status>
        <span class="relay-list__state">{{ row.status }}</span>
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
          class="relay-list__menu"
          :items="menuItems"
          :label="t('common.moreActions') + ' · ' + row.name"
          data-testid="relay-row-menu"
          @select="onAction(row.listener, $event.id)"
        />
        <BaseIconButton
          v-for="item in menuItems"
          :key="item.id"
          class="relay-list__action"
          :title="item.label"
          :tone="item.tone"
          :data-testid="'relay-row-' + item.id"
          @click="onAction(row.listener, item.id)"
        >
          <span :class="icons[item.id]" aria-hidden="true"></span>
        </BaseIconButton>
      </template>
    </ResourceRow>

    <li v-if="!listeners.length" class="relay-list__empty">{{ t('infra.common.noData') }}</li>
  </ResourceList>
</template>

<script setup>
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import { useI18n } from '../../i18n'
import { BaseActionMenu, BaseIconButton, BaseSwitch, ResourceList, ResourceRow } from '../base'
import AgentBadge from '../common/AgentBadge.vue'
import CopyButton from '../common/CopyButton.vue'
import ResourceTags from '../common/ResourceTags.vue'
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
const icons = { traffic: 'i-ph-chart-line-up', edit: 'i-ph-pencil-simple', delete: 'i-ph-trash' }
const menuItems = computed(() => relayActions(t))
const rows = computed(() => props.listeners.map(listener =>
  presentListener(listener, t, props.serviceLinksByListener[listener.id])
))

function isSelected(key) {
  if (props.selectedKeys instanceof Set) return props.selectedKeys.has(key)
  return Array.isArray(props.selectedKeys) && props.selectedKeys.includes(key)
}

function onAction(listener, id) {
  emit(id === 'traffic' ? 'traffic-click' : id, listener)
}
</script>

<style scoped>
.relay-list {
  container: relays / inline-size;
  --cols: minmax(0, 1fr) minmax(0, 1.6fr) minmax(6rem, .68fr) minmax(7rem, 1fr) 6.25rem 6.5rem;
}

.relay-list__head,
.relay-list :deep(.resource-row) {
  display: grid;
  grid-template-columns: var(--cols);
  gap: var(--space-3);
  align-items: center;
}

.relay-list__head { width: 100%; }
.relay-list__head > :last-child { text-align: end; }

.relay-list :deep(.resource-row) {
  grid-template-areas: 'main endpoint transport refs status actions';
  min-height: 4.5rem;
  padding-block: var(--space-3);
}

.relay-list :deep(.resource-row--selectable) {
  grid-template-columns: 1rem minmax(0, 1fr) minmax(0, 1.6fr) minmax(6rem, .68fr) minmax(6rem, 1fr) 5rem;
  grid-template-areas: 'check main endpoint transport refs status';
}

.relay-list :deep(.resource-row__select) { grid-area: check; }
.relay-list :deep(.resource-row__main) { grid-area: main; }
.relay-list :deep(.resource-row__meta) { display: contents; }
.relay-list :deep(.resource-row__actions) { grid-area: actions; }
.relay-list :deep(.resource-row__status) {
  grid-area: status;
  justify-content: flex-start;
  gap: var(--space-2);
}
.relay-list__state { font-size: var(--text-xs); color: var(--color-text-secondary); }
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
  font-weight: var(--font-semibold);
  font-size: var(--text-base);
  color: var(--color-text-primary);
  overflow-wrap: anywhere;
}

.relay-list__endpoint {
  grid-area: endpoint;
  display: flex;
  align-items: center;
  gap: var(--space-1);
  min-width: 0;
  font-family: var(--font-mono);
  font-size: var(--text-xs);
  line-height: 1.6;
  overflow-wrap: anywhere;
  font-variant-numeric: tabular-nums;
  color: var(--color-text-secondary);
}

.relay-list__transport {
  grid-area: transport;
  min-width: 0;
  cursor: auto;
  font-size: var(--text-sm);
  color: var(--color-text-secondary);
}

.relay-list__transport summary {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1);
  min-height: 2rem;
  list-style: none;
  cursor: pointer;
  white-space: nowrap;
}

.relay-list__transport summary:hover { color: var(--color-primary); }
.relay-list__transport summary::-webkit-details-marker { display: none; }
.relay-list__transport .i-ph-caret-down { font-size: var(--text-xs); color: var(--color-text-muted); }
.relay-list__transport[open] .i-ph-caret-down { transform: rotate(180deg); }
.relay-list__facts {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: var(--space-1);
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
  overflow-wrap: anywhere;
}

.relay-list__facts a { color: var(--color-primary); text-decoration: none; }
.relay-list__facts a:hover { text-decoration: underline; }
.relay-list__refs { grid-area: refs; }
.relay-list .relay-list__menu { display: none; }

@media (hover: hover) {
  .relay-list :deep(.resource-row:not(:hover, :focus-within) .relay-list__copy) { opacity: 0; }
}

@container relays (max-width: 60rem) {
  .relay-list__head,
  .relay-list :deep(.resource-row) {
    --cols: minmax(0, 1fr) minmax(0, 1.65fr) 5.5rem minmax(6rem, 1fr) 3rem 2.25rem;
  }
  .relay-list .relay-list__menu { display: inline-flex; }
  .relay-list .relay-list__action,
  .relay-list :deep(.resource-row:not(.resource-row--selectable) .relay-list__state) { display: none; }
  .relay-list__head > :last-child { visibility: hidden; }
}

@container relays (max-width: 44rem) {
  .relay-list :deep(.resource-list__header:has(.relay-list__head)) { display: none; }
  .relay-list :deep(.resource-row) {
    grid-template-columns: minmax(0, 1fr) auto auto;
    grid-template-areas:
      'main status actions'
      'endpoint endpoint endpoint'
      'transport refs refs';
    gap: 2px var(--space-2);
    align-items: start;
  }
  .relay-list :deep(.resource-row--selectable) {
    grid-template-columns: 1rem minmax(0, 1fr) auto;
    grid-template-areas:
      'check main status'
      'check endpoint endpoint'
      'check transport refs';
  }
  .relay-list :deep(.resource-row__status) { justify-content: flex-end; padding-block: 3px; }
  .relay-list :deep(.resource-row__actions) { margin-top: -6px; }
  .relay-list :deep(.resource-row__subtitle) { display: flex; overflow: visible; }
  .relay-list__transport { font-size: var(--text-xs); }
  .relay-list__refs {
    justify-self: end;
    align-items: flex-end;
    max-width: min(49cqw, 16rem);
    padding-block: var(--space-1);
  }
}
</style>
