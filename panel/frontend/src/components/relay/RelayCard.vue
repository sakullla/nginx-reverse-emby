<template>
  <BaseListCard
    class="relay-card"
    :status="enabledStatusTone(!!listener.enabled)"
    :disabled="!listener.enabled"
    :class="{ 'relay-card--selected': selectable && selected }"
    @click="selectable ? $emit('select', listener) : $emit('edit', listener)"
  >
    <template #header-left>
      <input
        v-if="selectable"
        type="checkbox"
        class="relay-card__select"
        :checked="selected"
        :aria-label="t('infra.relay.selectListenerAria', { id: listener.id })"
        @change="$emit('select', listener)"
      >
      <strong class="relay-card__name">{{ row.name }}</strong>
      <span
        v-if="row.transport"
        class="relay-card__transport"
        :data-transport="transportTone(row.transport)"
        data-testid="relay-card-transport"
      >{{ row.transport }}</span>
    </template>
    <template v-if="!selectable" #header-right>
      <BaseSwitch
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

    <div v-if="!agent || !listener.enabled" class="relay-card__sub">
      <AgentBadge v-if="!agent" :item="listener" plain />
      <span v-if="!listener.enabled">{{ row.status }}</span>
    </div>

    <div v-if="row.endpoint" class="relay-card__endpoint">
      <code>{{ row.endpoint }}</code>
      <CopyButton
        class="relay-card__copy"
        v-if="!selectable"
        :value="row.endpoint"
        :label="t('infra.relay.copyEndpointLabel')"
        :success-message="t('infra.relay.copyEndpointSuccess')"
        data-testid="relay-copy-endpoint"
      />
    </div>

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
        <RelayFacts :row="row" />
      </div>
      <ResourceTags v-if="row.tags.length && !selectable" :tags="row.tags" card @select="$emit('select-tag', $event)" />
    </details>
  </BaseListCard>
</template>

<script setup>
import { computed } from 'vue'
import { useI18n } from '../../i18n'
import BaseListCard from '../base/BaseListCard.vue'
import BaseActionMenu from '../base/BaseActionMenu.vue'
import BaseSwitch from '../base/BaseSwitch.vue'
import AgentBadge from '../common/AgentBadge.vue'
import CopyButton from '../common/CopyButton.vue'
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
const row = computed(() => presentListener(props.listener, t, props))
const menuItems = computed(() => relayActions(t))
const normalizedTraffic = computed(() => normalizeTrafficSummaryBucket(props.traffic))

function transportTone(transport) {
  const value = String(transport || '').toLowerCase()
  if (value.includes('quic')) return 'quic'
  if (value.includes('ws')) return 'wss'
  if (value.includes('tls') || value.includes('tcp')) return 'tls'
  return 'relay'
}
</script>

<style scoped>
.relay-card { min-width: 0; }
.relay-card--selected { box-shadow: 0 0 0 2px var(--color-primary); }
.relay-card__select {
  width: 1rem;
  height: 1rem;
  margin: 0;
  accent-color: var(--color-primary);
  cursor: pointer;
}

.relay-card__name {
  font-size: var(--text-base);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
  letter-spacing: -0.01em;
  overflow-wrap: anywhere;
}

.relay-card__transport {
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

.relay-card__transport[data-transport='quic'] {
  background: var(--color-proto-quic-bg);
  border-color: var(--color-proto-quic-border);
  color: var(--color-proto-quic-text);
}

.relay-card__transport[data-transport='tls'] {
  background: var(--color-proto-sni-bg);
  border-color: var(--color-proto-sni-border);
  color: var(--color-proto-sni-text);
}

.relay-card__transport[data-transport='wss'] {
  background: var(--color-proto-proxy-bg);
  border-color: var(--color-proto-proxy-border);
  color: var(--color-proto-proxy-text);
}

.relay-card__sub,
.relay-card__details,
.relay-card__endpoint {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-1) var(--space-2);
  font-size: var(--text-xs);
  color: var(--color-text-secondary);
  line-height: 1.5;
}

.relay-card__sub { margin-top: calc(-1 * var(--space-1-5)); color: var(--color-text-muted); }
.relay-card__more { min-width: 0; }

@media (hover: hover) {
  .relay-card:not(:hover, :focus-within) :deep(.relay-card__copy) { opacity: 0; }
}

.relay-card__more summary {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1);
  list-style: none;
  cursor: pointer;
  font-size: var(--text-xs);
  color: var(--color-text-muted);
}
.relay-card__more summary::-webkit-details-marker { display: none; }
.relay-card__more summary:hover { color: var(--color-primary); }
.relay-card__more[open] .i-ph-caret-down { transform: rotate(180deg); }
.relay-card__more .relay-card__details {
  margin-top: var(--space-2);
  color: var(--color-text-muted);
}
.relay-card__endpoint {
  flex-wrap: nowrap;
  min-height: 2rem;
  padding: var(--space-1) var(--space-2-5);
  border-radius: var(--radius-md);
  border: 1px solid var(--color-border-subtle);
  background: var(--color-bg-subtle);
  gap: var(--space-1);
  color: var(--color-text-primary);
}
.relay-card__endpoint code { font: var(--text-xs)/1.5 var(--font-mono); overflow-wrap: anywhere; }
</style>
