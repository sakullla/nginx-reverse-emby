<template>
  <div class="mcp-audit" data-testid="mcp-audit-panel">
    <p v-if="settings && !settings.enabled" class="audit-note">{{ t('mcpCenter.audit.disabledNote') }}</p>
    <form class="audit-form" novalidate @submit.prevent="submitSearch">
      <div class="audit-search">
        <BaseSelect
          :model-value="clientSelectValue"
          :options="clientOptions"
          :aria-label="t('mcpCenter.audit.clientLabel')"
          data-testid="mcp-query-client_id-select"
          @update:model-value="onClientSelect"
        />
        <BaseInput
          :model-value="filters.operation_id"
          input-type="search"
          :aria-label="t('mcpCenter.audit.operationIdLabel')"
          :placeholder="t('mcpCenter.audit.operationIdLabel')"
          data-testid="mcp-query-operation_id"
          @update:model-value="updateFilter('operation_id', $event)"
        />
        <BaseButton
          variant="ghost"
          :aria-expanded="advanced"
          data-testid="mcp-audit-filter-toggle"
          @click="advanced = !advanced"
        >
          <span class="i-ph-funnel" aria-hidden="true"></span>
          {{ t('mcpCenter.audit.filters') }}
          <span v-if="extraCount">({{ extraCount }})</span>
        </BaseButton>
        <BaseButton type="submit" variant="secondary" :loading="searching" data-testid="mcp-audit-search">
          {{ t('mcpCenter.audit.searchBtn') }}
        </BaseButton>
      </div>
      <BaseInput
        v-if="manualClientMode"
        :model-value="filters.client_id"
        :aria-label="t('mcpCenter.audit.manualClientOption')"
        :placeholder="t('mcpCenter.audit.manualClientPlaceholder')"
        mono
        data-testid="mcp-query-client_id"
        @update:model-value="updateFilter('client_id', $event)"
      />
      <div v-show="advanced" class="filter-panel">
        <div class="filter-grid">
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
          <label v-for="field in ['from', 'to']" :key="field" class="audit-field">
            {{ t('mcpCenter.audit.' + field + 'Label') }}
            <input
              type="datetime-local"
              :value="filters[field] || ''"
              :data-testid="'mcp-query-' + field"
              @input="updateFilter(field, $event.target.value)"
            >
          </label>
        </div>
      </div>
      <div v-if="hasFilters || advanced" class="filter-footer">
        <span v-if="validationError" role="alert">{{ validationError }}</span>
        <BaseButton size="sm" variant="ghost" data-testid="mcp-audit-reset" @click="resetFilters">{{ t('mcpCenter.audit.resetBtn') }}</BaseButton>
      </div>
    </form>

    <div v-if="error" class="audit-error" role="alert">
      {{ error }}
      <BaseButton size="sm" variant="ghost" :loading="searching" @click="submitSearch">{{ t('common.retry') }}</BaseButton>
    </div>
    <SkeletonList v-else-if="searching" :count="3" />
    <div v-else-if="records.length" class="audit-rows">
      <article
        v-for="item in records"
        :key="item.id || [item.created_at, item.client_id, item.tool].join('-')"
        class="audit-row"
        :data-testid="'mcp-audit-row-' + (item.id || item.receipt_id || item.action)"
      >
        <button type="button" class="audit-record" data-testid="mcp-audit-inspect" @click="selectedRecord = item">
          <span class="audit-line">
            <strong>{{ item.tool || actionLabel(item.action) }}</strong>
            <span :data-tone="auditStatusTone(item.status)" :title="item.status">{{ auditStatusLabel(item.status, t) }}</span>
            <span v-if="item.decision === 'denied' && item.status !== 'permission_denied'" data-tone="danger">
              {{ t('mcpCenter.audit.denied') }}
            </span>
          </span>
          <span class="audit-subject">
            {{ [clientNameMap[item.client_id] || item.client_id, item.actor_id].filter(Boolean).join(' · ') }}
          </span>
          <time :datetime="item.created_at">{{ formatDate(item.created_at) }}</time>
          <span class="i-ph-caret-right" aria-hidden="true"></span>
        </button>
        <BaseButton
          v-if="item.service_id"
          size="sm"
          variant="ghost"
          :to="{ name: 'service-detail', params: { id: String(item.service_id) }, query: { tab: 'history' } }"
          :title="t('mcpCenter.audit.restoreShort')"
        >
          #{{ item.service_id }}
          <span class="i-ph-arrow-up-right" aria-hidden="true"></span>
        </BaseButton>
      </article>
    </div>
    <p v-else class="audit-note" role="status">{{ t('mcpCenter.audit.empty') }}</p>

    <div v-if="totalPages > 1 && !error" class="audit-pager">
      <span>{{ t('mcpCenter.audit.totalResults', { total }) }} · {{ t('mcpCenter.audit.pageInfo', { page, totalPages }) }}</span>
      <BaseButton size="sm" variant="ghost" :disabled="page <= 1 || searching" data-testid="mcp-audit-prev" @click="$emit('page', page - 1)">
        {{ t('mcpCenter.audit.prev') }}
      </BaseButton>
      <BaseButton size="sm" variant="ghost" :disabled="page >= totalPages || searching" data-testid="mcp-audit-next" @click="$emit('page', page + 1)">
        {{ t('mcpCenter.audit.next') }}
      </BaseButton>
    </div>
    <McpAuditDetailDrawer
      :record="selectedRecord"
      :client-name-map="clientNameMap"
      @close="selectedRecord = null"
    />
  </div>
</template>

<script setup>
import { computed, ref, watch } from 'vue'
import { BaseButton, BaseInput, BaseSegmented, BaseSelect, SkeletonList } from '../base'
import { useI18n } from '../../i18n'
import { ACTION_KEYS, AUDIT_ADMIN_ACTION_KEYS, AUDIT_STATUS_KEYS, auditStatusLabel, auditStatusTone, localTime } from '../settings/mcpModel'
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

const emit = defineEmits(['update:filters', 'search', 'page', 'reset'])

const { t, locale } = useI18n()
const advanced = ref(false)
const extraCount = computed(() => {
  const filters = props.filters
  return [filters.service_id, filters.action, filters.status, filters.from || filters.to].filter(Boolean).length
})
const hasFilters = computed(() => Object.values(props.filters).some(Boolean) || manualClientSelected.value)
const timePreset = ref('all')
const manualClientSelected = ref(false)
const validationError = ref('')
const selectedRecord = ref(null)

const totalPages = computed(() => Math.max(1, Math.ceil((props.total || 0) / props.pageSize)))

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
  ...props.clients.map((client) => ({
    value: client.id,
    label: `${client.name} (${client.id})`
  })),
  { value: MANUAL_CLIENT, label: t('mcpCenter.audit.manualClientOption') }
])

const actionOptions = computed(() => [
  { value: '', label: t('mcpCenter.audit.allActions') },
  ...ACTION_KEYS.map((key) => ({
    value: key,
    label: `${key} · ${t(`mcpCenter.actions.${key}`)}`
  })),
  ...AUDIT_ADMIN_ACTION_KEYS.map((key) => ({
    value: key,
    label: `${key} · ${t(`mcpCenter.audit.adminActions.${key}`)}`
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

function updateFilter(key, value) {
  validationError.value = ''
  emit('update:filters', { ...props.filters, [key]: value })
}

function onClientSelect(value) {
  validationError.value = ''
  if (value === MANUAL_CLIENT) {
    manualClientSelected.value = true
    emit('update:filters', { ...props.filters, client_id: '' })
    return
  }
  manualClientSelected.value = false
  const next = { ...props.filters, client_id: value }
  emit('update:filters', next)
  validationError.value = validateFilters(next)
  if (validationError.value) advanced.value = true
  else emit('search', next)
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
  if (preset === 'h1') next.from = localTime(new Date(now - 3600 * 1000).toISOString())
  else if (preset === 'h24') next.from = localTime(new Date(now - 24 * 3600 * 1000).toISOString())
  else if (preset === 'd7') next.from = localTime(new Date(now - 7 * 24 * 3600 * 1000).toISOString())
  const err = validateFilters(next)
  if (err) {
    validationError.value = err
    return
  }
  timePreset.value = preset
  emit('update:filters', next)
  emit('search', next)
}

function validateFilters(current) {
  const sid = String(current.service_id || '').trim()
  if (sid && (!/^[1-9]\d*$/.test(sid) || !Number.isSafeInteger(Number(sid)))) {
    return t('mcpCenter.errors.invalidAuditServiceId')
  }
  if ([current.from, current.to].some(value => value && !Number.isFinite(Date.parse(value)))) {
    return t('mcpCenter.errors.invalidAuditDate')
  }
  if (current.from && current.to && new Date(current.from) > new Date(current.to)) {
    return t('mcpCenter.errors.invalidAuditTimeRange')
  }
  return ''
}

function submitSearch() {
  validationError.value = validateFilters(props.filters)
  if (validationError.value) {
    advanced.value = true
    return
  }
  emit('search', props.filters)
}

function resetFilters() {
  validationError.value = ''
  timePreset.value = 'all'
  manualClientSelected.value = false
  emit('reset')
}

function formatDate(iso) {
  if (!iso) return '—'
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return '—'
  return d.toLocaleString(locale.value === 'en-US' ? 'en-US' : 'zh-CN')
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

.filter-panel {
  padding: var(--space-3-5);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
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
.audit-search { grid-template-columns: minmax(0, 1fr) minmax(0, 1fr) auto auto; }
.audit-search > *, .filter-grid > * { min-width: 0; }
.filter-grid { grid-template-columns: repeat(3, minmax(0, 1fr)); }
.custom-time { grid-template-columns: repeat(2, minmax(0, 1fr)); }
.audit-field { grid-template-columns: minmax(0, 1fr); gap: var(--space-1); }
.filter-panel > .base-segmented { justify-self: start; flex-wrap: wrap; max-width: 100%; }
.audit-field, .audit-note, .audit-pager {
  margin: 0;
  font-size: var(--text-xs);
  color: var(--color-text-secondary);
}
.audit-field input {
  min-width: 0;
  width: 100%;
  min-height: var(--control-height-md);
  padding-inline: var(--space-2);
  font: inherit;
  color: var(--color-text-primary);
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-md);
}

.audit-line,
.audit-pager,
.filter-footer {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-1-5);
}

.filter-footer button { margin-inline-start: auto; }
.audit-pager span { margin-inline-end: auto; }
.audit-row {
  display: flex;
  gap: var(--space-2);
  align-items: center;
  border-top: 1px solid var(--color-border-subtle);
}

.audit-record {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto auto;
  grid-template-areas: 'title time arrow' 'subject time arrow';
  align-items: center;
  gap: var(--space-1) var(--space-3);
  padding: var(--space-3) 0;
  flex: 1;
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

.audit-line { grid-area: title; }
.audit-subject { grid-area: subject; }
.audit-record time { grid-area: time; font-variant-numeric: tabular-nums; }
.audit-record .i-ph-caret-right { grid-area: arrow; }
.audit-record strong { color: var(--color-text-primary); font-weight: var(--font-semibold); font-size: var(--text-sm); }
.audit-record:hover strong { color: var(--color-primary); }
[data-tone="danger"], [role="alert"] { color: var(--color-danger-text); }
[data-tone="warning"] { color: var(--color-warning-text); }
[data-tone="success"] { color: var(--color-success-text); }

@container mcp (max-width: 630px) {
  .audit-search { grid-template-columns: minmax(0, 1fr) auto; }
  .audit-search > :nth-child(2) { grid-row: 2; }
  .filter-grid { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .filter-grid > :first-child { grid-column: 1 / -1; }
  .audit-record {
    grid-template-columns: minmax(0, 1fr) auto;
    grid-template-areas: 'title arrow' 'subject arrow' 'time arrow';
  }
}

@container mcp (max-width: 470px) {
  .custom-time { grid-template-columns: minmax(0, 1fr); }
}
</style>
