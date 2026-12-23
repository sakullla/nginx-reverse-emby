<template>
  <section
    class="logs-panel"
    :class="{ 'logs-panel--embedded': embedded }"
    data-testid="logs-panel-runtime"
  >
    <!-- Filter Toolbar -->
    <FilterToolbar
      class="logs-filter-toolbar"
      :search="runtimeFilter.q"
      :search-placeholder="t('logs.runtimeKeywordPlaceholder')"
      :search-label="t('logs.keywordLabel')"
      :chips="runtimeChips"
      :filter-title="t('logs.filtersTitle')"
      @update:search="handleRuntimeSearch"
      @remove-chip="removeRuntimeChip"
      @clear-all="resetRuntimeFilters"
    >
      <template #filters>
        <div class="logs-pill-group" role="group" :aria-label="t('logs.levelLabel')" data-testid="runtime-filter-level">
          <span class="logs-pill-group__label">{{ t('logs.levelLabel') }}</span>
          <div class="logs-pill-group__items">
            <button
              v-for="pill in runtimeLevelPills"
              :key="pill.key"
              type="button"
              class="logs-pill"
              :class="[
                pill.tone ? `logs-pill--${pill.tone}` : null,
                { 'logs-pill--active': runtimeFilter.level === pill.value }
              ]"
              :aria-pressed="runtimeFilter.level === pill.value ? 'true' : 'false'"
              :data-testid="`runtime-level-pill-${pill.key}`"
              @click="selectRuntimeLevel(pill.value)"
            >
              {{ pill.label }}
            </button>
          </div>
        </div>

        <div class="logs-pill-group" role="group" :aria-label="t('logs.timeRangeLabel')" data-testid="runtime-filter-time-range">
          <span class="logs-pill-group__label">{{ t('logs.timeRangeLabel') }}</span>
          <div class="logs-pill-group__items">
            <button
              v-for="pill in timeRangePills"
              :key="pill.key"
              type="button"
              class="logs-pill"
              :class="{ 'logs-pill--active': runtimeFilter.timeRange === pill.value }"
              :aria-pressed="runtimeFilter.timeRange === pill.value ? 'true' : 'false'"
              :data-testid="`runtime-time-pill-${pill.key}`"
              @click="selectRuntimeTimeRange(pill.value)"
            >
              {{ pill.label }}
            </button>
          </div>
        </div>

        <form v-if="runtimeFilter.timeRange === 'custom'" class="logs-custom-time" @submit.prevent="loadRuntimeLogs()">
          <label class="logs-filter-field">
            <span class="logs-field__label">{{ t('logs.startTime') }}</span>
            <input
              v-model="runtimeFilter.since"
              type="datetime-local"
              class="logs-text-input"
              data-testid="runtime-filter-since"
            />
          </label>
          <label class="logs-filter-field">
            <span class="logs-field__label">{{ t('logs.endTime') }}</span>
            <input
              v-model="runtimeFilter.until"
              type="datetime-local"
              class="logs-text-input"
              data-testid="runtime-filter-until"
            />
          </label>
          <BaseButton type="submit" variant="secondary" size="sm" :disabled="runtimeLoading">
            {{ t('logs.applyCustomTime') }}
          </BaseButton>
        </form>
      </template>

      <template #actions>
        <div class="logs-agent-select">
          <NodePicker
            v-if="nodePicker"
            class="logs-agent-select__picker"
            kind="logs_node"
            :model-value="agentId"
            :aria-label="t('logs.agentLabel')"
            :placeholder="t('logs.pickNode')"
            :clearable="false"
            data-testid="runtime-filter-agent"
            @update:model-value="handleAgentChange"
          />
          <BaseSelect
            v-else
            :model-value="agentId"
            :options="serviceNodeOptions"
            :aria-label="t('logs.agentLabel')"
            :placeholder="t('logs.noAgents')"
            :disabled="!agents.length"
            data-testid="runtime-filter-agent"
            @update:model-value="handleAgentChange"
          />
          <StatusPill
            v-if="selectedAgent"
            :status="selectedAgentOnline ? 'online' : 'offline'"
            :label="selectedAgentOnline ? t('common.online') : t('common.offline')"
            size="sm"
            data-testid="runtime-agent-status"
          />
        </div>
        <BaseButton
          v-if="hasRuntimeFilters"
          type="button"
          variant="ghost"
          :disabled="runtimeLoading"
          data-testid="runtime-reset-filters-btn"
          @click="resetRuntimeFilters"
        >
          {{ t('logs.resetFilters') }}
        </BaseButton>
        <BaseButton
          type="button"
          variant="secondary"
          :loading="runtimeLoading"
          :aria-label="t('common.refresh')"
          :title="t('common.refresh')"
          data-testid="runtime-refresh-btn"
          @click="loadRuntimeLogs()"
        >
          <span class="i-ph-arrow-clockwise" aria-hidden="true"></span>
        </BaseButton>
      </template>
    </FilterToolbar>

    <!-- Summary Metrics -->
    <dl class="logs-metrics" data-testid="logs-metrics-strip">
      <div class="logs-metric">
        <dt class="logs-metric__label">{{ t('logs.metricTotal') }}</dt>
        <dd class="logs-metric__value logs-mono">{{ runtimeEntries.length }}</dd>
      </div>
      <div class="logs-metric" :class="{ 'logs-metric--danger': runtimeErrorCount > 0 }">
        <dt class="logs-metric__label">{{ t('logs.levelError') }}</dt>
        <dd class="logs-metric__value logs-mono">{{ runtimeErrorCount }}</dd>
      </div>
      <div class="logs-metric" :class="{ 'logs-metric--warn': runtimeWarnCount > 0 }">
        <dt class="logs-metric__label">{{ t('logs.metricWarnings') }}</dt>
        <dd class="logs-metric__value logs-mono">{{ runtimeWarnCount }}</dd>
      </div>
      <div class="logs-metric">
        <dt class="logs-metric__label">{{ t('logs.metricShown') }}</dt>
        <dd class="logs-metric__value logs-mono">{{ pagedRuntimeEntries.length }} / {{ runtimeEntries.length }}</dd>
      </div>
    </dl>

    <p v-if="runtimeEntries.length" class="logs-window-hint" data-testid="runtime-window-hint">
      {{ t('logs.windowHint', { count: LOG_WINDOW_LIMIT }) }}
    </p>

    <!-- Runtime Banners -->
    <BaseCallout
      v-if="runtimeOfflineNotice"
      tone="warning"
      live
      compact
      data-testid="logs-agent-offline"
    >
      <strong>{{ t('logs.offlinePrefix') }}</strong>{{ runtimeOfflineNotice }}
    </BaseCallout>

    <BaseCallout
      v-else-if="effectiveRuntimeError"
      tone="danger"
      live
      compact
      data-testid="logs-runtime-error"
    >
      <span>{{ effectiveRuntimeError }}</span>
      <template #actions>
        <BaseButton
          type="button"
          variant="secondary"
          size="sm"
          :disabled="runtimeLoading"
          data-testid="runtime-retry-btn"
          @click="handleRetry"
        >
          {{ t('common.retry') }}
        </BaseButton>
      </template>
    </BaseCallout>

    <BaseCallout
      v-if="runtimeTruncated && runtimeEntries.length > 0"
      tone="info"
      live
      compact
    >
      {{ t('logs.truncatedHint', { count: runtimeEntries.length }) }}
    </BaseCallout>

    <!-- Runtime Desktop Table -->
    <div class="logs-table-wrap">
      <table class="logs-table logs-table--runtime" data-testid="runtime-logs-table">
        <colgroup>
          <col class="logs-col--runtime-time" />
          <col class="logs-col--runtime-level" />
          <col class="logs-col--runtime-source" />
          <col class="logs-col--runtime-message" />
        </colgroup>
        <thead>
          <tr>
            <th>{{ t('logs.colTime') }}</th>
            <th>{{ t('logs.colLevel') }}</th>
            <th>{{ t('logs.colSource') }}</th>
            <th>{{ t('logs.colMessage') }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-if="runtimeLoading && !pagedRuntimeEntries.length">
            <td colspan="4" class="logs-empty">{{ t('logs.loadingLogs') }}</td>
          </tr>
          <tr v-else-if="!runtimeLoading && !pagedRuntimeEntries.length">
            <td colspan="4" class="logs-empty">
              <div class="logs-empty-state">
                <span class="logs-empty-state__icon" aria-hidden="true">
                  <span :class="hasRuntimeFilters ? 'i-ph-magnifying-glass' : 'i-ph-terminal-window'"></span>
                </span>
                <span class="logs-empty-state__title">{{ hasRuntimeFilters ? t('logs.emptyRuntimeFiltered') : t('logs.emptyRuntime') }}</span>
                <p class="logs-empty-state__hint">{{ hasRuntimeFilters ? t('logs.emptyFilteredHint') : t('logs.emptyRuntimeHint') }}</p>
                <BaseButton
                  v-if="hasRuntimeFilters"
                  type="button"
                  variant="secondary"
                  size="sm"
                  data-testid="runtime-empty-clear-filters-btn"
                  @click="resetRuntimeFilters"
                >
                  {{ t('logs.clearFiltersBtn') }}
                </BaseButton>
              </div>
            </td>
          </tr>
          <tr
            v-for="(entry, idx) in pagedRuntimeEntries"
            :key="`${entry.timestamp}-${idx}`"
            class="logs-row"
            tabindex="0"
            :title="t('logs.inspectHint')"
            data-testid="runtime-log-row"
            @click="handleInspect(entry)"
            @keydown.enter="handleRowKeydown($event, entry)"
            @keydown.space="handleRowKeydown($event, entry)"
          >
            <td class="logs-mono logs-time-cell logs-ellipsis" :title="formatLogTime(entry.timestamp, locale)">
              {{ formatLogTime(entry.timestamp, locale) }}
            </td>
            <td class="logs-nowrap">
              <BaseBadge :tone="runtimeLevelTone(entry.level)" size="sm" mono>
                {{ (entry.level || 'info').toUpperCase() }}
              </BaseBadge>
            </td>
            <td class="logs-mono logs-source-cell logs-ellipsis" :title="entry.source || ''">
              {{ entry.source || '—' }}
            </td>
            <td class="logs-message-cell">
              <span class="logs-mono logs-message-text">{{ entry.message || '—' }}</span>
            </td>
          </tr>
        </tbody>
      </table>
    </div>

    <!-- Runtime Mobile Card List -->
    <div class="logs-card-list" data-testid="runtime-logs-cards">
      <div v-if="runtimeLoading && !pagedRuntimeEntries.length" class="logs-empty-card">
        {{ t('logs.loadingLogs') }}
      </div>
      <div v-else-if="!runtimeLoading && !pagedRuntimeEntries.length" class="logs-empty-card">
        <div class="logs-empty-state">
          <span class="logs-empty-state__icon" aria-hidden="true">
            <span :class="hasRuntimeFilters ? 'i-ph-magnifying-glass' : 'i-ph-terminal-window'"></span>
          </span>
          <span class="logs-empty-state__title">{{ hasRuntimeFilters ? t('logs.emptyRuntimeFiltered') : t('logs.emptyRuntime') }}</span>
          <p class="logs-empty-state__hint">{{ hasRuntimeFilters ? t('logs.emptyFilteredHint') : t('logs.emptyRuntimeHint') }}</p>
          <BaseButton
            v-if="hasRuntimeFilters"
            type="button"
            variant="secondary"
            size="sm"
            data-testid="runtime-card-empty-clear-filters-btn"
            @click="resetRuntimeFilters"
          >
            {{ t('logs.clearFiltersBtn') }}
          </BaseButton>
        </div>
      </div>
      <article
        v-for="(entry, idx) in pagedRuntimeEntries"
        :key="`rt-card-${entry.timestamp}-${idx}`"
        class="logs-card"
        tabindex="0"
        data-testid="runtime-log-card"
        @click="handleInspect(entry)"
        @keydown.enter="handleRowKeydown($event, entry)"
        @keydown.space="handleRowKeydown($event, entry)"
      >
        <div class="logs-card__top">
          <div class="logs-card__badges">
            <BaseBadge :tone="runtimeLevelTone(entry.level)" size="sm" mono>
              {{ (entry.level || 'info').toUpperCase() }}
            </BaseBadge>
            <span v-if="entry.source" class="logs-mono logs-card__source">{{ entry.source }}</span>
          </div>
          <span class="logs-mono logs-card__time">{{ formatLogTime(entry.timestamp, locale) }}</span>
        </div>
        <div class="logs-card__main logs-mono logs-message-text">{{ entry.message || '—' }}</div>
      </article>
    </div>

    <!-- Runtime Pagination -->
    <div v-if="runtimeEntries.length > 0" class="logs-pagination" data-testid="runtime-pagination">
      <span class="logs-pagination__info">
        {{ t('logs.paginationSummary', { total: runtimeEntries.length, page: runtimePage, totalPages: runtimeTotalPages }) }}
      </span>
      <div class="logs-pagination__controls">
        <div class="logs-pagination__size">
          <span>{{ t('logs.pageSizeLabel') }}</span>
          <BaseSelect
            :model-value="runtimePageSize"
            :options="CLIENT_PAGE_SIZE_OPTIONS"
            size="sm"
            :aria-label="t('logs.pageSizeLabel')"
            :placeholder="String(runtimePageSize)"
            data-testid="runtime-page-size"
            @update:model-value="handleRuntimePageSizeChange"
          />
        </div>
        <BaseButton variant="secondary" size="sm" :disabled="runtimePage <= 1" data-testid="runtime-first-btn" @click="runtimePage = 1">
          {{ t('logs.firstPage') }}
        </BaseButton>
        <BaseButton variant="secondary" size="sm" :disabled="runtimePage <= 1" data-testid="runtime-prev-btn" @click="runtimePage = Math.max(1, runtimePage - 1)">
          {{ t('logs.prevPage') }}
        </BaseButton>
        <BaseButton variant="secondary" size="sm" :disabled="runtimePage >= runtimeTotalPages" data-testid="runtime-next-btn" @click="runtimePage = Math.min(runtimeTotalPages, runtimePage + 1)">
          {{ t('logs.nextPage') }}
        </BaseButton>
        <BaseButton variant="secondary" size="sm" :disabled="runtimePage >= runtimeTotalPages" data-testid="runtime-last-btn" @click="runtimePage = runtimeTotalPages">
          {{ t('logs.lastPage') }}
        </BaseButton>
      </div>
    </div>

    <LogDetailDrawer
      v-if="manageDrawer"
      v-model="localDrawerOpen"
      kind="runtime"
      :entry="localDrawerEntry"
      :agent-name="detailAgentName"
    />
  </section>
</template>

<script setup>
import { computed, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import BaseBadge from '../base/BaseBadge.vue'
import BaseButton from '../base/BaseButton.vue'
import BaseCallout from '../base/BaseCallout.vue'
import BaseSelect from '../base/BaseSelect.vue'
import NodePicker from '../pickers/NodePicker.vue'
import FilterToolbar from '../base/FilterToolbar.vue'
import StatusPill from '../base/StatusPill.vue'
import LogDetailDrawer from './LogDetailDrawer.vue'
import * as logsApi from '../../api/logs'
import { useI18n } from '../../i18n'
import {
  CLIENT_PAGE_SIZE_OPTIONS,
  formatLogTime,
  isAgentOnline,
  isAgentReachable,
  isInteractiveEventTarget,
  logFilterChip,
  resolveTimeWindow,
  LOG_WINDOW_LIMIT,
  runtimeLevelTone,
  safeApiFn
} from './logHelpers.js'

const { locale, t } = useI18n()

const props = defineProps({
  agents: { type: Array, default: () => [] },
  agentsError: { type: String, default: '' },
  agentId: { type: String, default: '' },
  // Pick from every node with NodePicker (Logs page); otherwise `agents` is a
  // short fixed list offered as a select.
  nodePicker: { type: Boolean, default: false },
  embedded: { type: Boolean, default: false },
  manageDrawer: { type: Boolean, default: true }
})

const emit = defineEmits(['update:agentId', 'retry-agents', 'inspect', 'poll-pause'])

let runtimeRequestSeq = 0

const runtimeFilter = reactive({
  level: '',
  timeRange: '',
  since: '',
  until: '',
  q: ''
})

const runtimeEntries = ref([])
const runtimeTruncated = ref(false)
const runtimePage = ref(1)
const runtimePageSize = ref(50)
const runtimeLoading = ref(false)
const runtimeError = ref('')
const runtimeOfflineNotice = ref('')

const localDrawerOpen = ref(false)
const localDrawerEntry = ref(null)

const selectedAgent = computed(() => props.agents.find((a) => a.id === props.agentId) || null)
const selectedAgentOnline = computed(() => Boolean(selectedAgent.value && isAgentReachable(selectedAgent.value)))
const effectiveRuntimeError = computed(() => runtimeError.value || props.agentsError)

const hasRuntimeFilters = computed(() =>
  Boolean(
    runtimeFilter.level ||
    runtimeFilter.timeRange ||
    (runtimeFilter.timeRange === 'custom' && (runtimeFilter.since || runtimeFilter.until)) ||
    runtimeFilter.q
  )
)

const serviceNodeOptions = computed(() =>
  props.agents.map((item) => ({
    value: item.id,
    label: `${item.name || item.id} (${isAgentReachable(item) ? t('common.online') : t('common.offline')})`
  }))
)

const runtimeLevelPills = computed(() => [
  { key: 'all', value: '', label: t('logs.allLevels') },
  { key: 'error', value: 'error', label: t('logs.levelError'), tone: 'danger' },
  { key: 'warn', value: 'warn', label: t('logs.levelWarn'), tone: 'warning' },
  { key: 'info', value: 'info', label: t('logs.levelInfo'), tone: 'primary' },
  { key: 'debug', value: 'debug', label: t('logs.levelDebug') }
])

const timeRangePills = computed(() => [
  { key: 'all', value: '', label: t('logs.timeShortAll') },
  { key: '15m', value: '15m', label: t('logs.timeShort15m') },
  { key: '1h', value: '1h', label: t('logs.timeShort1h') },
  { key: '6h', value: '6h', label: t('logs.timeShort6h') },
  { key: '24h', value: '24h', label: t('logs.timeShort24h') },
  { key: 'custom', value: 'custom', label: t('logs.timeShortCustom') }
])

const runtimeTotalPages = computed(() => Math.max(1, Math.ceil(runtimeEntries.value.length / runtimePageSize.value)))
const pagedRuntimeEntries = computed(() => {
  const start = (runtimePage.value - 1) * runtimePageSize.value
  return runtimeEntries.value.slice(start, start + runtimePageSize.value)
})

const runtimeErrorCount = computed(() =>
  runtimeEntries.value.filter((e) => String(e?.level || '').toLowerCase() === 'error').length
)
const runtimeWarnCount = computed(() =>
  runtimeEntries.value.filter((e) => {
    const lv = String(e?.level || '').toLowerCase()
    return lv === 'warn' || lv === 'warning'
  }).length
)

const detailAgentName = computed(() => {
  if (selectedAgent.value) return selectedAgent.value.name || selectedAgent.value.id
  return props.agentId || ''
})

function handleInspect(entry) {
  if (props.manageDrawer) {
    localDrawerEntry.value = entry
    localDrawerOpen.value = true
  } else {
    emit('inspect', {
      kind: 'runtime',
      entry,
      serviceLabel: '',
      agentName: detailAgentName.value
    })
  }
}

function handleRowKeydown(event, entry) {
  if (isInteractiveEventTarget(event?.target)) return
  event?.preventDefault?.()
  handleInspect(entry)
}

function handleAgentChange(nextId) {
  emit('update:agentId', String(nextId || ''))
}

function selectRuntimeLevel(nextVal) {
  runtimeFilter.level = nextVal
  runtimePage.value = 1
  loadRuntimeLogs()
}

function selectRuntimeTimeRange(nextVal) {
  runtimeFilter.timeRange = nextVal
  if (nextVal !== 'custom') {
    runtimeFilter.since = ''
    runtimeFilter.until = ''
    loadRuntimeLogs()
  }
}

const runtimeChips = computed(() => {
  const chips = []
  if (runtimeFilter.level) {
    const pill = runtimeLevelPills.value.find((item) => item.value === runtimeFilter.level)
    chips.push(logFilterChip(t, 'level', t('logs.levelLabel'), pill?.label || runtimeFilter.level))
  }
  if (runtimeFilter.timeRange) {
    const pill = timeRangePills.value.find((item) => item.value === runtimeFilter.timeRange)
    chips.push(logFilterChip(t, 'time', t('logs.timeRangeLabel'), pill?.label || runtimeFilter.timeRange))
  }
  return chips
})

let searchTimer = null

function clearSearchTimer() {
  if (searchTimer !== null) {
    clearTimeout(searchTimer)
    searchTimer = null
  }
}

// Keyword search applies after a short pause (or immediately when cleared).
function handleRuntimeSearch(value) {
  runtimeFilter.q = String(value || '').trim() ? String(value) : ''
  clearSearchTimer()
  if (!runtimeFilter.q) {
    loadRuntimeLogs()
    return
  }
  searchTimer = setTimeout(() => {
    searchTimer = null
    loadRuntimeLogs()
  }, 400)
}

function removeRuntimeChip(key) {
  if (key === 'level') selectRuntimeLevel('')
  else if (key === 'time') selectRuntimeTimeRange('')
}

function handleRuntimePageSizeChange(val) {
  runtimePageSize.value = Number(val) || 50
  runtimePage.value = 1
}

function resetRuntimeFilters() {
  runtimeFilter.level = ''
  runtimeFilter.timeRange = ''
  runtimeFilter.since = ''
  runtimeFilter.until = ''
  runtimeFilter.q = ''
  runtimePage.value = 1
  loadRuntimeLogs()
}

function handleRetry() {
  if (props.agentsError) {
    emit('retry-agents')
    return
  }
  loadRuntimeLogs()
}

async function loadRuntimeLogs({ fromPoll = false } = {}) {
  clearSearchTimer()
  const seq = ++runtimeRequestSeq
  runtimeLoading.value = true
  runtimeError.value = ''
  runtimeOfflineNotice.value = ''

  if (!props.agentId) {
    runtimeEntries.value = []
    runtimeTruncated.value = false
    runtimeLoading.value = false
    if (props.agentsError) emit('poll-pause')
    return
  }

  const selected = selectedAgent.value
  if (selected && !selected.is_local && !isAgentOnline(selected)) {
    runtimeEntries.value = []
    runtimeTruncated.value = false
    runtimeOfflineNotice.value = t('logs.errorAgentOfflineRuntime', { name: selected.name || selected.id })
    runtimeLoading.value = false
    emit('poll-pause')
    return
  }

  const fetchRuntimeFn = safeApiFn(logsApi, 'fetchAgentRuntimeLogs')
  if (!fetchRuntimeFn) {
    runtimeEntries.value = []
    runtimeTruncated.value = false
    runtimeLoading.value = false
    return
  }

  try {
    const { since, until } = resolveTimeWindow(runtimeFilter)
    const res = await fetchRuntimeFn(props.agentId, {
      level: runtimeFilter.level,
      q: String(runtimeFilter.q || '').trim(),
      since,
      until,
      limit: LOG_WINDOW_LIMIT
    })
    if (seq !== runtimeRequestSeq) return
    runtimeEntries.value = res?.entries || []
    runtimeTruncated.value = Boolean(res?.truncated)
    if (!fromPoll) runtimePage.value = 1
    else if (runtimePage.value > runtimeTotalPages.value) runtimePage.value = runtimeTotalPages.value
  } catch (err) {
    if (seq !== runtimeRequestSeq) return
    runtimeEntries.value = []
    runtimeTruncated.value = false
    if (err?.agent_offline || err?.code === 'agent_offline' || err?.response?.status === 503) {
      runtimeOfflineNotice.value = err?.serverMessage || t('logs.errorAgentOfflineRuntimeFallback')
    } else {
      runtimeError.value = err?.serverMessage || err?.message || t('logs.errorQueryRuntime')
    }
    emit('poll-pause')
  } finally {
    if (seq === runtimeRequestSeq) {
      runtimeLoading.value = false
    }
  }
}

watch(
  () => props.agentId,
  (nextId, prevId) => {
    if (nextId !== prevId && nextId) {
      loadRuntimeLogs()
    }
  }
)

onMounted(() => {
  if (props.agentId) {
    loadRuntimeLogs()
  }
})

onBeforeUnmount(clearSearchTimer)

defineExpose({
  refresh: loadRuntimeLogs,
  resetFilters: resetRuntimeFilters,
  loading: runtimeLoading
})
</script>

<style scoped src="./logsPanel.css"></style>
