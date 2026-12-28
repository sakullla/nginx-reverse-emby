<template>
  <SectionCard :title="t('serviceCenter.history.title')" class="service-history" data-testid="service-history">
    <template #actions>
      <BaseButton
        v-if="canPause"
        variant="ghost"
        size="sm"
        data-testid="preview-unpublish"
        :disabled="loading"
        @click="review('unpublished')"
      >{{ t('serviceCenter.history.unpublishKeepConfig') }}</BaseButton>
      <BaseButton
        variant="ghost"
        size="sm"
        :loading="loading"
        :title="t('serviceCenter.history.refresh')"
        :aria-label="t('serviceCenter.history.refresh')"
        data-testid="history-refresh"
        @click="refresh"
      >
        <span v-if="!loading" class="i-ph-arrows-clockwise" aria-hidden="true"></span>
      </BaseButton>
    </template>
    <BaseCallout v-if="outcome" ref="outcomeNotice" tone="success" live tabindex="-1">{{ outcome }}</BaseCallout>
    <BaseCallout v-if="error" tone="warning" live>{{ error }}</BaseCallout>
    <SkeletonList v-if="loading && !history" :rows="3" />
    <template v-else-if="history">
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

          <div v-if="entry.changed_fields?.length" class="history__fields">{{ entry.changed_fields.map(fieldLabel).join(' · ') }}</div>
          <div v-if="entry.actor || entry.source" class="history__meta">
            <span v-if="entry.actor">{{ entry.actor }}</span>
            <span v-if="entry.source">{{ sourceLabel(entry.source) }}</span>
          </div>
          <!-- Nodes that did not apply the change stay in view. -->
          <div v-for="node in pendingNodes(entry)" :key="node.agent_id" class="history__meta" data-testid="history-node-issue">
            <span :title="node.agent_id">{{ serviceNodeName(service, node.agent_id) }}</span>
            <span :class="`history__status--${statusTone(node.state)}`">{{ status(node.state) }}</span>
          </div>

          <div v-if="history.can_restore && entry.reason && entry.reason !== 'current_version'" class="history__reason">
            {{ reason(entry.reason) }}
          </div>
          <div class="history__actions">
            <BaseButton
              v-if="history.can_restore && entry.version !== history.current_version && entry.restorable"
              variant="secondary"
              size="sm"
              data-testid="preview-restore"
              :disabled="loading"
              @click="review(entry.version)"
            >{{ t('serviceCenter.history.previewRestore') }}</BaseButton>
            <button
              v-if="history.can_restore && entry.version !== history.current_version && current?.config && entry.config"
              type="button"
              class="history__compare"
              :aria-expanded="comparing === entry.version"
              data-testid="history-compare"
              @click="comparing = comparing === entry.version ? '' : entry.version"
            >{{ t('serviceCenter.history.compareSummary') }}</button>
            <button
              v-if="history.can_restore"
              type="button"
              class="history__compare"
              :aria-expanded="inspecting === entry.version"
              data-testid="history-tech-toggle"
              @click="inspecting = inspecting === entry.version ? '' : entry.version"
            >{{ t('serviceCenter.guide.techReason') }}</button>
          </div>
          <dl v-if="inspecting === entry.version || !history.can_restore" class="history__tech" data-testid="history-tech">
            <div>
              <dt>{{ t('serviceCenter.history.versionLabel') }}</dt>
              <dd><code>{{ entry.version }}</code></dd>
            </div>
            <div v-for="node in entry.nodes" :key="node.agent_id">
              <dt :title="node.agent_id">{{ serviceNodeName(service, node.agent_id) }}</dt>
              <dd>
                <span v-if="node.revision != null">r{{ node.revision }}</span>
                {{ status(node.state) }}
              </dd>
            </div>
            <div v-if="entry.operation_id">
              <dt>{{ t('serviceCenter.history.operationLabel') }}</dt>
              <dd><CopyField inline :label="t('serviceCenter.history.operationLabel')" :value="entry.operation_id" /></dd>
            </div>
          </dl>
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
      <p v-if="entries.length" class="history__meta">{{ earliest ? t('serviceCenter.history.retentionHint', { time: earliest }) : t('serviceCenter.history.retention') }}</p>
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
const inspecting = ref('')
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
const canPause = computed(() => Boolean(history.value?.can_restore && props.service.enabled &&
  !props.service.cutover && !props.service.deletion && props.service.status !== 'deleting'))
const pendingNodes = entry => (entry.nodes || []).filter(node => node.state && !['applied', 'succeeded', 'completed', 'drained'].includes(node.state))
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
    inspecting.value = ''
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
.history__heading,
.history__meta,
.history__actions,
.history__checking {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  min-width: 0;
  gap: var(--space-2);
}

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
.history__tech code, .history__versions code {
  font-size: var(--text-xs);
  font-family: var(--font-mono);
  user-select: all;
}
.history__status--success { color: var(--color-success); }
.history__status--danger { color: var(--color-danger); }
.history__status--warning { color: var(--color-warning); }
.history__status--primary { color: var(--color-primary); }

.history__fields, .history__reason { color: var(--color-text-secondary); }
.history__tech { display: grid; gap: var(--space-1); margin: 0; font-size: var(--text-xs); }
.history__tech > div { display: flex; flex-wrap: wrap; align-items: center; gap: 0 var(--space-3); }
.history__tech dt { min-width: 6rem; color: var(--color-text-tertiary); }
.history__tech dd { margin: 0; min-width: 0; }
.history__tech :deep(.copy-field__value) { white-space: normal; }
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
  .history__compare { min-height: 2.375rem; }
  .history__actions { column-gap: var(--space-3); }
}
</style>
