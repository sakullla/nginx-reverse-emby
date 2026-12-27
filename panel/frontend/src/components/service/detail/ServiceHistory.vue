<template>
  <SectionCard :title="t('serviceCenter.history.title')" class="service-history" data-testid="service-history">
    <template #actions>
      <BaseButton variant="secondary" size="sm" :loading="loading" @click="refresh">
        <span v-if="!loading" class="i-ph-arrows-clockwise" aria-hidden="true"></span>
        {{ t('serviceCenter.history.refresh') }}
      </BaseButton>
    </template>
    <BaseCallout v-if="outcome" ref="outcomeNotice" tone="success" live tabindex="-1">{{ outcome }}</BaseCallout>
    <BaseCallout v-if="error" tone="warning" live>{{ error }}</BaseCallout>
    <SkeletonList v-if="loading && !history" :rows="3" />
    <template v-else-if="history">
      <div class="history__tools">
        <span>{{ earliest ? t('serviceCenter.history.retentionHint', { time: earliest }) : t('serviceCenter.history.retention') }}</span>
        <BaseButton
          v-if="history.can_restore && service.enabled && !service.cutover && !service.deletion && service.status !== 'deleting'"
          variant="secondary"
          size="sm"
          data-testid="preview-unpublish"
          :disabled="loading"
          @click="review('unpublished')"
        >
          <span class="i-ph-pause" aria-hidden="true"></span>
          {{ t('serviceCenter.history.unpublishKeepConfig') }}
        </BaseButton>
      </div>
      <BaseCallout v-if="!history.can_restore" tone="info" compact>{{ t('serviceCenter.history.adminOnlyNotice') }}</BaseCallout>
      <p v-if="!entries.length" class="history__empty">{{ t('serviceCenter.history.empty') }}</p>
      <ol v-else class="history__entries">
        <li
          v-for="entry in entries.slice(0, limit)"
          :key="entry.version"
          class="history__entry"
          :class="{ 'history__entry--current': entry.version === history.current_version }"
        >
          <div class="history__heading">
            <strong>{{ actionLabel(entry.action) }}</strong>
            <span v-if="entry.version === history.current_version" class="history__current">{{ t('serviceCenter.history.currentBadge') }}</span>
            <span class="history__status" :class="`history__status--${statusTone(entry.status)}`">
              <i class="history__dot" aria-hidden="true" />
              {{ status(entry.status) }}
            </span>
            <time :datetime="entry.created_at">{{ date(entry.created_at) }}</time>
          </div>

          <div class="history__meta">
            <span v-if="entry.actor" class="history__actor">
              <span aria-hidden="true" class="i-ph-user"></span>
              {{ entry.actor }}
            </span>
            <span v-if="entry.source">{{ sourceLabel(entry.source) }}</span>
            <code>{{ entry.version }}</code>
          </div>
          <div v-if="entry.changed_fields?.length" class="history__fields">
            <span>{{ t('serviceCenter.history.changedFields') }}</span>
            {{ entry.changed_fields.map(fieldLabel).join(' · ') }}
          </div>

          <div v-if="entry.operation_id || entry.nodes?.length" class="history__deployment">
            <div v-for="node in entry.nodes" :key="node.agent_id" class="history__node">
              <span class="i-ph-hard-drives" aria-hidden="true"></span>
              <span :title="node.agent_id">{{ serviceNodeName(service, node.agent_id) }}</span>
              <span v-if="node.revision != null">r{{ node.revision }}</span>
              <span :class="`history__status--${statusTone(node.state)}`">{{ status(node.state) }}</span>
            </div>
            <div v-if="entry.operation_id" class="history__operation">
              <span>{{ t('serviceCenter.history.operationLabel') }}</span>
              <CopyField inline :label="t('serviceCenter.history.operationLabel')" :value="entry.operation_id" />
            </div>
          </div>

          <div v-if="history.can_restore && entry.reason && entry.reason !== 'current_version'" class="history__reason">
            <span class="i-ph-info" aria-hidden="true"></span>
            {{ reason(entry.reason) }}
          </div>
          <div v-if="history.can_restore && entry.version !== history.current_version" class="history__actions">
            <button
              v-if="current?.config && entry.config"
              type="button"
              class="history__compare"
              :aria-expanded="comparing === entry.version"
              @click="comparing = comparing === entry.version ? '' : entry.version"
            >
              <span class="i-ph-caret-right" aria-hidden="true"></span>
              {{ t('serviceCenter.history.compareSummary') }}
            </button>
            <BaseButton
              v-if="entry.restorable"
              variant="secondary"
              size="sm"
              data-testid="preview-restore"
              :disabled="loading"
              @click="review(entry.version)"
            >
              <span class="i-ph-clock-counter-clockwise" aria-hidden="true"></span>
              {{ t('serviceCenter.history.previewRestore') }}
            </BaseButton>
          </div>
          <ServiceImpact
            v-if="history.can_restore && comparing === entry.version && current?.config && entry.config"
            class="history__comparison"
            :impact="{ before: current.config, after: entry.config, affected_agents: entry.nodes?.map(n => n.agent_id) }"
            compare
          />
          <BaseButton
            v-if="entry.version === history.current_version && ['failed', 'pending', 'degraded'].includes(service.status)"
            variant="secondary"
            size="sm"
            :loading="retrying"
            @click="$emit('retry')"
          >
            {{ t('serviceCenter.history.retryDeployment') }}
          </BaseButton>
        </li>
      </ol>
      <BaseButton v-if="limit < entries.length" variant="ghost" @click="limit += 20">{{ t('serviceCenter.history.loadMore') }}</BaseButton>
    </template>

    <BaseModal
      :model-value="!!target"
      :title="t(pausing ? 'serviceCenter.history.pauseTitle' : 'serviceCenter.history.restoreModalTitle')"
      :subtitle="service.name"
      :prevent-close="saving"
      fit-content-on-mobile
      show-footer
      @update:model-value="close"
    >
      <div class="history__preview">
        <div v-if="target && !pausing" class="history__versions">
          <div>
            <span>{{ t('serviceCenter.history.currentBadge') }}</span>
            <code>{{ target.options.version }}</code>
          </div>
          <span class="i-ph-arrow-right" aria-hidden="true"></span>
          <div>
            <span>{{ t('serviceCenter.history.restoreFrom') }}</span>
            <code>{{ target.version }}</code>
          </div>
        </div>
        <BaseCallout tone="warning" compact>
          {{ t(pausing ? 'serviceCenter.history.pauseWarning' : 'serviceCenter.history.restoreWarning') }}
        </BaseCallout>
        <BaseCallout v-if="stalePreview || reviewError" tone="danger" live>
          {{ stalePreview ? t('serviceCenter.history.stalePreview') : reviewError }}
        </BaseCallout>
        <div v-else-if="previewing" role="status" class="history__checking">
          <span class="spinner-mini" aria-hidden="true"></span>
          {{ t('serviceCenter.history.checkingDependencies') }}
        </div>
        <ServiceImpact v-else-if="preview" :impact="preview.impact" compare />
      </div>
      <template #footer>
        <BaseButton variant="secondary" :disabled="saving" @click="close">{{ t('common.cancel') }}</BaseButton>
        <BaseButton
          :variant="pausing ? 'danger' : 'primary'"
          :loading="saving"
          :disabled="!canApply"
          data-testid="apply-restore"
          @click="apply"
        >
          {{ t(pausing ? 'serviceCenter.history.confirmPause' : 'serviceCenter.history.applyRestore') }}
        </BaseButton>
      </template>
    </BaseModal>
  </SectionCard>
</template>

<script setup>
import { computed, nextTick, ref, watch } from 'vue'
import { useQueryClient } from '@tanstack/vue-query'
import { fetchServiceHistory, restoreService } from '../../../api'
import { useI18n } from '../../../i18n'
import { BaseButton, BaseCallout, BaseModal, CopyField, SectionCard, SkeletonList } from '../../base'
import { formatServiceTimestamp, serviceNodeName } from '../list/servicePresenter'
import { TRACKED_PATHS } from '../editor/serviceDiff'
import ServiceImpact from '../editor/ServiceImpact.vue'
import { protectionError, writeOptions } from '../editor/serviceChanges'

const props = defineProps({ service: { type: Object, required: true }, retrying: Boolean })
const emit = defineEmits(['refresh', 'retry'])
const { isEnglish: en, t, locale } = useI18n()
const qc = useQueryClient()
const history = ref(null)
const loading = ref(false)
const limit = ref(20)
const comparing = ref('')
const error = ref('')
const outcome = ref('')
const outcomeNotice = ref(null)
const previewing = ref(false)
const saving = ref(false)
const target = ref(null)
const preview = ref(null)
const reviewError = ref('')
const entries = computed(() => history.value?.items || [])
const current = computed(() => entries.value.find(row => row.version === history.value?.current_version))
const earliest = computed(() => {
  if (!history.value?.can_restore) return ''
  const timestamp = entries.value.findLast(row => row.restorable)?.created_at
  return timestamp ? date(timestamp) : ''
})
const date = value => formatServiceTimestamp(value, locale.value)
const pausing = computed(() => target.value?.version === 'unpublished')
const stalePreview = computed(() => {
  const selected = target.value
  if (!selected) return false
  return !history.value?.can_restore || history.value.current_version !== selected.options.version ||
    props.service.id !== selected.id || props.service.version !== selected.serviceVersion ||
    Boolean(props.service.cutover || props.service.deletion || props.service.status === 'deleting')
})
const canApply = computed(() => Boolean(preview.value?.plan_token && !stalePreview.value &&
  !reviewError.value && !previewing.value && !saving.value && !loading.value))

function translateOrFallback(key, fallback) {
  const translated = t(key)
  return translated === key ? fallback : translated
}

const status = value => value ? translateOrFallback(`serviceCenter.history.statuses.${value}`, value) : '—'

function statusTone(value) {
  if (['applied', 'succeeded', 'completed'].includes(value)) return 'success'
  if (value === 'failed') return 'danger'
  if (['forced', 'degraded', 'partial', 'partially_applied'].includes(value)) return 'warning'
  if (['pending', 'running', 'queued', 'accepted'].includes(value)) return 'primary'
  return 'neutral'
}

function sourceLabel(source) {
  if (source === 'panel') return t('serviceCenter.history.panel')
  if (source === 'mcp' || source === 'api') return source.toUpperCase()
  return source
}

function actionLabel(action = '') {
  if (!action) return t('serviceCenter.history.configuration')
  const fallback = en.value ? action.replace(/^service\./, '').replace(/[_.]/g, ' ') : action
  return translateOrFallback(`serviceCenter.history.actions.${action}`, fallback)
}

function fieldLabel(key) {
  if (key === 'options') return t('serviceCenter.history.advancedSettingsField')
  const field = TRACKED_PATHS.find(item => item.key === key)
  return field ? t(field.labelKey) : key
}

function reason(code) {
  if (!code) return ''
  return translateOrFallback(`serviceCenter.history.reasons.${code}`, code)
}

let sequence = 0
async function load() {
  const seq = ++sequence
  loading.value = true
  error.value = ''
  try {
    const result = await fetchServiceHistory(props.service.id)
    if (sequence === seq) history.value = result
  } catch (err) {
    if (sequence !== seq) return
    history.value = null
    error.value = err.status === 403 ? reason('permission_denied') : t('serviceCenter.history.loadError')
  } finally {
    if (sequence === seq) loading.value = false
  }
}
function refresh() {
  emit('refresh')
  load()
}
watch(() => [props.service.id, props.service.version, props.service.status].join('/'), (_, old) => {
  if (old && old.split('/')[0] !== String(props.service.id)) {
    close()
    outcome.value = ''
    history.value = null
    limit.value = 20
    comparing.value = ''
  }
  load()
}, { immediate: true })

function close() {
  target.value = null
  preview.value = null
  reviewError.value = ''
  previewing.value = false
}

async function review(version) {
  if (saving.value || loading.value || !history.value?.can_restore || !history.value.current_version) return
  close()
  target.value = {
    id: props.service.id,
    serviceVersion: props.service.version,
    version,
    options: writeOptions({ version: history.value.current_version })
  }
  const selected = target.value
  previewing.value = true
  try {
    const plan = await restoreService(selected.id, version, { version: selected.options.version, preview: true })
    if (target.value !== selected) return
    if (!plan.valid || !plan.plan_token) {
      reviewError.value = protectionError(plan, en.value)
      return
    }
    preview.value = plan
  } catch (err) {
    if (target.value === selected) reviewError.value = protectionError(err, en.value)
  } finally {
    if (target.value === selected) previewing.value = false
  }
}

async function apply() {
  if (!canApply.value) return
  const selected = target.value
  saving.value = true
  try {
    const result = await restoreService(selected.id, selected.version, { ...selected.options, planToken: preview.value.plan_token })
    qc.invalidateQueries({ queryKey: ['services'] })
    qc.invalidateQueries({ queryKey: ['agents'] })
    if (target.value !== selected) return
    close()
    const key = selected.version === 'unpublished' ? 'pauseOutcome' : 'savedOutcome'
    outcome.value = [t(`serviceCenter.history.${key}`), result.service?.version].filter(Boolean).join(' ')
    comparing.value = ''
    refresh()
    await nextTick()
    // The original restore control can disappear after synchronizing. Keep
    // feedback in view even when restoring an entry far down the timeline.
    const notice = outcomeNotice.value?.$el
    notice?.focus({ preventScroll: true })
    notice?.scrollIntoView?.({ block: 'nearest' })
  } catch (err) {
    if (target.value === selected) reviewError.value = protectionError(err, en.value)
  } finally {
    saving.value = false
  }
}
</script>

<style scoped>
.service-history,
.history__preview {
  min-width: 0;
  font-size: var(--text-sm);
  line-height: 1.55;
  font-variant-numeric: tabular-nums;
  overflow-wrap: anywhere;
}

.service-history :deep(.section-block__header) { align-items: center; }
.history__tools,
.history__heading,
.history__meta,
.history__deployment,
.history__actions,
.history__checking {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  min-width: 0;
  gap: var(--space-2);
}

.history__tools {
  justify-content: space-between;
  gap: var(--space-2) var(--space-4);
  color: var(--color-text-secondary);
}

.history__tools > span { flex: 1 1 18rem; }
.history__empty { margin: var(--space-4) auto; color: var(--color-text-tertiary); }
.history__entries { margin: 0; padding: 0; list-style: none; }
.history__entry {
  position: relative;
  min-width: 0;
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  justify-items: start;
  gap: var(--space-2);
  padding: var(--space-2) 0 var(--space-5) var(--space-6);
}

.history__entry::before {
  content: '';
  position: absolute;
  top: 0.875rem;
  left: 0.25rem;
  width: 0.5rem;
  height: 0.5rem;
  background: var(--color-text-tertiary);
  border-radius: 50%;
}
.history__entry--current::before {
  background: var(--color-primary);
  box-shadow: var(--shadow-dot-ring);
}
.history__entry:not(:last-child)::after {
  content: '';
  position: absolute;
  top: 1.75rem;
  bottom: -0.5rem;
  left: 0.46rem;
  border-left: 1px solid var(--color-border-default);
}
.history__entry:last-child { padding-bottom: 0; }
.history__heading { width: 100%; }
.history__heading strong { font-size: var(--text-sm); font-weight: var(--font-semibold); }
.history__current {
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  color: var(--color-primary);
}
.history__status {
  display: inline-flex;
  align-items: center;
  gap: 0.3rem;
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  color: var(--color-text-secondary);
}
.history__dot {
  display: inline-block;
  width: 6px;
  height: 6px;
  border-radius: 50%;
  background: currentColor;
  flex-shrink: 0;
}
.history__heading time { margin-left: auto; font-size: var(--text-xs); color: var(--color-text-muted); }
.history__meta { column-gap: var(--space-3); font-size: var(--text-xs); color: var(--color-text-muted); }
.history__actor, .history__node, .history__operation {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1-5);
  min-width: 0;
  max-width: 100%;
}
.history__actor > span, .history__node > span:first-child { flex-shrink: 0; }
.history__meta code, .history__versions code {
  font-size: var(--text-xs);
  font-family: var(--font-mono);
  user-select: all;
}
.history__fields span { color: var(--color-text-tertiary); margin-right: var(--space-2); }
.history__deployment {
  gap: var(--space-1-5) var(--space-4);
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
}
.history__operation > span { flex-shrink: 0; }
.history__operation :deep(.copy-field__value) { white-space: normal; }
.history__node { flex-wrap: wrap; }
.history__status--success { color: var(--color-success); }
.history__status--danger { color: var(--color-danger); }
.history__status--warning { color: var(--color-warning); }
.history__status--primary { color: var(--color-primary); }

.history__reason {
  display: flex;
  gap: var(--space-1-5);
  color: var(--color-text-secondary);
}
.history__reason > span { flex-shrink: 0; margin-top: 0.2rem; }
.history__actions { column-gap: var(--space-5); }
.history__actions:empty { display: none; }
.history__compare {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1);
  padding: var(--space-1-5) 0;
  border: 0;
  border-radius: var(--radius-sm);
  background: transparent;
  font: inherit;
  font-weight: var(--font-medium);
  color: var(--color-primary);
  cursor: pointer;
}
.history__compare:hover { text-decoration: underline; }
.history__compare[aria-expanded="true"] > span { transform: rotate(90deg); }
.history__comparison { width: 100%; margin-top: var(--space-2); }
.history__preview {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-4);
}
.history__versions {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto minmax(0, 1fr);
  gap: var(--space-3);
  align-items: center;
}
.history__versions div { display: grid; gap: var(--space-1); }
.history__versions span { color: var(--color-text-tertiary); }
.history__versions > span { font-size: var(--text-lg); }
.history__checking { color: var(--color-text-secondary); }

@media (max-width: 640px) {
  .history__entry { padding-left: var(--space-5); }
  .history__heading time { flex-basis: 100%; font-size: var(--text-xs); }
  .history__meta { row-gap: var(--space-1); }
  .history__meta code { flex-basis: 100%; }
  .history__compare { min-height: 2.375rem; }
  .history__actions { column-gap: var(--space-3); }
}
</style>
