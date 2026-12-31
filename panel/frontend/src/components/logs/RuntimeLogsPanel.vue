<template>
  <section
    class="logs-panel"
    :class="{ 'logs-panel--embedded': embedded }"
    data-testid="logs-panel-runtime"
  >
    <FilterToolbar
      ref="toolbar"
      compact
      class="logs-filter-toolbar"
      :before-done="() => timeFilter?.apply()"
      :search="runtimeFilter.q"
      :search-placeholder="t('logs.runtimeKeywordPlaceholder')"
      :search-label="t('logs.keywordLabel')"
      :chips="runtimeChips"
      :filter-title="t('logs.filtersTitle')"
      @update:search="handleRuntimeSearch"
      @remove-chip="removeRuntimeChip"
      @clear-all="resetRuntimeFilters"
    >
      <template #filters="{ close }">
        <div v-if="nodePicker" class="logs-filter-field">
          <span class="logs-field__label">{{ t('logs.agentLabel') }}</span>
          <NodePicker
            ref="nodePickerRef"
            kind="logs_node"
            :model-value="agentId"
            :aria-label="t('logs.agentLabel')"
            :placeholder="t('logs.pickNode')"
            :clearable="false"
            data-testid="runtime-filter-agent"
            @update:model-value="handleAgentChange"
          />
        </div>
        <div v-if="sourceOptions.length > 1" class="logs-filter-field">
          <span class="logs-field__label">{{ t('logs.sourceLabel') }}</span>
          <BaseSelect
            :model-value="selectedSource"
            :options="sourceOptions"
            :aria-label="t('logs.sourceLabel')"
            :teleport="false"
            data-testid="runtime-filter-source"
            @update:model-value="selectSource"
          />
        </div>
        <LogFilterChoices
          :label="t('logs.levelLabel')"
          :model-value="runtimeFilter.level"
          :options="runtimeLevelPills"
          prefix="runtime-level-pill"
          group-id="runtime-filter-level"
          @update:model-value="selectRuntimeLevel"
        />
        <LogTimeFilter
          ref="timeFilter"
          kind="runtime"
          :filter="runtimeFilter"
          @change="selectRuntimeTimeRange"
          @done="close(true)"
        />
      </template>

      <template #actions>
        <div v-if="!nodePicker" class="logs-agent-select">
          <BaseSelect
            :model-value="agentId"
            :options="serviceNodeOptions"
            :aria-label="t('logs.agentLabel')"
            :placeholder="t('logs.noAgents')"
            :disabled="!agents.length"
            data-testid="runtime-filter-agent"
            @update:model-value="handleAgentChange"
          />
        </div>
        <BaseButton
          type="button"
          variant="ghost"
          class="log-refresh"
          :loading="runtimeLoading || resolving"
          :aria-label="t('common.refresh')"
          :title="t('common.refresh')"
          data-testid="runtime-refresh-btn"
          @click="runtimeOfflineNotice ? retryOffline() : handleRetry()"
        >
          <span class="i-ph-arrow-clockwise" aria-hidden="true"></span>
        </BaseButton>
      </template>
      <template #more>
        <ListMoreMenu :items="moreItems" @select="selectMore" />
      </template>
    </FilterToolbar>

    <!-- Runtime Banners -->
    <BaseCallout
      v-if="runtimeOfflineNotice && !agentsError"
      tone="warning"
      live
      compact
      data-testid="logs-agent-offline"
    >
      <span>{{ runtimeOfflineNotice }}</span>
      <span v-if="runtimeEntries.length"> {{ t('logs.stale') }} {{ formatLogTime(updatedAt, locale) }}</span>
      <template #actions>
        <BaseButton variant="secondary" size="sm" :loading="resolving" @click="retryOffline">
          {{ t('common.retry') }}
        </BaseButton>
      </template>
    </BaseCallout>

    <BaseCallout
      v-else-if="effectiveRuntimeError"
      tone="danger"
      live
      compact
      data-testid="logs-runtime-error"
    >
      <span>{{ effectiveRuntimeError }}</span>
      <span v-if="runtimeEntries.length"> {{ t('logs.stale') }} {{ formatLogTime(updatedAt, locale) }}</span>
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

    <BaseCallout v-else-if="!runtimeEnabled" tone="warning" compact live data-testid="logs-runtime-disabled">
      {{ t('logs.runtimeDisabled') }}
    </BaseCallout>

    <LogSummary
      compact
      :updated-at="updatedAt"
      :show-node="nodePicker"
      :node="detailAgentName"
      :total="runtimeEntries.length"
      :matched="selectedSource ? filteredRuntimeEntries.length : null"
      :active="runtimeFilter.level === 'error' || runtimeFilter.level === 'warn'"
      :auto-refresh="autoRefresh"
      @pick-node="openNodePicker"
      @toggle-auto-refresh="emit('toggle-auto-refresh')"
    >
      <button
        v-if="runtimeErrorCount || runtimeFilter.level === 'error'"
        type="button"
        data-tone="danger"
        :aria-pressed="runtimeFilter.level === 'error' ? 'true' : 'false'"
        :data-active="runtimeFilter.level === 'error' ? 'true' : undefined"
        data-testid="runtime-show-errors"
        :title="runtimeFilter.level === 'error' ? t('logs.clearLevelFilter') : t('logs.filterErrorsOnly')"
        @click="selectRuntimeLevel(runtimeFilter.level === 'error' ? '' : 'error')"
      >{{ t('logs.errorCount', { count: runtimeErrorCount }) }}</button>
      <button
        v-if="runtimeWarnCount || runtimeFilter.level === 'warn'"
        type="button"
        data-tone="warning"
        :aria-pressed="runtimeFilter.level === 'warn' ? 'true' : 'false'"
        :data-active="runtimeFilter.level === 'warn' ? 'true' : undefined"
        data-testid="runtime-show-warnings"
        :title="runtimeFilter.level === 'warn' ? t('logs.clearLevelFilter') : t('logs.filterWarningsOnly')"
        @click="selectRuntimeLevel(runtimeFilter.level === 'warn' ? '' : 'warn')"
      >{{ t('logs.warnCount', { count: runtimeWarnCount }) }}</button>
      <template v-if="runtimeTruncated" #hint>
        <span data-testid="runtime-window-hint">{{ t('logs.truncatedHint', { count: runtimeEntries.length }) }}</span>
      </template>
    </LogSummary>

    <div
      v-if="runtimeEntries.length || (!effectiveRuntimeError && !runtimeOfflineNotice && runtimeEnabled)"
      class="logs-table-wrap"
      tabindex="-1"
      :aria-busy="runtimeLoading"
    >
      <table class="logs-table logs-table--runtime" data-testid="runtime-logs-table">
        <colgroup>
          <col class="logs-col--runtime-source" />
          <col class="logs-col--runtime-level" />
          <col class="logs-col--runtime-message" />
          <col class="logs-col--runtime-time" />
        </colgroup>
        <thead>
          <tr>
            <th scope="col">{{ t('logs.colSource') }}</th>
            <th scope="col">{{ t('logs.colLevel') }}</th>
            <th scope="col">{{ t('logs.colMessage') }}</th>
            <th scope="col">{{ t('logs.colTime') }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-if="(runtimeLoading || resolving) && !pagedRuntimeEntries.length">
            <td colspan="4" class="logs-empty">{{ t('logs.loadingLogs') }}</td>
          </tr>
          <tr v-else-if="!runtimeLoading && !pagedRuntimeEntries.length">
            <td colspan="4" class="logs-empty">
              <div class="logs-empty-state">
                <span class="logs-empty-state__icon" aria-hidden="true">
                  <span :class="hasRuntimeFilters ? 'i-ph-magnifying-glass' : 'i-ph-terminal-window'"></span>
                </span>
                <span class="logs-empty-state__title">{{ hasRuntimeFilters ? t('logs.emptyRuntimeFiltered') : t('logs.emptyRuntime') }}</span>
                <p class="logs-empty-state__hint">{{ fixedWindow.until ? t('logs.emptyWindow') : t(hasRuntimeFilters ? 'logs.emptyFilteredHint' : 'logs.emptyRuntimeHint') }}</p>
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
            :data-row-tone="runtimeLevelTone(entry.level)"
            tabindex="0"
            aria-haspopup="dialog"
            data-testid="runtime-log-row"
            @click="inspectRow($event, entry, idx)"
            @keydown.enter="inspectRow($event, entry, idx)"
            @keydown.space="inspectRow($event, entry, idx)"
          >
            <td class="logs-mono logs-source-cell logs-ellipsis" :title="entry.source || ''">
              <button
                v-if="entry.source"
                type="button"
                class="logs-source-filter"
                :aria-pressed="entry.source === selectedSource"
                :title="entry.source === selectedSource ? t('logs.resetModule') : t('logs.sourceOnly', { name: entry.source })"
                data-testid="runtime-source-filter"
                @click.stop="selectSource(entry.source === selectedSource ? '' : entry.source)"
              >
                <span class="logs-ellipsis"><LogMatch :value="entry.source" :query="runtimeFilter.q" /></span>
                <span class="i-ph-funnel-simple" aria-hidden="true"></span>
              </button>
              <span v-else>—</span>
            </td>
            <td class="logs-result logs-mono" :data-tone="runtimeLevelTone(entry.level)">
              <span
                class="logs-status-pill logs-mono"
                :data-tone="runtimeLevelTone(entry.level)"
                data-testid="runtime-level-badge"
              >{{ (entry.level || '—').toUpperCase() }}</span>
            </td>
            <td class="logs-message-cell">
              <span class="logs-mono logs-message-text"><LogMatch :value="entry.message || '—'" :query="runtimeFilter.q" /></span>
            </td>
            <td class="logs-time-cell" :title="formatLogTime(entry.timestamp, locale)">
              {{ shortLogTime(entry.timestamp) }}
            </td>
          </tr>
        </tbody>
      </table>
    </div>

    <LogPagination
      kind="runtime"
      :total="filteredRuntimeEntries.length"
      :page="runtimePage"
      :page-size="runtimePageSize"
      :busy="runtimeLoading"
      @size="handleRuntimePageSizeChange"
      @page="runtimePage = $event"
    />

    <LogDetailDrawer
      v-if="manageDrawer"
      v-model="localDrawerOpen"
      kind="runtime"
      :entry="localDrawerEntry"
      :keyword="runtimeFilter.q"
      :index="localDrawerIndex"
      :total="pagedRuntimeEntries.length"
      :agent-name="detailAgentName"
      @prev="stepLocalDrawer(-1)"
      @next="stepLocalDrawer(1)"
    />
  </section>
</template>

<script setup>
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useLogView } from './useLogView.js'
import { checkLogResponse, queryFailure } from './logScope.js'
import LogTimeFilter from './LogTimeFilter.vue'
import LogFilterChoices from './LogFilterChoices.vue'
import LogPagination from './LogPagination.vue'
import BaseButton from '../base/BaseButton.vue'
import BaseCallout from '../base/BaseCallout.vue'
import BaseSelect from '../base/BaseSelect.vue'
import ListMoreMenu from '../common/ListMoreMenu.vue'
import LogMatch from './LogMatch.vue'
import LogSummary from './LogSummary.vue'
import NodePicker from '../pickers/NodePicker.vue'
import FilterToolbar from '../base/FilterToolbar.vue'
import LogDetailDrawer from './LogDetailDrawer.vue'
import * as logsApi from '../../api/logs'
import { useI18n } from '../../i18n'
import {
  autoRefreshItems,
  formatLogTime,
  shortLogTime,
  isAgentReachable,
  shouldInspectRow,
  logTimeLabel,
  logFilterChip,
  LOG_WINDOW_LIMIT,
  runtimeLevelTone,
  safeApiFn
} from './logHelpers.js'

const { locale, t } = useI18n()

const toolbar = ref(null)
const timeFilter = ref(null)
const nodePickerRef = ref(null)

async function openNodePicker() {
  await toolbar.value?.open?.()
  await nextTick()
  nodePickerRef.value?.open?.()
}

const props = defineProps({
  savedView: { type: Object, default: null },
  initialTime: { type: Object, default: () => ({}) },
  resolving: Boolean,
  agents: { type: Array, default: () => [] },
  agentsError: { type: String, default: '' },
  agentId: { type: String, default: '' },
  // Pick from every node with NodePicker (Logs page); otherwise `agents` is a
  // short fixed list offered as a select.
  nodePicker: { type: Boolean, default: false },
  embedded: { type: Boolean, default: false },
  // Auto-refresh state owned by the Logs page; empty when it is not offered.
  autoRefresh: { type: String, default: '' },
  manageDrawer: { type: Boolean, default: true }
})

const emit = defineEmits(['update:agentId', 'retry-agents', 'inspect', 'invalidate-sample', 'poll-pause', 'toggle-auto-refresh'])

let runtimeRequestSeq = 0

const {
  filter: runtimeFilter,
  page: runtimePage,
  pageSize: runtimePageSize,
  originalTime, timeWindow, captureView, fixedWindow
} = useLogView(props, {
  level: ''
})

const runtimeEntries = ref([])
const runtimeEnabled = ref(true)
const selectedSource = ref(props.savedView?.source || '')
const runtimeTruncated = ref(false)
const runtimeLoading = ref(false)
const runtimeError = ref('')
const runtimeOfflineNotice = ref('')

const localDrawerOpen = ref(false)
const localDrawerIndex = ref(-1)

const selectedAgent = computed(() => props.agents.find((a) => a.id === props.agentId) || null)
const effectiveRuntimeError = computed(() => runtimeError.value || props.agentsError)

const hasRuntimeFilters = computed(() =>
  Boolean(
    selectedSource.value ||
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
  { key: 'error', value: 'error', label: t('logs.levelError') },
  { key: 'warn', value: 'warn', label: t('logs.levelWarn') },
  { key: 'info', value: 'info', label: t('logs.levelInfo') },
  { key: 'debug', value: 'debug', label: t('logs.levelDebug') }
])

const sourceOptions = computed(() => {
  const sources = new Map()
  for (const { source } of runtimeEntries.value) {
    if (source) sources.set(source, (sources.get(source) || 0) + 1)
  }
  if (selectedSource.value && !sources.has(selectedSource.value)) sources.set(selectedSource.value, 0)
  return [
    { value: '', label: t('logs.allModules') },
    ...[...sources].sort((a, b) => b[1] - a[1]).map(([value, count]) => ({ value, label: value + ' · ' + count }))
  ]
})
const filteredRuntimeEntries = computed(() => selectedSource.value
  ? runtimeEntries.value.filter((entry) => entry.source === selectedSource.value)
  : runtimeEntries.value)

function selectSource(source) {
  selectedSource.value = source || ''
  runtimePage.value = 1
}

const runtimeTotalPages = computed(() => Math.max(1, Math.ceil(filteredRuntimeEntries.value.length / runtimePageSize.value)))
const pagedRuntimeEntries = computed(() => {
  const start = (runtimePage.value - 1) * runtimePageSize.value
  return filteredRuntimeEntries.value.slice(start, start + runtimePageSize.value)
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

const localDrawerEntry = computed(() => (
  localDrawerIndex.value >= 0 ? pagedRuntimeEntries.value[localDrawerIndex.value] || null : null
))

watch(localDrawerOpen, (open) => {
  if (!open) localDrawerIndex.value = -1
})

watch(pagedRuntimeEntries, (list) => {
  if (!localDrawerOpen.value) return
  if (!list.length) {
    localDrawerOpen.value = false
    localDrawerIndex.value = -1
  } else if (localDrawerIndex.value >= list.length) {
    localDrawerIndex.value = list.length - 1
  }
})

function stepLocalDrawer(delta) {
  const next = localDrawerIndex.value + delta
  if (next >= 0 && next < pagedRuntimeEntries.value.length) {
    localDrawerIndex.value = next
  }
}

const moreItems = computed(() => autoRefreshItems(t, props.autoRefresh, !props.agentId))

function selectMore() {
  emit('toggle-auto-refresh')
}

function handleInspect(entry, idx = -1) {
  const resolvedIdx = idx >= 0 ? idx : pagedRuntimeEntries.value.indexOf(entry)
  if (props.manageDrawer) {
    localDrawerIndex.value = resolvedIdx >= 0 ? resolvedIdx : 0
    localDrawerOpen.value = true
  } else {
    emit('inspect', {
      kind: 'runtime',
      entry,
      index: resolvedIdx,
      entries: pagedRuntimeEntries.value,
      serviceLabel: '',
      agentName: detailAgentName.value
    })
  }
}

function inspectRow(event, entry, idx) {
  if (shouldInspectRow(event)) handleInspect(entry, idx)
}

function handleAgentChange(nextId) {
  emit('update:agentId', String(nextId || ''))
}

function selectRuntimeLevel(nextVal) {
  runtimeFilter.level = nextVal
  runtimePage.value = 1
  loadRuntimeLogs()
}

function selectRuntimeTimeRange(timeRange, since = '', until = '') {
  Object.assign(runtimeFilter, { timeRange, since, until })
  loadRuntimeLogs()
}

const runtimeChips = computed(() => {
  const chips = []
  if (selectedSource.value) {
    chips.push(logFilterChip(t, 'source', t('logs.colSource'), selectedSource.value))
  }
  if (runtimeFilter.level) {
    const pill = runtimeLevelPills.value.find((item) => item.value === runtimeFilter.level)
    chips.push(logFilterChip(t, 'level', t('logs.levelLabel'), pill?.label || runtimeFilter.level))
  }
  if (runtimeFilter.timeRange && (props.manageDrawer || !originalTime.value || !props.initialTime?.since)) {
    chips.push(logFilterChip(t, 'time', t('logs.timeRangeLabel'), logTimeLabel(t, runtimeFilter)))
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
  if (key === 'source') selectSource('')
  else if (key === 'level') selectRuntimeLevel('')
  else if (key === 'time') selectRuntimeTimeRange('')
}

function handleRuntimePageSizeChange(val) {
  runtimePageSize.value = Number(val) || 50
  runtimePage.value = 1
}

function resetRuntimeFilters() {
  selectSource('')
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

function retryOffline() {
  if (props.nodePicker && selectedAgent.value && !isAgentReachable(selectedAgent.value)) {
    emit('retry-agents', props.agentId)
    return
  }
  loadRuntimeLogs({ retry: true })
}

const updatedAt = ref(0)
function clearSample() {
  emit('invalidate-sample')
  updatedAt.value = 0
  runtimeEntries.value = []
  runtimeTruncated.value = false
}

let lastQuery = ''
async function loadRuntimeLogs({ fromPoll = false, retry = false } = {}) {
  if (fromPoll && (searchTimer !== null || props.resolving)) return
  clearSearchTimer()
  const seq = ++runtimeRequestSeq
  // Previous results are only useful while refreshing the same target and filters.
  const query = JSON.stringify([props.agentId, runtimeFilter])
  if (query !== lastQuery) {
    clearSample()
    if (lastQuery) runtimePage.value = 1
    lastQuery = query
  }
  runtimeLoading.value = true
  runtimeError.value = ''
  runtimeOfflineNotice.value = ''
  runtimeEnabled.value = true

  if (!props.agentId) {
    clearSample()
    runtimeLoading.value = false
    if (props.agentsError) emit('poll-pause')
    return
  }

  const selected = selectedAgent.value
  if (!retry && selected && !isAgentReachable(selected)) {
    clearSample()
    runtimeOfflineNotice.value = t('logs.errorAgentOfflineRuntime', { name: selected.name || selected.id })
    runtimeLoading.value = false
    emit('poll-pause')
    return
  }

  const fetchRuntimeFn = safeApiFn(logsApi, 'fetchAgentRuntimeLogs')
  if (!fetchRuntimeFn) {
    clearSample()
    runtimeLoading.value = false
    return
  }

  try {
    const { since, until } = timeWindow()
    const res = await fetchRuntimeFn(props.agentId, {
      level: runtimeFilter.level,
      q: String(runtimeFilter.q || '').trim(),
      since,
      until,
      limit: LOG_WINDOW_LIMIT
    })
    if (seq !== runtimeRequestSeq) return
    checkLogResponse(res, { agentId: props.agentId, ...fixedWindow.value })
    updatedAt.value = Date.now()
    runtimeEnabled.value = res?.enabled !== false
    runtimeEntries.value = Array.isArray(res?.entries) ? res.entries : []
    runtimeTruncated.value = Boolean(res?.truncated)
    if (runtimePage.value > runtimeTotalPages.value) runtimePage.value = runtimeTotalPages.value
  } catch (err) {
    if (seq !== runtimeRequestSeq) return
    if (err?.agent_offline || err?.code === 'agent_offline' || err?.response?.status === 503) {
      runtimeOfflineNotice.value = err?.serverMessage || t('logs.errorAgentOfflineRuntimeFallback')
    } else {
      const failure = queryFailure(err, t, 'logs.errorQueryRuntime')
      if (failure.discard) clearSample()
      runtimeError.value = failure.message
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
    if (nextId !== prevId) {
      if (prevId) selectSource('')
      localDrawerOpen.value = false
      loadRuntimeLogs()
    }
  }
)

onMounted(() => {
  if (props.agentId) {
    loadRuntimeLogs()
  }
})

onBeforeUnmount(() => {
  runtimeRequestSeq++
  clearSearchTimer()
})

defineExpose({
  originalTime,
  keyword: computed(() => runtimeFilter.q.trim()),
  captureView: () => ({ ...captureView(), source: selectedSource.value }),
  pollBlocked: computed(() => toolbar.value?.isOpen),
  refresh: loadRuntimeLogs,
  resetFilters: resetRuntimeFilters,
  loading: runtimeLoading
})
</script>

<style scoped src="./logsPanel.css"></style>
