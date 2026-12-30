<template>
  <SectionCard :title="t('serviceCenter.history.title')" class="service-history" data-testid="service-history">
    <template #actions>
      <BaseButton
        v-if="canPause"
        variant="ghost"
        size="sm"
        data-testid="preview-unpublish"
        :aria-label="t('serviceCenter.history.unpublishKeepConfig')"
        :title="t('serviceCenter.history.unpublishKeepConfig')"
        :disabled="loading"
        @click="review('unpublished')"
      >
        <span class="i-ph-pause-circle" aria-hidden="true"></span>
        <span class="history__pause">{{ t('serviceCenter.history.unpublishKeepConfig') }}</span>
        <span class="history__pause-short">{{ t('serviceCenter.history.pauseShort') }}</span>
      </BaseButton>
      <BaseButton
        variant="ghost"
        size="sm"
        :loading="loading"
        :title="t('serviceCenter.history.refresh')"
        :aria-label="t('serviceCenter.history.refresh')"
        data-testid="history-refresh"
        @click="refresh"
      >
        <span v-if="!loading" class="i-ph-arrow-clockwise" aria-hidden="true"></span>
      </BaseButton>
    </template>
    <BaseCallout v-if="outcome" ref="outcomeNotice" tone="success" live tabindex="-1">{{ outcome }}</BaseCallout>
    <BaseCallout v-if="error" tone="warning" live inline-actions>
      {{ error }}
      <template #actions>
        <BaseButton size="sm" variant="secondary" :loading="loading" data-testid="history-retry" @click="load">{{ t('common.retry') }}</BaseButton>
      </template>
    </BaseCallout>
    <SkeletonList v-if="loading && !history" :rows="3" />
    <template v-else-if="history">
      <BaseCallout v-if="!history.can_restore" tone="info" compact>{{ t('serviceCenter.history.adminOnlyNotice') }}</BaseCallout>
      <div v-if="hasFilters" class="history__tools">
        <BaseInput
          ref="searchInput"
          v-model="query"
          class="history__search"
          input-type="search"
          :aria-label="t('serviceCenter.history.search')"
          :placeholder="t('serviceCenter.history.search')"
          data-testid="history-search"
        />
        <BaseSegmented
          v-if="history.can_restore"
          v-model="scope"
          :options="scopes"
          :aria-label="t('serviceCenter.history.filter')"
          data-testid="history-filter"
          size="sm"
        />
        <span class="history__count" role="status">{{ t('serviceCenter.history.count', { count: results.length }) }}</span>
      </div>
      <p v-if="!entries.length" class="history__empty">{{ t('serviceCenter.history.empty') }}</p>
      <div v-else-if="!results.length" class="history__empty">
        <span>{{ t('serviceCenter.history.noMatch') }}</span>
        <BaseButton variant="secondary" size="sm" data-testid="history-reset" @click="resetFilters">{{ t('serviceCenter.history.clearFilters') }}</BaseButton>
      </div>
      <ol v-else ref="timeline" class="history__entries">
        <li
          v-for="entry in results.slice(0, limit)"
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

          <div v-if="entry.changed_fields?.length" class="history__fields">
            <span v-for="field in entry.changed_fields" :key="field">{{ fieldLabel(field) }}</span>
          </div>
          <div v-if="entry.actor || entry.source" class="history__meta">
            <span v-if="entry.actor"><span class="i-ph-user" aria-hidden="true"></span> {{ entry.actor }}</span>
            <span v-if="entry.source"><span class="i-ph-desktop" aria-hidden="true"></span> {{ sourceLabel(entry.source) }}</span>
          </div>
          <!-- Nodes that did not apply the change stay in view. -->
          <div v-for="node in pendingNodes(entry)" :key="node.agent_id" class="history__meta" data-testid="history-node-issue">
            <span :title="node.agent_id">{{ serviceNodeName(service, node.agent_id, agents) }}</span>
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
            >
              <span class="i-ph-arrow-counter-clockwise" aria-hidden="true"></span>
              {{ t('serviceCenter.history.previewRestore') }}
            </BaseButton>
            <button
              v-if="history.can_restore && entry.version !== history.current_version && current?.config && entry.config"
              type="button"
              class="history__compare"
              :aria-expanded="comparing === entry.version"
              data-testid="history-compare"
              @click="toggleDetails('compare', entry.version, $event)"
            >
              <span class="i-ph-arrows-left-right" aria-hidden="true"></span>
              {{ t(comparing === entry.version ? 'serviceCenter.history.closeComparison' : 'serviceCenter.history.compareSummary') }}
            </button>
            <button
              v-if="history.can_restore"
              type="button"
              class="history__compare"
              :aria-expanded="inspecting === entry.version"
              data-testid="history-tech-toggle"
              @click="toggleDetails('technical', entry.version, $event)"
            >
              {{ t('serviceCenter.guide.techReason') }}
              <span :class="inspecting === entry.version ? 'i-ph-caret-up' : 'i-ph-caret-down'" aria-hidden="true"></span>
            </button>
          </div>
          <dl v-if="inspecting === entry.version || !history.can_restore" class="history__tech" data-testid="history-tech">
            <div>
              <dt>{{ t('serviceCenter.history.versionLabel') }}</dt>
              <dd><CopyField inline mono wrap :label="t('serviceCenter.history.versionLabel')" :value="entry.version" /></dd>
            </div>
            <div v-for="node in entry.nodes" :key="node.agent_id">
              <dt :title="node.agent_id">{{ serviceNodeName(service, node.agent_id, agents) }}</dt>
              <dd>
                <span v-if="node.revision != null">r{{ node.revision }}</span>
                {{ status(node.state) }}
              </dd>
            </div>
            <div v-if="entry.operation_id">
              <dt>{{ t('serviceCenter.history.operationLabel') }}</dt>
              <dd><CopyField inline wrap mono :label="t('serviceCenter.history.operationLabel')" :value="entry.operation_id" /></dd>
            </div>
          </dl>
          <ServiceImpact
            v-if="history.can_restore && comparing === entry.version && current?.config && entry.config"
            class="history__comparison"
            :agents="agents"
            :egress-profiles="egressProfiles"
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
      <BaseButton v-if="limit < results.length" variant="ghost" data-testid="history-more" @click="revealMore">{{ t('serviceCenter.history.loadMore') }}</BaseButton>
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
        <ServiceImpact v-else-if="preview" :impact="preview.impact" :agents="agents" :egress-profiles="egressProfiles" compare />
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
import { BaseButton, BaseCallout, BaseInput, BaseModal, BaseSegmented, CopyField, SectionCard, SkeletonList } from '../../base'
import { formatServiceTimestamp, serviceNodeName } from '../list/servicePresenter'
import { TRACKED_PATHS } from '../editor/serviceDiff'
import ServiceImpact from '../editor/ServiceImpact.vue'
import { protectionError, writeOptions } from '../editor/serviceChanges'

const props = defineProps({
  service: { type: Object, required: true },
  agents: { type: Array, default: () => [] },
  egressProfiles: { type: Array, default: () => [] },
  retrying: Boolean
})
const emit = defineEmits(['refresh', 'retry'])
const { isEnglish: en, t, locale } = useI18n()
const qc = useQueryClient()
const history = ref(null)
const loading = ref(false)
const PAGE_SIZE = 20
const limit = ref(PAGE_SIZE)
const scope = ref('all')
const query = ref('')
const searchInput = ref(null)
const timeline = ref(null)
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
  if (source === 'system') return t('serviceCenter.history.system')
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
  if (key === 'kind') return t('serviceCenter.fields.kind')
  if (key === 'client_check') return t('serviceCenter.history.clientCheckField')
  if (key === 'cutover') return t('serviceCenter.history.cutoverField')
  if (key === 'deletion') return t('serviceCenter.history.deletionField')
  const field = TRACKED_PATHS.find(item => item.key === key)
  return field ? t(field.labelKey) : key
}

function reason(code) {
  if (!code) return ''
  return translateOrFallback(`serviceCenter.history.reasons.${code}`, code)
}

const hasFilters = computed(() => entries.value.length > 4 || Boolean(query.value) || scope.value !== 'all')
const scopes = computed(() => [
  { value: 'all', label: t('common.all') },
  { value: 'restorable', label: t('serviceCenter.history.restorable') }
])

// Search only the metadata shown in the timeline, never a configuration payload.
const results = computed(() => {
  const terms = query.value.toLowerCase().trim().split(/\s+/).filter(Boolean)
  return entries.value.filter(entry => {
    if (scope.value === 'restorable' && history.value?.can_restore &&
      (entry.version === history.value.current_version || !entry.restorable)) return false
    if (!terms.length) return true
    const fields = entry.changed_fields || []
    const metadata = [
      entry.version, entry.operation_id, entry.actor, entry.source, sourceLabel(entry.source),
      entry.action, entry.status, status(entry.status), actionLabel(entry.action), date(entry.created_at), ...fields,
      ...fields.map(fieldLabel), ...(entry.nodes || []).map(node => serviceNodeName(props.service, node.agent_id, props.agents))
    ].join(' ').toLowerCase()
    return terms.every(term => metadata.includes(term))
  })
})

watch([query, scope], () => { limit.value = PAGE_SIZE })

async function toggleDetails(kind, version, event) {
  const active = kind === 'compare' ? comparing : inspecting
  const row = event.currentTarget.closest('li')
  active.value = active.value === version ? '' : version
  if (!active.value) return
  await nextTick()
  row?.scrollIntoView?.({ block: 'nearest' })
}

function resetFilters() {
  scope.value = 'all'
  query.value = ''
  searchInput.value?.focus()
}

async function revealMore() {
  const list = timeline.value
  const firstNew = limit.value
  limit.value += PAGE_SIZE
  await nextTick()
  const row = list?.children[firstNew]
  if (!row) return
  row.tabIndex = -1
  row.focus({ preventScroll: true })
  row.scrollIntoView?.({ block: 'nearest' })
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
    limit.value = PAGE_SIZE
    scope.value = 'all'
    query.value = ''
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

.service-history { container: history / inline-size; }
.history__pause-short { display: none; }
.service-history :deep(.section-block__header) { align-items: center; }
.service-history :deep(.section-block__actions .btn) {
  height: auto;
  white-space: normal;
  text-align: left;
}

.history__tools,
.history__empty {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: var(--space-2) var(--space-3);
}

.history__search { flex: 1 1 15rem; min-width: 0; max-width: 26rem; }
.history__count { margin-inline-start: auto; font-size: var(--text-xs); color: var(--color-text-secondary); }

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
.history__entry:focus-visible { outline: 2px solid var(--color-focus-ring); border-radius: var(--radius-md); }
.history__entry {
  position: relative;
  min-width: 0;
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  justify-items: start;
  gap: var(--space-2);
  padding: var(--space-3) 0 var(--space-5) var(--space-6);
  scroll-margin-block: calc(var(--detail-tab-height, 0px) + var(--space-3)) var(--space-3);
}

.history__entry::before {
  content: '';
  position: absolute;
  top: 1.1rem;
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
  top: 1.9rem;
  bottom: -0.75rem;
  left: 0.46rem;
  border-left: 1px solid var(--color-border-default);
}
.history__entry:last-child { padding-bottom: 0; }
.history__heading { width: 100%; }
.history__heading strong { font-size: var(--text-sm); font-weight: var(--font-semibold); }
.history__current {
  padding: 1px var(--space-2);
  border-radius: var(--radius-sm);
  background: var(--color-primary-subtle);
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
.history__heading time { margin-left: auto; font-size: var(--text-xs); color: var(--color-text-secondary); }
.history__meta { column-gap: var(--space-3); font-size: var(--text-xs); color: var(--color-text-secondary); }
.history__tech code, .history__versions code {
  font-size: var(--text-xs);
  font-family: var(--font-mono);
  user-select: all;
}
.history__status--success { color: var(--color-success); }
.history__status--danger { color: var(--color-danger); }
.history__status--warning { color: var(--color-warning); }
.history__status--primary { color: var(--color-primary); }

.history__fields {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-1);
}
.history__fields span {
  padding: 2px var(--space-2);
  border-radius: var(--radius-sm);
  background-color: var(--color-bg-subtle);
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
}

.history__reason { color: var(--color-text-secondary); }
.history__tech,
.history__comparison { box-sizing: border-box; }
.history__tech {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-1);
  width: 100%;
  padding: var(--space-3);
  margin: 0;
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
  font-size: var(--text-xs);
}
.history__tech > div { display: flex; flex-wrap: wrap; align-items: center; gap: 0 var(--space-3); }
.history__tech dt { min-width: 6rem; color: var(--color-text-tertiary); }
.history__tech dd { margin: 0; min-width: 0; }
.history__tech :deep(.copy-field__value) { white-space: normal; }
.history__actions { column-gap: var(--space-4); }
.history__actions:empty { display: none; }
.history__compare {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1);
  padding: var(--space-1-5) 0;
  border: 0;
  border-radius: var(--radius-sm);
  background: transparent;
  text-align: start;
  font: inherit;
  font-weight: var(--font-medium);
  color: var(--color-primary);
  cursor: pointer;
}
.history__compare > span { flex-shrink: 0; }
.history__compare:hover { text-decoration: underline; }
.history__compare[aria-expanded="true"] { color: var(--color-text-primary); }
.history__comparison {
  width: 100%;
  margin-block: var(--space-1);
  padding: var(--space-3);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-lg);
}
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
.history__versions div {
  display: grid;
  align-self: stretch;
  align-content: start;
  gap: var(--space-1);
  padding: var(--space-2-5);
  border-radius: var(--radius-md);
  background: var(--color-bg-subtle);
}
.history__versions div:last-child { background: var(--color-primary-subtle); }
.history__versions div:last-child span { color: var(--color-primary); }
.history__versions code { text-wrap: balance; }
.history__versions span { color: var(--color-text-tertiary); }
.history__versions > span { font-size: var(--text-lg); }
.history__checking { color: var(--color-text-secondary); }

@container history (width >= 44rem) {
  .history__entry { grid-template-columns: minmax(0, 1fr) auto; }
  .history__entry > * { grid-column: 1 / -1; }
  .history__entry > .history__fields { grid-column: 1; }
  .history__entry:has(.history__fields) > .history__actions {
    grid-column: 2;
    grid-row: 2 / span 2;
    align-self: center;
    justify-self: end;
  }
}

@container history (width < 35rem) {
  .history__search { flex-basis: 100%; max-width: none; }
  .history__pause { display: none; }
  .history__pause-short { display: inline; }
  .service-history :deep(.section-block__header) { gap: var(--space-1); }
  .service-history :deep(.section-block__actions) { gap: var(--space-1); }
  .service-history :deep(.section-block__actions .btn) { padding-inline: var(--space-2); }
  .history__tech > div { row-gap: 2px; }
}

@media (max-width: 640px) {
  .history__entry { padding-left: var(--space-5); }
  .history__heading time { flex-basis: 100%; font-size: var(--text-xs); }
  .history__meta { row-gap: var(--space-1); }
  .history__compare { min-height: 2.375rem; }
  .history__actions { gap: var(--space-1) var(--space-3); }
  .history__versions { gap: var(--space-1); }
  .history__versions div { padding: var(--space-2); }
}
</style>
