<template>
  <div class="relay-services" data-testid="relay-service-refs">
    <RouterLink
      v-if="row.owner"
      :to="`/services/${row.owner.id}`"
      class="relay-services__owner"
      :title="t('infra.relay.managedByTitle', { name: ownerName })"
      :data-testid="card ? 'relay-managed-badge' : 'relay-table-managed-badge'"
      @click.stop
    >{{ t('infra.relay.managedByBadge', { name: ownerName }) }}</RouterLink>
    <ServiceRefLinks
      v-if="row.services.length"
      :services="row.services"
      :max-visible="card ? 3 : 2"
      compact
    />
    <LazyServiceRefs v-else-if="!row.owner" :relay-listener-id="row.listener.id" :label="t('infra.relay.colServices')" :max-visible="2" compact />
  </div>
</template>

<script setup>
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import { useI18n } from '../../i18n'
import ServiceRefLinks from '../certs/ServiceRefLinks.vue'
import LazyServiceRefs from '../certs/LazyServiceRefs.vue'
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
  flex-direction: column;
  align-items: flex-start;
  gap: var(--space-1);
  min-width: 0;
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  overflow-wrap: anywhere;
}

.relay-services__owner {
  color: var(--color-primary);
  text-decoration: none;
  max-width: 100%;
}

.relay-services__owner:hover { text-decoration: underline; }
</style>
