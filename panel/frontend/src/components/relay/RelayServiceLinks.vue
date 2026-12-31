<template>
  <div class="relay-services" data-testid="relay-service-refs">
    <span v-if="row.managed && !row.owner" class="relay-services__manual" data-testid="relay-owner-restricted">{{ t('infra.impact.hiddenOwner') }}</span>
    <span v-else-if="!row.owner" class="relay-services__manual">{{ t('infra.relay.filterOwnershipManual') }}</span>
    <RouterLink
      v-if="row.owner"
      :to="`/services/${row.owner.id}`"
      class="relay-services__owner"
      :title="t('infra.relay.managedByTitle', { name: ownerName })"
      :data-testid="card ? 'relay-managed-badge' : 'relay-table-managed-badge'"
      @click.stop
    >
      <span class="i-ph-stack" aria-hidden="true"></span>
      {{ t('infra.relay.managedByBadge', { name: ownerName }) }}
    </RouterLink>
    <ServiceRefLinks
      v-if="row.services.length"
      :services="row.services"
      :max-visible="card ? 3 : 2"
      compact
    />
    <LazyServiceRefs :relay-listener-id="row.listener.id" :count="serviceImpactCount(row.listener)" :max-visible="3" compact />
  </div>
</template>

<script setup>
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import { useI18n } from '../../i18n'
import ServiceRefLinks from '../certs/ServiceRefLinks.vue'
import LazyServiceRefs from '../certs/LazyServiceRefs.vue'
import { serviceImpactCount } from '../../utils/agentHelpers.js'
import { formatServiceDisplayName } from './serviceReferences'

const props = defineProps({
  row: { type: Object, required: true },
  card: { type: Boolean, default: false }
})
const { t } = useI18n()
const ownerName = computed(() => formatServiceDisplayName(props.row.owner, t))
</script>

<style scoped>
.relay-services {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-1) var(--space-2);
  min-width: 0;
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  overflow-wrap: break-word;
  word-break: normal;
}

.relay-services__manual {
  font-size: var(--text-xs);
  color: var(--color-text-secondary);
}
.relay-services__owner > span { vertical-align: -0.15em; font-size: 1rem; }
.relay-services__owner {
  min-width: 0;
  color: var(--color-primary);
  text-decoration: none;
  max-width: 100%;
}

.relay-services__owner:hover { text-decoration: underline; }
</style>
