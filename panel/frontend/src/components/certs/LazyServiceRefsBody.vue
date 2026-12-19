<template>
  <div class="lazy-service-refs__body" role="status" aria-live="polite">
    <span v-if="isLoading" class="lazy-service-refs__muted">{{ t('infra.common.referencesLoading') }}</span>
    <span v-else-if="isError" class="lazy-service-refs__error">
      {{ t('infra.common.referencesError') }}
      <button type="button" class="lazy-service-refs__retry" @click="refetch()">{{ t('infra.common.retry') }}</button>
    </span>
    <template v-else>
      <ServiceRefLinks
        :services="services"
        :max-visible="maxVisible"
        :empty-text="t('infra.common.referencesEmpty')"
        compact
      />
      <span v-if="hiddenCount > 0" class="lazy-service-refs__muted">{{ t('infra.common.referencesMore', { count: hiddenCount }) }}</span>
    </template>
  </div>
</template>

<script setup>
// One filtered GET /services page for LazyServiceRefs; mounted only while
// the references are shown, so lists render without any service request.
import { computed } from 'vue'
import ServiceRefLinks from './ServiceRefLinks.vue'
import { useServices } from '../../hooks/useServices'
import { normalizeServiceReference } from '../../api/serviceReferences.js'
import { useI18n } from '../../i18n'

const PAGE_SIZE = 20

const props = defineProps({
  relayListenerId: { type: [Number, String], default: null },
  egressProfileId: { type: [Number, String], default: null },
  maxVisible: { type: Number, default: 3 }
})

const { t } = useI18n()

const query = useServices({
  relayListenerId: computed(() => props.relayListenerId),
  egressProfileId: computed(() => props.egressProfileId),
  pageSize: PAGE_SIZE,
  sort: 'name'
})

const isLoading = computed(() => Boolean(query.isLoading.value))
const isError = computed(() => Boolean(query.isError.value))
const refetch = () => query.refetch()
const services = computed(() => (query.data.value?.items || []).map(normalizeServiceReference).filter(Boolean))
const hiddenCount = computed(() => Math.max(0, (Number(query.data.value?.total) || 0) - services.value.length))
</script>

<style scoped>
.lazy-service-refs__body {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-1) var(--space-2);
  min-width: 0;
}

.lazy-service-refs__muted {
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
}

.lazy-service-refs__error {
  display: inline-flex;
  gap: var(--space-2);
  color: var(--color-danger);
  font-size: var(--text-xs);
}

.lazy-service-refs__retry {
  padding: 0;
  border: 0;
  background: none;
  color: var(--color-primary);
  font-size: var(--text-xs);
  cursor: pointer;
}

.lazy-service-refs__retry:focus-visible {
  outline: 2px solid var(--color-primary);
  outline-offset: 2px;
  border-radius: var(--radius-sm);
}
</style>
