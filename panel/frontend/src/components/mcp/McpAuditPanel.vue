<template>
  <div class="mcp-audit" data-testid="mcp-audit-panel">
    <p v-if="settings && !settings.enabled" class="audit-note">{{ t('mcpCenter.audit.disabledNote') }}</p>
    <form ref="form" class="audit-form" novalidate @submit.prevent="submitSearch">
      <div class="audit-search" :class="{ filtered: hasFilters }">
        <BaseSelect
          :model-value="clientSelectValue"
          :options="clientOptions"
          :aria-label="t('mcpCenter.audit.clientLabel')"
          data-testid="mcp-query-client_id-select"
          @update:model-value="onClientSelect"
        />
        <BaseButton v-if="hasFilters" size="sm" variant="ghost" data-testid="mcp-audit-reset" @click="resetFilters">
          {{ t('mcpCenter.audit.resetBtn') }}
        </BaseButton>
        <BaseButton
          variant="ghost"
          :aria-expanded="advanced"
          data-testid="mcp-audit-filter-toggle"
          @click="toggleFilters"
        >
          <span class="i-ph-funnel" aria-hidden="true"></span>
          {{ t('mcpCenter.audit.filters') }}
          <span v-if="extraCount">({{ extraCount }})</span>
        </BaseButton>
      </div>
      <div v-show="advanced" class="filter-panel">
        <BaseInput
          v-if="manualClientMode"
          :model-value="filters.client_id"
          :aria-label="t('mcpCenter.audit.manualClientOption')"
          :placeholder="t('mcpCenter.audit.manualClientPlaceholder')"
          mono
          data-testid="mcp-query-client_id"
          @update:model-value="updateFilter('client_id', $event)"
        />
        <div class="filter-grid">
          <BaseInput
            :model-value="filters.operation_id"
            input-type="search"
            size="sm"
            :label="t('mcpCenter.audit.operationIdLabel')"
            :placeholder="t('mcpCenter.audit.operationIdPlaceholder')"
            data-testid="mcp-query-operation_id"
            @update:model-value="updateFilter('operation_id', $event)"
          />
          <BaseInput
            :model-value="filters.service_id"
            size="sm"
            :label="t('mcpCenter.audit.serviceIdLabel')"
            inputmode="numeric"
            :placeholder="t('mcpCenter.audit.serviceIdPlaceholder')"
            data-testid="mcp-query-service_id"
            @update:model-value="updateFilter('service_id', $event)"
          />
          <div class="audit-field">
            <span>{{ t('mcpCenter.audit.actionLabel') }}</span>
            <BaseSelect
              :model-value="filters.action || ''"
              :options="actionOptions"
              size="sm"
              :aria-label="t('mcpCenter.audit.actionLabel')"
              data-testid="mcp-query-action"
              @update:model-value="updateFilter('action', $event)"
            />
          </div>
          <div class="audit-field">
            <span>{{ t('mcpCenter.audit.statusLabel') }}</span>
            <BaseSelect
              :model-value="filters.status || ''"
              :options="statusOptions"
              size="sm"
              :aria-label="t('mcpCenter.audit.statusLabel')"
              data-testid="mcp-query-status"
              @update:model-value="updateFilter('status', $event)"
            />
          </div>
        </div>
        <BaseSegmented
          :model-value="timePreset"
          :options="timePresetOptions"
          size="sm"
          :aria-label="t('mcpCenter.audit.timeRangeLabel')"
          data-testid="mcp-audit-time-presets"
          @update:model-value="selectTimePreset"
        />
        <div v-if="timePreset === 'custom'" class="custom-time">
          <span class="audit-note">{{ t('mcpCenter.audit.localInput', { zone: localZone }) }}</span>
          <label v-for="field in ['from', 'to']" :key="field" class="audit-field">
            {{ t('mcpCenter.audit.' + field + 'Label') }}
            <input
              type="datetime-local"
              :value="displayTime(filters[field])"
              :data-testid="'mcp-query-' + field"
              @input="updateFilter(field, $event.target.value)"
            >
          </label>
        </div>
        <div class="filter-footer">
          <span v-if="validationError" role="alert">{{ validationError }}</span>
          <BaseButton type="submit" variant="secondary" size="sm" :loading="searching" data-testid="mcp-audit-search">
            {{ t('mcpCenter.audit.searchBtn') }}
          </BaseButton>
        </div>
      </div>
    </form>

    <div v-if="!advanced && activeFilters.length" class="audit-chips">
      <button
        v-for="filter in activeFilters"
        :key="filter.key"
        type="button"
        :aria-label="t('mcpCenter.audit.remove', { label: filter.label })"
        :data-testid="'mcp-clear-' + filter.key"
        @click="removeFilter(filter.key)"
      >
        {{ filter.label }}
        <span class="i-ph-x" aria-hidden="true"></span>
      </button>
    </div>
    <div v-if="error" class="audit-error" role="alert">
      {{ error }}
      <BaseButton size="sm" variant="ghost" :loading="searching" data-testid="mcp-audit-retry" @click="$emit('retry')">{{ t('common.retry') }}</BaseButton>
    </div>
    <SkeletonList v-else-if="searching" :count="3" />
    <div v-else-if="records.length" class="audit-rows">
      <div class="audit-note audit-stats">
        <span role="status">{{ t('mcpCenter.audit.totalResults', { total }) }}</span>
        <span>{{ t('mcpCenter.audit.panelZone', { zone: panelTimeZone }) }}</span>
      </div>
      <article
        v-for="item in records"
        :key="item.id || [item.created_at, item.client_id, item.tool].join('-')"
        class="audit-row"
        :data-testid="'mcp-audit-row-' + (item.id || item.receipt_id || item.action)"
      >
        <button type="button" class="audit-record" data-testid="mcp-audit-inspect" @click="selectedRecord = item">
          <span class="audit-line">
            <strong>{{ mcpAuditText(item.tool || actionLabel(item.action)) }}</strong>
            <span v-if="item.service_id">#{{ item.service_id }}</span>
            <span :data-tone="auditStatusTone(item.status)" :title="item.status">{{ auditStatusLabel(item.status, t) }}</span>
            <span v-if="item.decision === 'denied' && item.status !== 'permission_denied'" data-tone="warning">
              {{ t('mcpCenter.audit.denied') }}
            </span>
          </span>
          <span class="audit-subject">
            {{ mcpAuditText(clientNames.get(item.client_id) || item.client_name || item.client_id || item.actor_id) }}
          </span>
          <time :datetime="item.created_at" :title="formatDate(item.created_at)">{{ formatDate(item.created_at, true) }}</time>
        </button>
      </article>
    </div>
    <p v-else class="audit-note" role="status">{{ t('mcpCenter.audit.empty') }}</p>

    <ListPagination
      v-if="total > pageSize && !error"
      :page="page"
      :page-size="pageSize"
      :total="total"
      :busy="searching"
      test-prefix="mcp-audit"
      @update:page="openPage"
    />
    <McpAuditDetailDrawer
      :record="selectedRecord"
      :client-name-map="clientNameMap"
      @trace="traceCall"
      @close="selectedRecord = null"
    />
  </div>
</template>

<script setup>
import { computed, nextTick, ref, watch } from 'vue'
import { BaseButton, BaseInput, BaseSegmented, BaseSelect, SkeletonList } from '../base'
import { useI18n } from '../../i18n'
import { formatPanelDateTime, panelTimeZone } from '../../utils/panelDateTime'
import ListPagination from '../common/ListPagination.vue'
import { ACTION_KEYS, AUDIT_ADMIN_ACTION_KEYS, AUDIT_STATUS_KEYS, auditStatusLabel, auditStatusTone, clientChoices, localTime, mcpAuditText, mcpInstant } from '../settings/mcpModel'
import McpAuditDetailDrawer from './McpAuditDetailDrawer.vue'

const MANUAL_CLIENT = '__manual__'

const props = defineProps({
  settings: { type: Object, default: null },
  clients: { type: Array, default: () => [] },
  records: { type: Array, default: () => [] },
  total: { type: Number, default: 0 },
  page: { type: Number, default: 1 },
  pageSize: { type: Number, default: 20 },
  searching: { type: Boolean, default: false },
  error: { type: String, default: '' },
  filters: { type: Object, required: true },
  syncRevision: { type: Number, default: 0 }
})

const emit = defineEmits(['update:filters', 'search', 'page', 'reset', 'retry'])

const { t } = useI18n()
const form = ref(null)
const localZone = Intl.DateTimeFormat().resolvedOptions().timeZone
const advanced = ref(false)
const dirty = ref(false)
const extraCount = computed(() => {
  const filters = props.filters
  return [filters.operation_id, filters.service_id, filters.action, filters.status, filters.from || filters.to].filter(Boolean).length
})
const hasFilters = computed(() => Object.values(props.filters).some(Boolean) || manualClientSelected.value)
const timePreset = ref('all')
const manualClientSelected = ref(false)
const validationError = ref('')
const selectedRecord = ref(null)

const clientNames = computed(() => new Map(clientChoices(props.clients).map(item => [item.value, item.label])))

const clientNameMap = computed(() => {
  const map = Object.create(null)
  for (const client of props.clients) {
    if (client?.id) map[client.id] = client.name || client.id
  }
  return map
})

const knownClientIds = computed(() => new Set(props.clients.map((client) => client.id)))

const manualClientMode = computed(() =>
  manualClientSelected.value || Boolean(props.filters.client_id && !knownClientIds.value.has(props.filters.client_id))
)

const clientSelectValue = computed(() => {
  if (manualClientMode.value) return MANUAL_CLIENT
  return props.filters.client_id || ''
})

function actionLabel(key) {
  if (ACTION_KEYS.includes(key)) return t('mcpCenter.actions.' + key)
  if (AUDIT_ADMIN_ACTION_KEYS.includes(key)) return t('mcpCenter.audit.adminActions.' + key)
  return key || '—'
}

const clientOptions = computed(() => [
  { value: '', label: t('mcpCenter.audit.allClients') },
  ...clientChoices(props.clients),
  { value: MANUAL_CLIENT, label: manualClientMode.value && props.filters.client_id && !advanced.value ? props.filters.client_id : t('mcpCenter.audit.manualClientOption') }
])

const actionOptions = computed(() => [
  { value: '', label: t('mcpCenter.audit.allActions') },
  ...ACTION_KEYS.map((key) => ({
    value: key,
    label: t('mcpCenter.actions.' + key)
  })),
  ...AUDIT_ADMIN_ACTION_KEYS.map((key) => ({
    value: key,
    label: t('mcpCenter.audit.adminActions.' + key)
  }))
])

const statusOptions = computed(() => [
  { value: '', label: t('mcpCenter.audit.allStatuses') },
  ...AUDIT_STATUS_KEYS.map((key) => ({
    value: key,
    label: t(`mcpCenter.audit.statuses.${key}`)
  }))
])

const timePresetOptions = computed(() => [
  { value: 'all', label: t('mcpCenter.audit.timePresets.all') },
  { value: 'h1', label: t('mcpCenter.audit.timePresets.h1') },
  { value: 'h24', label: t('mcpCenter.audit.timePresets.h24') },
  { value: 'd7', label: t('mcpCenter.audit.timePresets.d7') },
  { value: 'custom', label: t('mcpCenter.audit.timePresets.custom') }
])

function toggleFilters() {
  if (advanced.value && dirty.value) submitSearch()
  else advanced.value = !advanced.value
}

function updateFilter(key, value) {
  dirty.value = true
  validationError.value = ''
  emit('update:filters', { ...props.filters, [key]: value })
}

function onClientSelect(value) {
  validationError.value = ''
  if (value === MANUAL_CLIENT) {
    advanced.value = true
    dirty.value = true
    manualClientSelected.value = true
    emit('update:filters', { ...props.filters, client_id: '' })
    return
  }
  manualClientSelected.value = false
  const next = { ...props.filters, client_id: value }
  emit('update:filters', next)
  validationError.value = validateFilters(next)
  if (validationError.value) advanced.value = true
  else applyFilters(next)
}

watch(
  () => [props.filters.from || '', props.filters.to || ''],
  ([from, to]) => {
    if (!from && !to && timePreset.value !== 'custom') {
      timePreset.value = 'all'
    }
  }
)

watch(
  () => props.syncRevision,
  () => {
    validationError.value = ''
    timePreset.value = 'all'
    dirty.value = false
    advanced.value = false
    manualClientSelected.value = false
  }
)

function selectTimePreset(preset) {
  validationError.value = ''
  if (preset === 'custom') {
    timePreset.value = preset
    return
  }
  const next = { ...props.filters, from: '', to: '' }
  const now = Date.now()
  const hours = { h1: 1, h24: 24, d7: 168 }[preset]
  if (hours) next.from = new Date(now - hours * 3600000).toISOString()
  const err = validateFilters(next)
  if (err) {
    validationError.value = err
    return
  }
  timePreset.value = preset
  emit('update:filters', next)
  applyFilters(next)
}

function validateFilters(current) {
  const sid = String(current.service_id || '').trim()
  if (sid && (!/^[1-9]\d*$/.test(sid) || !Number.isSafeInteger(Number(sid)))) {
    return t('mcpCenter.errors.invalidAuditServiceId')
  }
  if ([current.from, current.to].some(value => value && !mcpInstant(value))) {
    return t('mcpCenter.errors.invalidAuditDate')
  }
  if (current.from && current.to && new Date(current.from) > new Date(current.to)) {
    return t('mcpCenter.errors.invalidAuditTimeRange')
  }
  return ''
}

function applyFilters(filters) {
  dirty.value = false
  emit('search', filters)
}

function submitSearch() {
  validationError.value = validateFilters(props.filters)
  if (validationError.value) {
    advanced.value = true
    return
  }
  applyFilters(props.filters)
  advanced.value = false
}

function resetFilters() {
  dirty.value = false
  validationError.value = ''
  timePreset.value = 'all'
  manualClientSelected.value = false
  advanced.value = false
  emit('reset')
}

function formatDate(iso, compact = false) {
  if (!iso || !Number.isFinite(Date.parse(iso))) return '—'
  const stamp = formatPanelDateTime(iso)
  if (!compact) return stamp + ' · ' + panelTimeZone.value
  return stamp.slice(0, 10) === formatPanelDateTime(Date.now()).slice(0, 10) ? stamp.slice(11) : stamp.slice(0, 16)
}

function displayTime(value) {
  return value?.endsWith('Z') ? localTime(value) : value || ''
}

const activeFilters = computed(() => {
  const { operation_id, service_id, action, status, from, to } = props.filters
  const chips = []
  if (operation_id) chips.push({ key: 'operation_id', label: mcpAuditText(operation_id) })
  if (service_id) chips.push({ key: 'service_id', label: t('mcpCenter.audit.serviceIdLabel') + ' #' + service_id })
  if (action) chips.push({ key: 'action', label: actionLabel(action) })
  if (status) chips.push({ key: 'status', label: auditStatusLabel(status, t) })
  if (from || to) {
    const preset = timePresetOptions.value.find(item => item.value === timePreset.value)
    const custom = [
      from && t('mcpCenter.audit.fromTime', { time: displayTime(from).replace('T', ' ') }),
      to && t('mcpCenter.audit.toTime', { time: displayTime(to).replace('T', ' ') })
    ].filter(Boolean).join(' · ')
    chips.push({ key: 'time', label: timePreset.value === 'custom' ? custom + ' · ' + localZone : preset.label })
  }
  return chips
})

function removeFilter(key) {
  const next = { ...props.filters }
  if (key === 'time') {
    delete next.from
    delete next.to
    timePreset.value = 'all'
  } else {
    delete next[key]
  }
  applyFilters(next)
}

function scrollToFilters() {
  nextTick(() => {
    form.value?.querySelector('[data-testid="mcp-audit-filter-toggle"]')?.focus({ preventScroll: true })
    form.value?.scrollIntoView?.({ block: 'nearest' })
  })
}

function openPage(page) {
  emit('page', page)
  scrollToFilters()
}

function traceCall(id) {
  selectedRecord.value = null
  advanced.value = false
  manualClientSelected.value = false
  timePreset.value = 'all'
  validationError.value = ''
  applyFilters({ operation_id: id })
  scrollToFilters()
}
</script>

<style scoped>
.mcp-audit,
.audit-form,
.filter-panel {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-3);
  min-width: 0;
  font-size: var(--text-sm);
}

.audit-search,
.filter-grid,
.custom-time,
.audit-field {
  display: grid;
  align-items: end;
  min-width: 0;
  gap: var(--space-2);
}
.audit-search { grid-template-columns: minmax(0, 1fr) auto; }
.audit-search.filtered { grid-template-columns: minmax(0, 1fr) auto auto; }
.audit-search > :first-child { max-width: 19rem; }
.audit-search > *, .filter-grid > * { min-width: 0; }
.filter-grid { grid-template-columns: repeat(4, minmax(0, 1fr)); }
.custom-time { grid-template-columns: repeat(2, minmax(0, 1fr)); }
.audit-field { grid-template-columns: minmax(0, 1fr); gap: var(--space-1); }
.filter-panel > .base-segmented { justify-self: start; flex-wrap: wrap; max-width: 100%; }
.audit-field, .audit-note {
  margin: 0;
  font-size: var(--text-xs);
  color: var(--color-text-secondary);
}
.audit-field input {
  box-sizing: border-box;
  min-width: 0;
  width: 100%;
  min-height: var(--control-height-md);
  padding-inline: var(--space-2);
  font: inherit;
  color: var(--color-text-primary);
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border-control);
  border-radius: var(--radius-md);
}

.audit-line,
.audit-chips,
.audit-stats,
.filter-footer {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-1-5);
}

.filter-footer button { margin-inline-start: auto; }
.audit-stats { justify-content: space-between; padding-bottom: var(--space-1); }
.audit-form { scroll-margin-block: 5rem; }
.audit-chips button {
  display: inline-flex;
  align-items: center;
  gap: var(--space-2);
  padding: var(--space-1-5) var(--space-2);
  max-width: 100%;
  border: 0;
  border-radius: var(--radius-md);
  background: var(--color-primary-subtle);
  color: var(--color-primary);
  font: inherit;
  font-size: var(--text-xs);
  text-align: start;
  overflow-wrap: anywhere;
  cursor: pointer;
}
.audit-chips button span { flex-shrink: 0; }
.audit-chips button:hover { box-shadow: inset 0 0 0 1px currentColor; }
.custom-time .audit-note { grid-column: 1 / -1; }
.audit-line [data-tone] { font-weight: var(--font-medium); }
[data-tone="success"] { color: var(--color-success-text); }
.audit-record {
  display: grid;
  width: 100%;
  grid-template-columns: minmax(0, 1.5fr) minmax(0, 1fr) auto;
  grid-template-areas: 'title subject time';
  align-items: center;
  gap: var(--space-1) var(--space-3);
  padding: var(--space-3) 0;
  min-width: 0;
  text-align: start;
  border: 0;
  background: none;
  font: inherit;
  font-size: var(--text-xs);
  line-height: 1.6;
  overflow-wrap: anywhere;
  color: var(--color-text-secondary);
  cursor: pointer;
}

.audit-row + .audit-row { border-top: 1px solid var(--color-border-subtle); }
.audit-line { grid-area: title; }
.audit-subject { grid-area: subject; }
.audit-record time { grid-area: time; font-variant-numeric: tabular-nums; }
.audit-record strong { color: var(--color-text-primary); font-weight: var(--font-semibold); font-size: var(--text-sm); }
.audit-record:hover strong { color: var(--color-primary); }
[data-tone="danger"], [role="alert"] { color: var(--color-danger-text); }
[data-tone="warning"] { color: var(--color-warning-text); }
[data-tone="info"] { color: var(--color-info-text); }

@container mcp (min-width: 471px) {
  .filter-panel { grid-template-columns: minmax(0, 1fr) auto; align-items: center; }
  .filter-panel > :not(.base-segmented, .filter-footer) { grid-column: 1 / -1; }
  .custom-time, .filter-panel > .custom-time + .filter-footer { grid-column: 1 / -1; }
  .filter-footer:has([role="alert"]) { grid-column: 1 / -1; }
}

@container mcp (max-width: 700px) {
  .filter-grid { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .audit-record {
    grid-template-columns: minmax(0, 1fr) auto;
    grid-template-areas: 'title title' 'subject time';
  }
}

@container mcp (max-width: 470px) {
  .audit-search > .btn { padding-inline: var(--space-1); }
  .audit-search > :first-child { max-width: none; }
  .custom-time { grid-template-columns: minmax(0, 1fr); }
  .filter-panel > .base-segmented { justify-self: stretch; }
  .filter-panel :deep(.base-segmented__item) { flex: 1 1 auto; padding-inline: var(--space-1); }
}
@container mcp (max-width: 395px) {
  .audit-search.filtered { grid-template-columns: 1fr auto; }
  .audit-search.filtered > :first-child { grid-column: 1 / -1; }
  .audit-search.filtered > .btn:first-of-type { justify-self: start; }
  .audit-record { grid-template-columns: minmax(0, 1fr) auto; }
  .audit-record time { max-width: 9rem; text-align: end; }
}
</style>
