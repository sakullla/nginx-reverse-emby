<template>
  <span class="route-nodes" :class="{ 'route-nodes--card': card }">
    <button
      v-if="entryId"
      class="route-nodes__name"
      type="button"
      :title="entryAction"
      :aria-label="entryAction"
      :data-testid="card ? 'service-card-node-filter' : 'service-row-node-filter'"
      @click="$emit('select-node', entryId)"
    >{{ entryName }}</button>
    <span v-else>—</span>
    <!-- Without a second node the line leads to the Relay badge that follows. -->
    <template v-if="relayHop">
      <ServiceRouteLine :hop="relayHop" />
      <button
        v-if="targetId && targetId !== entryId"
        class="route-nodes__name"
        type="button"
        :title="targetAction"
        :aria-label="targetAction"
        :data-testid="card ? 'service-card-via-filter' : 'service-row-via-filter'"
        @click="$emit('select-via', targetId)"
      >{{ targetName }}</button>
    </template>
  </span>
</template>

<script setup>
import { computed } from 'vue'
import { useI18n } from '../../../i18n'
import ServiceRouteLine from './ServiceRouteLine.vue'
import { serviceNodeName } from './servicePresenter.js'

const props = defineProps({
  service: { type: Object, required: true },
  agents: { type: Array, default: () => [] },
  // serviceRouteHops(service); a direct route has no relay hop. A Relay route
  // may have no second node, but its state always shows.
  hops: { type: Array, required: true },
  card: { type: Boolean, default: false }
})
defineEmits(['select-node', 'select-via'])
const { t } = useI18n()
const entryId = computed(() => props.service.entry_agent_id)
const targetId = computed(() => props.service.service_agent_id)
const relayHop = computed(() => props.hops.find((hop) => hop.id === 'relay'))
const entryName = computed(() => serviceNodeName(props.service, entryId.value, props.agents))
const targetName = computed(() => serviceNodeName(props.service, targetId.value, props.agents))
const entryAction = computed(() => t('serviceCenter.filters.filterByNode', { node: entryName.value }))
const targetAction = computed(() => t('serviceCenter.filters.filterViaNode', { node: targetName.value }))
</script>

<style scoped>
.route-nodes {
  display: inline-flex;
  align-items: center;
  min-width: 0;
  max-width: 100%;
  gap: var(--space-1);
  font-family: var(--font-sans);
}
.route-nodes__name {
  min-width: 0;
  padding: 0;
  border: 0;
  background: none;
  border-radius: var(--radius-xs);
  font: inherit;
  text-align: inherit;
  line-height: 1.35;
  cursor: pointer;
  color: inherit;
  overflow-wrap: break-word;
  word-break: normal;
}
.route-nodes__name:is(:hover, :focus-visible) {
  color: var(--color-primary);
  text-decoration: underline;
  text-underline-offset: 3px;
}

.route-nodes--card .route-nodes__name {
  color: var(--color-primary);
  min-height: 1.5rem;
}

@container svc-list (width > 38rem) {
  .route-nodes__name {
    overflow: hidden;
    white-space: nowrap;
    text-overflow: ellipsis;
    min-height: 1.5rem;
  }
}

@container svc-list (max-width: 38rem) {
  .route-nodes__name { min-height: 2rem; color: var(--color-primary); }
}

@media (pointer: coarse) {
  .route-nodes__name { min-height: 2rem; }
}
</style>
