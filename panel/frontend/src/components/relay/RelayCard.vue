<template>
  <BaseListCard
    class="relay-card"
    :clickable="canWrite && !row.managed"
    :status="enabledStatusTone(!!listener.enabled)"
    :disabled="!listener.enabled"
    :class="{ 'relay-card--selected': selectable && selected }"
    @click="!row.managed && $emit(selectable ? 'select' : 'edit', listener)"
  >
    <template #header-left>
      <input
        v-if="selectable"
        type="checkbox"
        class="relay-card__select"
        :checked="selected"
        :disabled="row.managed"
        :aria-label="t('infra.relay.selectListenerAria', { id: listener.id })"
        @change="$emit('select', listener)"
      >
      <strong class="relay-card__name">{{ row.name }}</strong>
    </template>
    <template v-if="!selectable" #header-right>
      <BaseSwitch
        v-if="canWrite && !row.managed"
        size="sm"
        :model-value="Boolean(listener.enabled)"
        :disabled="busy"
        :aria-label="row.toggleLabel + ' · ' + row.name"
        :title="row.status"
        @update:model-value="$emit('toggle', listener)"
      />
      <BaseActionMenu
        :items="menuItems"
        :label="t('common.moreActions') + ' · ' + row.name"
        @select="item => $emit(item.id === 'traffic' ? 'traffic-click' : item.id, listener)"
      />
    </template>

    <div class="relay-card__sub">
      <span>#{{ listener.id }}</span>
      <RelayTransport :transport="row.transport" data-testid="relay-card-transport" />
      <AgentBadge v-if="!agent" :item="listener" plain />
      <span>{{ row.status }}</span>
    </div>
    <RelayEndpoint :row="row" :selectable="selectable" card />

    <RelayServiceLinks :row="row" card />

    <TrafficBar
      v-if="traffic && !selectable"
      :accounted="normalizedTraffic.accounted_bytes"
      :rx="normalizedTraffic.rx_bytes"
      :tx="normalizedTraffic.tx_bytes"
      :node-total="agentNodeTotal"
      @click="$emit('traffic-click', listener)"
    />

    <details class="relay-card__more" @click.stop>
      <summary>
        <span>{{ t('infra.certs.details') }}</span>
        <span class="i-ph-caret-down" aria-hidden="true"></span>
      </summary>
      <div class="relay-card__details">
        <RelayFacts :row="row" :selectable="selectable" />
      </div>
      <ResourceTags v-if="row.tags.length && !selectable" :tags="row.tags" card @select="$emit('select-tag', $event)" />
    </details>
  </BaseListCard>
</template>

<script setup>
import { useResourceAccess } from '../../context/resourceAccess.js'
import { computed } from 'vue'
import { useI18n } from '../../i18n'
import BaseListCard from '../base/BaseListCard.vue'
import BaseActionMenu from '../base/BaseActionMenu.vue'
import BaseSwitch from '../base/BaseSwitch.vue'
import AgentBadge from '../common/AgentBadge.vue'
import RelayEndpoint from './RelayEndpoint.vue'
import RelayTransport from './RelayTransport.vue'
import ResourceTags from '../common/ResourceTags.vue'
import TrafficBar from '../traffic/TrafficBar.vue'
import RelayFacts from './RelayFacts.vue'
import RelayServiceLinks from './RelayServiceLinks.vue'
import { normalizeTrafficSummaryBucket } from '../../utils/trafficStats'
import { enabledStatusTone } from '../../utils/resourceCardStatus'
import { presentListener, relayActions } from './relayPresentation'

const props = defineProps({
  listener: { type: Object, required: true },
  agent: { type: Object, default: null },
  traffic: { type: Object, default: null },
  agentNodeTotal: { type: Number, default: 0 },
  managedBy: { type: Object, default: null },
  referencedBy: { type: Array, default: null },
  selectable: { type: Boolean, default: false },
  selected: { type: Boolean, default: false },
  busy: { type: Boolean, default: false }
})
defineEmits(['edit', 'delete', 'toggle', 'traffic-click', 'select', 'select-tag'])
const { t } = useI18n()
const { canWrite } = useResourceAccess()
const row = computed(() => presentListener(props.listener, t, props))
const menuItems = computed(() => relayActions(t, row.value.managed || !canWrite.value))
const normalizedTraffic = computed(() => normalizeTrafficSummaryBucket(props.traffic))
</script>

<style scoped>
.relay-card { min-width: 0; }
.relay-card__more summary:focus-visible { outline: none; border-radius: var(--radius-sm); box-shadow: var(--shadow-focus); }
.relay-card--selected { box-shadow: 0 0 0 2px var(--color-primary); }
.relay-card__select {
  width: 1rem;
  height: 1rem;
  margin: 0;
  accent-color: var(--color-primary);
  cursor: pointer;
}

.relay-card__name {
  min-width: 0;
  font-size: var(--text-base);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
  letter-spacing: -0.01em;
  overflow-wrap: break-word;
  word-break: normal;
}

.relay-card__sub,
.relay-card__details {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  min-width: 0;
  gap: var(--space-1) var(--space-2);
  font-size: var(--text-xs);
  color: var(--color-text-secondary);
  line-height: 1.5;
}

.relay-card__sub {
  margin-top: calc(-1 * var(--space-1));
  overflow-wrap: break-word;
  word-break: normal;
}
.relay-card__sub > * { min-width: 0; max-width: 100%; }
.relay-card__more { min-width: 0; border-top: 1px solid var(--color-border-subtle); padding-top: var(--space-1); }

.relay-card__more summary {
  display: flex;
  align-items: center;
  min-height: 2rem;
  justify-content: space-between;
  gap: var(--space-1);
  list-style: none;
  cursor: pointer;
  font-size: var(--text-xs);
  color: var(--color-text-secondary);
}
.relay-card__more summary::-webkit-details-marker { display: none; }
.relay-card__more summary:hover { color: var(--color-primary); }
.relay-card__more[open] .i-ph-caret-down { transform: rotate(180deg); }
.relay-card__more .relay-card__details {
  margin-top: var(--space-2);
  color: var(--color-text-secondary);
}
</style>
