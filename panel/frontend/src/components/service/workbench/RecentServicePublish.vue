<template>
  <section
    v-if="record"
    ref="panel"
    class="recent-publish"
    :aria-label="title('recent')"
    data-testid="recent-service-publish"
  >
    <div class="recent-publish__summary" role="status">
      <div class="recent-publish__line">
        <span>{{ title('recent') }}</span>
        <strong v-if="!restricted">{{ name }}</strong>
        <span v-if="!restricted" :class="{ 'recent-publish__issue': progress.issue }">{{ progress.title }}</span>
      </div>
      <p v-if="restricted">{{ title(errorCode === 404 ? 'gone' : 'denied') }}</p>
      <p v-else-if="query.isError.value && !onPage">{{ title('refreshFailed', { time: lastUpdate }) }}</p>
      <p v-else-if="progress.detail">{{ progress.detail }}</p>
      <p v-if="!restricted && !address.copy">{{ t('serviceWizard.workbench.publishedWithoutAddress') }}</p>
    </div>
    <div class="recent-publish__actions">
      <BaseButton
        v-if="!restricted && (progress.firstSample || (query.isError.value && !onPage))"
        data-testid="recent-publish-refresh"
        variant="secondary"
        size="sm"
        :loading="query.isFetching.value"
        @click="query.refetch()"
      >{{ title('refresh') }}</BaseButton>
      <BaseButton
        v-if="!restricted && address.copy"
        variant="ghost"
        size="sm"
        :title="address.copy"
        data-testid="recent-publish-copy"
        @click="copyPublishedAddress(address.copy, t)"
      >{{ t(address.range ? 'serviceWizard.publication.copyFirst' : 'serviceWizard.actions.copyAddress') }}</BaseButton>
      <BaseButton
        v-if="!restricted"
        variant="secondary"
        size="sm"
        data-testid="recent-publish-open"
        @click="$emit('open', service || { id: record.id, name })"
      >{{ t('serviceWizard.actions.viewService') }}</BaseButton>
      <BaseIconButton
        size="md"
        :title="title('close')"
        :aria-label="title('close')"
        data-testid="recent-publish-close"
        @click="dismissRecentPublish"
      ><span class="i-ph-x" aria-hidden="true" /></BaseIconButton>
    </div>
    <label v-if="manualCopyAddress && !restricted" class="recent-publish__manual">
      {{ title('selectManually') }}
      <input
        ref="copyField"
        readonly
        :value="manualCopyAddress"
        data-testid="recent-publish-manual"
        @focus="$event.target.select()"
        @click="$event.target.select()"
      />
    </label>
  </section>
</template>

<script setup>
import { computed, ref, watch } from 'vue'
import { useQuery, useQueryClient } from '@tanstack/vue-query'
import { readServiceSnapshot, refreshMonitoredRow } from '../../../hooks/useServices.js'
import { currentServiceSnapshot, serviceReadBlocked } from '../../../api/serviceModel.js'
import { useI18n } from '../../../i18n'
import { BaseButton, BaseIconButton } from '../../base'
import { formatServiceTimestamp } from '../list/servicePresenter'
import {
  clearPublishCopy, copyPublishedAddress, dismissPublishToast, dismissRecentPublish, manualCopyAddress, publishProgress,
  recentPublish as record, resolvePublishedAddress, schedulePublishExpiry
} from './publishFeedback'

const props = defineProps({ items: { type: Array, default: () => [] } })
defineEmits(['open'])
const { t, locale } = useI18n()
const title = (key, args) => t(`serviceWizard.publication.${key}`, args)
const id = computed(() => String(record.value?.id || ''))
const onPage = computed(() => id.value && props.items.find(item => String(item.id) === id.value))

// The list covers pending configuration changes. An already-applied row
// with no monitor sample needs one bounded watcher for the last publish.
const qc = useQueryClient()
const firstOnPage = computed(() => Boolean(onPage.value && publishProgress(onPage.value, t, locale.value).firstSample))
const observedSample = ref(null)
const sampleSettled = computed(() => {
  const result = observedSample.value
  return result?.id === id.value && result.createdAt === record.value?.createdAt &&
    (!onPage.value || onPage.value.revision === result.revision || Number(onPage.value.revision) < Number(result.revision))
})
const query = useQuery({
  queryKey: computed(() => ['service', id.value]),
  queryFn: async ({ queryKey }) => {
    const service = await readServiceSnapshot(qc, queryKey)
    if (String(service?.id) !== queryKey[1]) throw new Error('Missing publication result')
    return service
  },
  enabled: computed(() => Boolean(id.value && !sampleSettled.value && (!onPage.value || firstOnPage.value))),
  staleTime: 0,
  retry: false,
  refetchInterval: ({ state }) => {
    if (!id.value || sampleSettled.value || (onPage.value && !firstOnPage.value) || state.error || !state.data) return false
    const status = publishProgress(state.data, t, locale.value)
    if (status.firstSample && Date.now() - record.value.createdAt >= 90000) return false
    return status.pending ? 3000 : false
  }
})
const service = computed(() => {
  const fresh = String(query.data.value?.id) === id.value ? query.data.value : null
  if (!onPage.value) return fresh
  return firstOnPage.value && fresh ? currentServiceSnapshot(fresh, onPage.value) : currentServiceSnapshot(onPage.value, fresh)
})
const progress = computed(() => service.value
  ? publishProgress(service.value, t, locale.value)
  : record.value?.progress)
// The inspector and the publication share one detail cache. Reconcile the
// first result once, regardless of which observer issued the request.
watch([id, query.data, firstOnPage, query.isFetchedAfterMount], ([current, result, waiting], [previous, last]) => {
  if (!current || String(result?.id) !== current || sampleSettled.value || !query.isFetchedAfterMount.value) return
  if (onPage.value && currentServiceSnapshot(result, onPage.value) !== result) return
  const wasWaiting = waiting || record.value?.progress.firstSample ||
    (previous === current && last && publishProgress(last, t, locale.value).firstSample)
  if (!wasWaiting || publishProgress(result, t, locale.value).firstSample) return
  observedSample.value = { id: current, revision: result.revision, createdAt: record.value.createdAt }
  refreshMonitoredRow(qc, result)
})

// If the list replica lags, retry the list at a bounded cadence. Never
// re-enable immediate detail fetching for the sample we already received.
watch(observedSample, (sample, _, onCleanup) => {
  const timers = [3000, 9000, 21000].map(delay => setTimeout(() => {
    if (sample === observedSample.value && sampleSettled.value && firstOnPage.value && query.data.value) {
      qc.invalidateQueries({ queryKey: ['services'] }, { cancelRefetch: false })
    }
  }, delay))
  onCleanup(() => timers.forEach(clearTimeout))
})

const errorCode = computed(() => Number(query.error.value?.status || query.error.value?.response?.status))
const restricted = computed(() => query.data.value === null || serviceReadBlocked(query.error.value))
const lastUpdate = computed(() => formatServiceTimestamp(new Date(query.dataUpdatedAt.value || record.value.createdAt).toISOString(), locale.value))
const address = computed(() => service.value?.entry
  ? resolvePublishedAddress(service.value, null, record.value.agents)
  : record.value?.address)
const name = computed(() => service.value?.name || record.value.name || address.value.display || `#${id.value}`)
// The list and the toast have the same actions. Keep the toast for a
// scrolled list or another route, where the inline receipt is out of view.
const panel = ref(null)
watch([record, panel], ([current, element]) => {
  if (!current?.toastId || !element) return
  const { top, bottom, height } = element.getBoundingClientRect()
  const viewport = window.visualViewport
  const start = viewport?.offsetTop ?? 0
  const end = start + (viewport?.height || window.innerHeight)
  if (height && top >= start && bottom <= end) dismissPublishToast()
}, { flush: 'post' })

const copyField = ref(null)
watch(copyField, field => field?.focus(), { flush: 'post' })
watch([id, restricted, () => address.value?.copy, () => progress.value?.title], ([current, hidden, copy, text], previous) => {
  const initial = record.value
  if (!current || !initial) return
  if (hidden || copy !== initial.address.copy || text !== initial.progress.title) dismissPublishToast()
  if (hidden || (previous[0] === current && previous[2] !== copy)) clearPublishCopy()
}, { immediate: true })
watch([id, () => progress.value?.finished, restricted], ([current, finished, hidden]) => {
  if (current) schedulePublishExpiry(finished || hidden)
}, { immediate: true })
</script>

<style scoped>
.recent-publish {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-2) var(--space-4);
  padding: var(--space-3) var(--space-4);
  border-radius: var(--radius-control);
  background: var(--color-bg-subtle);
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
  overflow-wrap: anywhere;
}

.recent-publish__summary {
  flex: 1 1 20rem;
  min-width: 0;
}

.recent-publish__line,
.recent-publish__actions {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-1) var(--space-3);
}

.recent-publish__line strong {
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
}

.recent-publish__issue {
  color: var(--color-danger-text);
}

.recent-publish p {
  margin: var(--space-1) 0 0;
  font-size: var(--text-xs);
}

.recent-publish__manual {
  display: grid;
  gap: var(--space-1);
  flex: 1 1 100%;
  min-width: 0;
}

.recent-publish__manual input {
  min-width: 0;
  min-height: 2.75rem;
  padding-inline: var(--space-3);
  font-family: var(--font-mono);
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border-control);
  border-radius: var(--radius-control);
  color: var(--color-text-primary);
}

@media (max-width: 640px) {
  .recent-publish__actions { width: 100%; gap: var(--space-2); }
  .recent-publish__actions :deep(button) { min-height: 2.75rem; min-width: 2.75rem; }
  .recent-publish__actions :deep(button:last-child) { margin-inline-start: auto; }
}
</style>
