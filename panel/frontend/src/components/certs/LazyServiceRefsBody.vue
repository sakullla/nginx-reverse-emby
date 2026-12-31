<template>
  <div class="lazy-service-refs__body" :aria-busy="isLoading" aria-live="polite" @click.stop>
    <span v-if="isLoading" class="lazy-service-refs__muted">{{ t('infra.common.referencesLoading') }}</span>
    <span v-else-if="isError" class="lazy-service-refs__error">
      {{ t('infra.common.referencesError') }}
      <button type="button" class="lazy-service-refs__retry" @click="refetch()">{{ t('infra.common.retry') }}</button>
    </span>
    <template v-else>
      <span class="lazy-service-refs__muted">{{ total ? t('infra.impact.count', { count: total }) : t('infra.impact.empty') }}</span>
      <ServiceRefLinks
        v-if="services.length"
        :key="page"
        :services="services"
        :max-visible="maxVisible"
        compact
      />
      <div v-if="pages > 1" class="lazy-service-refs__pages">
        <button type="button" :disabled="page <= 1" data-testid="service-refs-prev" @click="page--">{{ t('infra.impact.previous') }}</button>
        <span>{{ t('infra.impact.range', { page, pages }) }}</span>
        <button type="button" :disabled="page >= pages" data-testid="service-refs-next" @click="page++">{{ t('infra.impact.next') }}</button>
      </div>
    </template>
  </div>
</template>

<script setup>
// One filtered GET /services page for LazyServiceRefs; mounted only while
// the references are shown, so lists render without any service request.
import { computed, ref, watch } from 'vue'
import { useQuery } from '@tanstack/vue-query'
import ServiceRefLinks from './ServiceRefLinks.vue'
import { fetchServicesPage } from '../../api'
import { normalizeServiceReference } from '../../api/serviceReferences.js'
import { relayHopLabel } from '../relay/serviceReferences.js'
import { useI18n } from '../../i18n'

const PAGE_SIZE = 20
const props = defineProps({
  relayListenerId: { type: [Number, String], default: null },
  relayListenerIds: { type: Array, default: () => [] },
  egressProfileId: { type: [Number, String], default: null },
  maxVisible: { type: Number, default: 3 }
})
const emit = defineEmits(['resolved'])
const { t } = useI18n()
const page = ref(1)
const scope = computed(() => {
  if (props.relayListenerIds.length) {
    if (props.relayListenerId || props.egressProfileId || props.relayListenerIds.some(id => !Number.isSafeInteger(Number(id)) || Number(id) < 1)) return null
    return { relayListenerIds: props.relayListenerIds.map(String) }
  }
  if (props.relayListenerId && props.egressProfileId) return null
  const id = Number(props.relayListenerId ?? props.egressProfileId)
  if (!Number.isSafeInteger(id) || id < 1) return null
  return props.relayListenerId ? { relayListenerId: String(id) } : { egressProfileId: String(id) }
})
watch(scope, () => { page.value = 1 }, { flush: 'sync' })

// A page belongs to exactly one resource. Never expose a global page for
// a malformed ID or reuse the previous resource while changing the filter.
const query = useQuery({
  queryKey: computed(() => ['services', 'references', scope.value, page.value]),
  enabled: computed(() => !!scope.value),
  queryFn: async ({ queryKey: [, , params, current] }) => {
    if (!params) throw new Error('Missing resource ID')
    const response = await fetchServicesPage({ ...params, page: current, pageSize: PAGE_SIZE, sort: 'name' }, { requireComplete: true })
    if (!Array.isArray(response?.items) || !Number.isSafeInteger(response.total) || response.total < response.items.length ||
      response.items.some(service => !normalizeServiceReference(service)) ||
      (current === 1 && response.total > 0 && !response.items.length)) throw new Error('Incomplete reference list')
    return response
  },
  refetchOnMount: 'always',
  retry: false
})
const isLoading = computed(() => !!scope.value && (
  query.isPending.value || query.isPlaceholderData.value ||
  (query.isFetching.value && query.data.value?.total === 0)
))
const isError = computed(() => !scope.value || query.isError.value)
const refetch = () => scope.value && query.refetch()
const total = computed(() => query.data.value?.total)
const pages = computed(() => Math.max(1, Math.ceil(total.value / PAGE_SIZE)))
watch([pages, total, isError, query.isFetching], ([last, count, failed, busy]) => {
  if (page.value > last) page.value = last
  emit('resolved', failed || busy || !Number.isSafeInteger(count) ? null : count)
}, { immediate: true })
const services = computed(() => (query.data.value?.items || []).map(service => ({
  ...normalizeServiceReference(service),
  hop: props.relayListenerId ? relayHopLabel(service, props.relayListenerId, t) : ''
})))
</script>

<style scoped>
.lazy-service-refs__body {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-1) var(--space-2);
  min-width: 0;
}

.lazy-service-refs__pages {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-2);
  align-items: center;
  font-size: var(--text-xs);
  font-variant-numeric: tabular-nums;
}
.lazy-service-refs__pages button {
  background: transparent;
  color: var(--color-primary);
  border: 0;
  padding: 0 var(--space-1);
  min-height: 2.5rem;
  cursor: pointer;
  font: inherit;
}
.lazy-service-refs__pages button:disabled { color: var(--color-text-secondary); cursor: default; }
.lazy-service-refs__muted {
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
}

.lazy-service-refs__error {
  display: inline-flex;
  align-items: center;
  flex-wrap: wrap;
  gap: var(--space-2);
  color: var(--color-danger-text);
  font-size: var(--text-xs);
}

.lazy-service-refs__retry {
  padding: var(--space-2);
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
