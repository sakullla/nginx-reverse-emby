<template>
  <BaseModal
    :model-value="open"
    :title="title"
    :size="multiple ? 'lg' : 'md'"
    show-footer
    data-test="service-action-preview"
    @update:model-value="close(null)"
  >
    <div class="action-review">
      <p v-if="action === 'disable'" class="action-review__warning" data-testid="service-disable-impact">
        {{ t('serviceCenter.actionPreview.disableImpact', { count: rows.length }) }}
      </p>
      <div v-if="multiple && !legacy" class="action-review__progress">
        <div class="action-review__total" role="status">
          <span>{{ status }}</span>
          <span>{{ completed }} / {{ rows.length }}</span>
        </div>
        <progress v-if="loading" :max="rows.length" :value="completed" :aria-label="status"></progress>
        <div v-if="nodeCount || interrupted" class="action-review__summary">
          <span v-if="nodeCount">
            <span class="i-ph-hard-drives" aria-hidden="true"></span>
            {{ t('serviceCenter.impact.nodes') }} · {{ nodeCount }}
          </span>
          <span v-if="interrupted" class="action-review__warning">
            <span class="i-ph-warning" aria-hidden="true"></span>
            {{ t('serviceCenter.actionPreview.interrupted', { count: interrupted }) }}
          </span>
        </div>
      </div>

      <BaseCallout v-if="!loading && failed.length" tone="warning" compact role="alert">
        {{ failureSummary }}
        <template v-if="multiple && failed.length < rows.length" #actions>
          <button type="button" class="action-review__filter" :aria-pressed="onlyErrors" @click="onlyErrors = !onlyErrors">
            {{ t(onlyErrors ? 'serviceCenter.actionPreview.all' : 'serviceCenter.actionPreview.onlyErrors') }}
          </button>
        </template>
      </BaseCallout>

      <ul class="action-review__list" :class="{ 'action-review__list--many': multiple }">
        <li v-for="row in visibleRows" :key="row.service.id" :data-testid="`service-review-${row.service.id}`">
          <div class="action-review__head">
            <span :class="[
              'action-review__icon',
              row.error ? 'i-ph-warning-circle' : row.preview ? 'i-ph-check-circle' : row.checking ? 'i-ph-circle-notch' : 'i-ph-clock'
            ]" aria-hidden="true"></span>
            <span class="action-review__name">{{ serviceDisplayName(row.service, t) }}</span>
            <span class="action-review__id">#{{ row.service.id }}</span>
          </div>
          <p v-if="row.error && multiple" class="action-review__error">{{ row.error }}</p>
          <p v-else-if="row.checking && !multiple" class="action-review__pending" role="status">{{ status }}</p>
          <template v-else-if="row.preview?.impact">
            <details v-if="multiple" class="action-review__details">
              <summary>
                {{ t('serviceCenter.impact.title') }}
                <span v-if="row.preview.impact.connection_impact" class="action-review__warning">
                  {{ t('serviceCenter.impact.connectionWarning') }}
                </span>
              </summary>
              <ServiceImpact :impact="row.preview.impact" compare compact />
            </details>
            <ServiceImpact v-else :impact="row.preview.impact" compare />
          </template>
        </li>
      </ul>
    </div>
    <template #footer>
      <BaseButton variant="secondary" @click="close(null)">{{ t('common.cancel') }}</BaseButton>
      <BaseButton
        v-if="!loading && failed.length"
        variant="primary"
        data-testid="retry-service-review"
        @click="recover"
      >
        {{ t(stale ? 'serviceCenter.actionPreview.refresh' : 'common.retry') }}
      </BaseButton>
      <BaseButton
        v-else
        :variant="action === 'disable' ? 'danger' : 'primary'"
        :disabled="!canApply"
        data-testid="apply-service-action"
        @click="confirm"
      >
        {{ title }}{{ multiple ? ` (${rows.length})` : '' }}
      </BaseButton>
    </template>
  </BaseModal>
</template>

<script setup>
import { computed, inject, onBeforeUnmount, ref } from 'vue'
import { useI18n } from '../../../i18n'
import { previewService } from '../../../api'
import { BaseButton, BaseCallout, BaseModal } from '../../base'
import { serviceDisplayName } from '../list/servicePresenter'
import ServiceImpact from './ServiceImpact.vue'
import { protectionError } from './serviceChanges'

const { t, isEnglish: en } = useI18n()
const queryClient = inject('VUE_QUERY_CLIENT', null)
const open = ref(false)
const action = ref('')
const loading = ref(false)
const rows = ref([])
const onlyErrors = ref(false)
const legacy = computed(() => rows.value.length > 0 && rows.value.every(row => !row.service.version))
const multiple = computed(() => rows.value.length > 1)
const failed = computed(() => rows.value.filter(row => row.error))
const stale = computed(() => failed.value.some(row => row.stale))
const failureSummary = computed(() => {
  if (stale.value) return t('serviceCenter.actionPreview.stale')
  return multiple.value ? t('serviceCenter.actionPreview.failed', { count: failed.value.length }) : failed.value[0]?.error
})
const visibleRows = computed(() => onlyErrors.value ? failed.value : rows.value)
const completed = computed(() => rows.value.filter(row => row.error || row.preview).length)
const nodeCount = computed(() => new Set(rows.value.flatMap(row => row.preview?.impact?.affected_agents || [])).size)
const interrupted = computed(() => rows.value.filter(row => row.preview?.impact?.connection_impact).length)
const canApply = computed(() => open.value && !loading.value && rows.value.length > 0 && (legacy.value || rows.value.every(row => row.preview?.plan_token)))
const title = computed(() => {
  if (!action.value) return ''
  const key = `serviceCenter.actionPreview.actions.${action.value}`
  const translated = t(key)
  return translated === key ? action.value : translated
})
const status = computed(() => t(loading.value ? 'serviceCenter.actionPreview.checking' : 'serviceCenter.actionPreview.checked'))
let resolve
let request
let batch

function confirm() {
  if (!canApply.value) return
  if (legacy.value) return close('')
  close(batch
    ? Object.fromEntries(rows.value.map(({ service, preview }) => [service.id, preview.plan_token]))
    : rows.value[0].preview.plan_token)
}

function close(token) {
  request?.abort()
  open.value = false
  resolve?.(token)
  resolve = null
}

function recover() {
  if (!stale.value) return inspect(failed.value)
  // A retry with the same If-Match will always fail. Discard this entire
  // review, refresh the list and any open details, then require a new action.
  const ids = new Set(failed.value.filter(row => row.stale).map(row => String(row.service.id)))
  close(null)
  queryClient?.invalidateQueries({
    predicate: ({ queryKey }) => queryKey[0] === 'services' || (queryKey[0] === 'service' && ids.has(String(queryKey[1])))
  })
}

async function inspect(targets) {
  if (loading.value || !open.value) return
  loading.value = true
  onlyErrors.value = false
  const { signal } = request
  const queue = [...targets]
  for (const row of queue) row.error = ''
  let next = 0
  async function worker() {
    while (!signal.aborted && next < queue.length) {
      const row = queue[next++]
      const { id, version } = row.service
      row.checking = true
      try {
        const preview = await previewService({}, { id, version, action: action.value, signal })
        if (signal.aborted) return
        if (!preview?.valid || !preview.plan_token) throw preview || new Error()
        row.preview = preview
      } catch (error) {
        if (signal.aborted) return
        row.stale = error?.code === 'service_version_conflict' || error?.code === 'service_version_required'
        row.error = row.stale ? t('serviceCenter.actionPreview.staleRow') : protectionError(error, en.value)
      } finally {
        if (!signal.aborted) row.checking = false
      }
    }
  }
  // Preserve selection order and limit simultaneous reads on large pages.
  await Promise.all(Array.from({ length: Math.min(queue.length, 3) }, worker))
  if (!signal.aborted) loading.value = false
}

function review(target, nextAction) {
  close(null)
  batch = Array.isArray(target)
  const all = batch ? target : [target]
  if (!all.length) return Promise.resolve(null)
  if (nextAction !== 'disable' && !all.some(item => item.version)) return Promise.resolve('')
  action.value = nextAction
  rows.value = all.map(service => ({ service, checking: false, preview: null, error: '' }))
  open.value = true
  loading.value = false
  request = new AbortController()
  if (!legacy.value) inspect(rows.value)
  return new Promise(done => { resolve = done })
}

onBeforeUnmount(() => close(null))
defineExpose({ review })
</script>

<style scoped>
.action-review,
.action-review__progress,
.action-review__list li {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-3);
  min-width: 0;
}

.action-review__total,
.action-review__head,
.action-review__summary,
.action-review__summary > span {
  display: flex;
  align-items: center;
  gap: var(--space-2);
}

.action-review__total {
  justify-content: space-between;
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
  font-variant-numeric: tabular-nums;
}

.action-review__progress progress {
  width: 100%;
  accent-color: var(--color-primary);
  height: 0.375rem;
  border: 0;
  border-radius: var(--radius-full);
  overflow: hidden;
  background: var(--color-bg-subtle);
}

.action-review__progress progress::-webkit-progress-bar { background: var(--color-bg-subtle); }
.action-review__progress progress::-webkit-progress-value { background: var(--color-primary); }

.action-review__summary,
.action-review__pending,
.action-review__error,
.action-review__details {
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
  margin: 0;
  overflow-wrap: anywhere;
}
.action-review__summary { flex-wrap: wrap; column-gap: var(--space-4); }
.action-review__warning, .action-review__error { color: var(--color-warning-text); }
.action-review__error { padding-left: var(--space-6); }

.action-review__filter {
  font: inherit;
  font-weight: var(--font-medium);
  color: var(--color-primary);
  border: 0;
  background: none;
  padding: var(--space-1) 0;
  cursor: pointer;
}
.action-review__filter:hover { text-decoration: underline; }

.action-review__list { list-style: none; margin: 0; padding: 0; min-width: 0; }
.action-review__list--many li { padding-block: var(--space-2-5); gap: var(--space-1); }
.action-review__list li + li { border-top: 1px solid var(--color-border-subtle); }
.action-review__name { font-weight: var(--font-semibold); overflow-wrap: anywhere; }
.action-review__id { color: var(--color-text-tertiary); font-size: var(--text-xs); }
.action-review__icon { flex: none; font-size: 1.125rem; color: var(--color-text-muted); }
.action-review__icon.i-ph-warning-circle { color: var(--color-warning-text); }
.action-review__icon.i-ph-check-circle { color: var(--color-success-text); }
.action-review__icon.i-ph-circle-notch { color: var(--color-primary); animation: review-loading 900ms linear infinite; }
.action-review__details summary {
  cursor: pointer;
  font-size: var(--text-xs);
  padding: var(--space-1) 0 var(--space-1) var(--space-6);
  color: var(--color-text-secondary);
}
.action-review__details summary:hover { color: var(--color-primary); }
.action-review__details summary > span { margin-inline-start: var(--space-1-5); }
@keyframes review-loading { to { transform: rotate(360deg); } }
</style>
