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

    <div v-if="!agent || !listener.enabled || selectable" class="relay-card__sub">
      <AgentBadge v-if="!agent" :item="listener" plain />
      <span v-if="!listener.enabled || selectable">{{ row.status }}</span>
    </div>

    <div class="relay-card__endpoint">
      <code>{{ row.endpoint || '—' }}</code>
      <CopyButton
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
        <span>{{ row.transport }}</span>
        <span class="i-ph-caret-down" aria-hidden="true"></span>
      </summary>
      <div class="relay-card__details">
        <span>#{{ listener.id }} · {{ row.trust }}</span>
        <RouterLink
          v-if="listener.certificate_id"
          :to="{ path: '/certs', query: { search: '#id=' + listener.certificate_id } }"
          @click.stop
        >{{ row.certificate }}</RouterLink>
        <span v-else>{{ row.certificate }}</span>
        <span v-if="row.options">{{ row.options }}</span>
      </div>
      <ResourceTags v-if="row.tags.length && !selectable" :tags="row.tags" card @select="$emit('select-tag', $event)" />
    </details>
  </BaseListCard>
</template>

<script setup>
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import { useI18n } from '../../i18n'
import BaseListCard from '../base/BaseListCard.vue'
import BaseActionMenu from '../base/BaseActionMenu.vue'
import BaseSwitch from '../base/BaseSwitch.vue'
import AgentBadge from '../common/AgentBadge.vue'
import CopyButton from '../common/CopyButton.vue'
import ResourceTags from '../common/ResourceTags.vue'
import TrafficBar from '../traffic/TrafficBar.vue'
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
.relay-card__more {
  min-width: 0;
  padding-top: var(--space-2);
  border-top: 1px solid var(--color-border-subtle);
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
.relay-card__details a { color: var(--color-primary); text-decoration: none; }
.relay-card__details a:hover { text-decoration: underline; }
.relay-card__endpoint {
  flex-wrap: nowrap;
  min-height: 1.75rem;
  gap: var(--space-1);
  color: var(--color-text-primary);
}
.relay-card__endpoint code { font: var(--text-sm)/1.5 var(--font-mono); overflow-wrap: anywhere; }
</style>
