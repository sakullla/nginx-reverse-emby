<template>
  <SectionCard
    :title="t('mcpCenter.audit.title')"
    :description="t('mcpCenter.audit.description')"
    data-testid="mcp-audit-panel"
  >
    <div class="mcp-audit">
      <BaseCallout v-if="settings && !settings.enabled" tone="info" compact>
        {{ t('mcpCenter.audit.disabledNote') }}
      </BaseCallout>

      <form class="mcp-audit__filters" @submit.prevent="submitSearch">
        <div class="mcp-audit__filter-grid">
          <div class="mcp-audit__field">
            <label class="mcp-audit__label">{{ t('mcpCenter.audit.clientLabel') }}</label>
            <BaseSelect
              :model-value="clientSelectValue"
              :options="clientOptions"
              size="sm"
              :aria-label="t('mcpCenter.audit.clientLabel')"
              data-testid="mcp-query-client_id-select"
              @update:model-value="onClientSelect"
            />
            <BaseInput
              v-if="manualClientMode"
              :model-value="filters.client_id"
              size="sm"
              mono
              :placeholder="t('mcpCenter.audit.manualClientPlaceholder')"
              data-testid="mcp-query-client_id"
              @update:model-value="updateFilter('client_id', $event)"
            />
          </div>

          <div class="mcp-audit__field">
            <label class="mcp-audit__label">{{ t('mcpCenter.audit.serviceIdLabel') }}</label>
            <BaseInput
              :model-value="filters.service_id"
              size="sm"
              mono
              :placeholder="t('mcpCenter.audit.serviceIdPlaceholder')"
              data-testid="mcp-query-service_id"
              @update:model-value="updateFilter('service_id', $event)"
            />
          </div>

          <div class="mcp-audit__field">
            <label class="mcp-audit__label">{{ t('mcpCenter.audit.operationIdLabel') }}</label>
            <BaseInput
              :model-value="filters.operation_id"
              size="sm"
              mono
              :placeholder="t('mcpCenter.audit.operationIdPlaceholder')"
              data-testid="mcp-query-operation_id"
              @update:model-value="updateFilter('operation_id', $event)"
            />
          </div>

          <div class="mcp-audit__field">
            <label class="mcp-audit__label">{{ t('mcpCenter.audit.actionLabel') }}</label>
            <BaseSelect
              :model-value="filters.action || ''"
              :options="actionOptions"
              size="sm"
              :aria-label="t('mcpCenter.audit.actionLabel')"
              data-testid="mcp-query-action"
              @update:model-value="updateFilter('action', $event)"
            />
          </div>

          <div class="mcp-audit__field">
            <label class="mcp-audit__label">{{ t('mcpCenter.audit.statusLabel') }}</label>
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

        <div class="mcp-audit__time-row">
          <div class="mcp-audit__time-presets">
            <span class="mcp-audit__label">{{ t('mcpCenter.audit.timeRangeLabel') }}</span>
            <BaseSegmented
              :model-value="timePreset"
              :options="timePresetOptions"
              size="sm"
              :aria-label="t('mcpCenter.audit.timeRangeLabel')"
              data-testid="mcp-audit-time-presets"
              @update:model-value="selectTimePreset"
            />
          </div>

          <div class="mcp-audit__filter-actions">
            <BaseButton type="button" size="sm" variant="ghost" :disabled="searching" @click="resetFilters">
              {{ t('mcpCenter.audit.resetBtn') }}
            </BaseButton>
            <BaseButton type="submit" size="sm" variant="secondary" :loading="searching" data-testid="mcp-audit-search">
              {{ t('mcpCenter.audit.searchBtn') }}
            </BaseButton>
          </div>
        </div>

        <div v-if="timePreset === 'custom'" class="mcp-audit__custom-time">
          <label class="mcp-audit__field">
            <span class="mcp-audit__label">{{ t('mcpCenter.audit.fromLabel') }}</span>
            <input
              class="mcp-audit__datetime"
              type="datetime-local"
              :value="filters.from || ''"
              data-testid="mcp-query-from"
              @input="updateFilter('from', $event.target.value)"
            />
          </label>
          <label class="mcp-audit__field">
            <span class="mcp-audit__label">{{ t('mcpCenter.audit.toLabel') }}</span>
            <input
              class="mcp-audit__datetime"
              type="datetime-local"
              :value="filters.to || ''"
              data-testid="mcp-query-to"
              @input="updateFilter('to', $event.target.value)"
            />
          </label>
        </div>
      </form>

      <BaseCallout v-if="validationError || error" tone="danger" compact live>
        {{ validationError || error }}
      </BaseCallout>

      <div class="mcp-audit__bar">
        <span class="mcp-audit__summary">
          {{ t('mcpCenter.audit.totalResults', { total }) }} · {{ t('mcpCenter.audit.pageInfo', { page, totalPages }) }}
        </span>
        <div class="mcp-audit__pager">
          <BaseButton
            size="sm"
            variant="ghost"
            :disabled="page <= 1 || searching"
            data-testid="mcp-audit-prev"
            @click="$emit('page', page - 1)"
          >
            {{ t('mcpCenter.audit.prev') }}
          </BaseButton>
          <BaseButton
            size="sm"
            variant="ghost"
            :disabled="page >= totalPages || searching"
            data-testid="mcp-audit-next"
            @click="$emit('page', page + 1)"
          >
            {{ t('mcpCenter.audit.next') }}
          </BaseButton>
        </div>
      </div>

      <div v-if="records.length" class="mcp-audit__list">
        <article
          v-for="item in records"
          :key="item.id || `${item.created_at}-${item.client_id}-${item.tool}`"
          class="mcp-audit__row"
          :data-testid="'mcp-audit-row-' + (item.id || item.receipt_id || item.action)"
        >
          <div class="mcp-audit__row-main" role="button" tabindex="0" @click="selectedRecord = item" @keydown.enter="selectedRecord = item" @keydown.space.prevent="selectedRecord = item">
            <div class="mcp-audit__row-head">
              <code class="mcp-audit__tool">{{ item.tool || item.action }}</code>
              <BaseBadge :tone="statusTone(item.status)" dot size="sm">{{ item.status || '—' }}</BaseBadge>
              <BaseBadge v-if="item.decision" :tone="item.decision === 'denied' ? 'danger' : 'neutral'" size="sm">
                {{ item.decision }}
              </BaseBadge>
              <span class="mcp-audit__time">{{ formatDate(item.created_at) }}</span>
            </div>

            <div class="mcp-audit__row-meta">
              <span v-if="item.client_id">{{ formatClient(item.client_id) }}</span>
              <span v-if="item.actor_id">{{ item.actor_id }}</span>
              <code v-if="item.receipt_id">{{ item.receipt_id }}</code>
              <code v-else-if="item.operation_id">{{ item.operation_id }}</code>
              <span v-if="item.fields">{{ item.fields }}</span>
            </div>

            <div v-if="item.before || item.after" class="mcp-audit__diff-inline">
              <code>{{ item.before || '—' }} → {{ item.after || '—' }}</code>
            </div>
          </div>

          <div class="mcp-audit__row-actions">
            <BaseButton
              size="sm"
              variant="secondary"
              data-testid="mcp-audit-inspect"
              @click="selectedRecord = item"
            >
              {{ t('mcpCenter.audit.viewDetail') }}
            </BaseButton>
            <BaseButton
              v-if="item.service_id"
              size="sm"
              variant="ghost"
              :to="{ name: 'service-detail', params: { id: String(item.service_id) }, query: { tab: 'history' } }"
            >
              #{{ item.service_id }} · {{ t('mcpCenter.audit.restoreShort') }}
            </BaseButton>
          </div>
        </article>
      </div>
      <EmptyState v-else :title="t('mcpCenter.audit.empty')" compact />
    </div>

    <McpAuditDetailDrawer
      :record="selectedRecord"
      :client-name-map="clientNameMap"
      @close="selectedRecord = null"
    />
  </SectionCard>
</template>

<script setup>
import { computed, ref, watch } from 'vue'
import { BaseBadge, BaseButton, BaseCallout, BaseInput, BaseSegmented, BaseSelect, EmptyState, SectionCard } from '../base'
import { useI18n } from '../../i18n'
import { ACTION_KEYS, AUDIT_ADMIN_ACTION_KEYS, AUDIT_STATUS_KEYS, auditStatusTone, localTime } from '../settings/mcpModel'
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
const timePreset = ref('all')
const manualClientSelected = ref(false)
const validationError = ref('')
const selectedRecord = ref(null)

const totalPages = computed(() => Math.max(1, Math.ceil((props.total || 0) / props.pageSize)))

const clientNameMap = computed(() => {
  const map = {}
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
    return
  }
  manualClientSelected.value = false
  emit('update:filters', { ...props.filters, client_id: value })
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
  if (current.from && current.to && new Date(current.from) > new Date(current.to)) {
    return t('mcpCenter.errors.invalidAuditTimeRange')
  }
  return ''
}

function submitSearch() {
  validationError.value = validateFilters(props.filters)
  if (validationError.value) return
  emit('search', props.filters)
}

function resetFilters() {
  validationError.value = ''
  timePreset.value = 'all'
  manualClientSelected.value = false
  emit('reset')
}

function formatClient(clientId) {
  const name = clientNameMap.value[clientId]
  return name ? `${name} (${clientId})` : clientId
}

function formatDate(iso) {
  if (!iso) return '—'
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return '—'
  return d.toLocaleString(locale.value === 'en-US' ? 'en-US' : 'zh-CN')
}

function statusTone(status) {
  return auditStatusTone(status)
}
</script>

<style scoped>
.mcp-audit {
  display: grid;
  gap: var(--space-4);
  min-width: 0;
}

.mcp-audit__filters {
  display: grid;
  gap: var(--space-3);
  padding: var(--space-3-5);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
  min-width: 0;
}

.mcp-audit__filter-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(100%, 175px), 1fr));
  gap: var(--space-2-5);
  align-items: start;
  min-width: 0;
}

.mcp-audit__field {
  display: grid;
  gap: var(--space-1);
  min-width: 0;
}

.mcp-audit__field :deep(.base-select) {
  width: 100%;
}

.mcp-audit__label {
  font-size: var(--text-2xs);
  font-weight: var(--font-medium);
  color: var(--color-text-tertiary);
}

.mcp-audit__time-row {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-3);
  padding-top: var(--space-2-5);
  border-top: 1px solid var(--color-border-subtle);
  min-width: 0;
}

.mcp-audit__time-presets {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-2);
  min-width: 0;
}

.mcp-audit__time-presets :deep(.base-segmented) {
  flex-wrap: wrap;
  overflow-x: visible;
}

.mcp-audit__filter-actions {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-2);
}

.mcp-audit__custom-time {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(100%, 210px), 1fr));
  gap: var(--space-2-5);
}

.mcp-audit__datetime {
  width: 100%;
  min-width: 0;
  min-height: var(--control-height-sm);
  padding: var(--space-1) var(--space-2-5);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-md);
  background: var(--color-bg-surface);
  color: var(--color-text-primary);
  font-family: inherit;
  font-size: var(--text-xs);
  box-sizing: border-box;
}

.mcp-audit__datetime:focus {
  outline: none;
  border-color: var(--color-primary);
  box-shadow: var(--shadow-focus);
}

.mcp-audit__bar {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2);
}

.mcp-audit__summary {
  font-size: var(--text-xs);
  color: var(--color-text-secondary);
  font-variant-numeric: tabular-nums;
}

.mcp-audit__pager {
  display: flex;
  align-items: center;
  gap: var(--space-1);
}

.mcp-audit__list {
  display: grid;
  gap: var(--space-2);
  min-width: 0;
}

.mcp-audit__row {
  display: flex;
  flex-wrap: wrap;
  align-items: flex-start;
  justify-content: space-between;
  gap: var(--space-3);
  padding: var(--space-3);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
  border: 1px solid transparent;
  transition: border-color var(--duration-fast) var(--ease-default);
  min-width: 0;
}

.mcp-audit__row:hover {
  border-color: var(--color-border-default);
}

.mcp-audit__row-main {
  flex: 1 1 280px;
  display: grid;
  gap: var(--space-1-5);
  min-width: 0;
  cursor: pointer;
}

.mcp-audit__row-main:focus-visible {
  outline: none;
  border-radius: var(--radius-sm);
  box-shadow: var(--shadow-focus);
}

.mcp-audit__row-head {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-2);
  min-width: 0;
}

.mcp-audit__tool {
  font-family: var(--font-mono);
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
}

.mcp-audit__time {
  font-size: var(--text-2xs);
  color: var(--color-text-tertiary);
  font-variant-numeric: tabular-nums;
}

.mcp-audit__row-meta {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-2);
  font-size: var(--text-xs);
  color: var(--color-text-secondary);
  overflow-wrap: anywhere;
}

.mcp-audit__row-meta code {
  font-family: var(--font-mono);
  font-size: var(--text-2xs);
  color: var(--color-text-tertiary);
}

.mcp-audit__diff-inline {
  font-size: var(--text-2xs);
  color: var(--color-text-secondary);
  overflow-wrap: anywhere;
}

.mcp-audit__diff-inline code {
  font-family: var(--font-mono);
}

.mcp-audit__row-actions {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-1-5);
  flex-shrink: 0;
}

@media (max-width: 640px) {
  .mcp-audit__time-presets {
    width: 100%;
  }

  .mcp-audit__time-presets :deep(.base-segmented) {
    display: flex;
    width: 100%;
  }

  .mcp-audit__time-presets :deep(.base-segmented__item) {
    flex: 1 1 auto;
  }
}
</style>
