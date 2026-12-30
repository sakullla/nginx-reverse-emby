<script setup>
import { computed, onBeforeUnmount, onMounted, ref, useId, watch } from 'vue'
import { fetchPluginLogs } from '../../api/plugins'
import { pluginLoadError } from '../../utils/pluginPresentation'
import { copyText } from '../../utils/clipboard.js'
import { useI18n } from '../../i18n'
import { formatPanelDateTime, panelTimeZone } from '../../utils/panelDateTime.js'
import { messageStore } from '../../stores/messages'
import BaseButton from '../base/BaseButton.vue'
import BaseSelect from '../base/BaseSelect.vue'
import FilterToolbar from '../base/FilterToolbar.vue'
import LogMatch from '../logs/LogMatch.vue'
import ManualCopy from '../common/ManualCopy.vue'
import ListMoreMenu from '../common/ListMoreMenu.vue'
import NodePicker from '../pickers/NodePicker.vue'

const { t } = useI18n()

const CONTROL_PLANE_AGENT_ID = 'control-plane'
const DEFAULT_LOG_LIMIT = 50
const AUTO_REFRESH_INTERVAL_MS = 10000
const AUTO_REFRESH_FAILURE_LIMIT = 3

const props = defineProps({
  pluginId: { type: String, required: true },
  instanceId: { type: String, required: true },
  initialAgentId: { type: String, default: '' },
  agents: { type: Array, default: () => [] }
})

const agentOptions = computed(() => {
  const options = []
  const seen = new Set()
  const push = (id, name) => {
    const key = String(id || '').trim()
    if (!key || seen.has(key)) return
    seen.add(key)
    options.push({ id: key, name: String(name || '').trim() })
  }
  for (const item of props.agents || []) {
    const record = agentRecord(item)
    push(record.id, record.name)
  }
  push(agentID.value, '')
  for (const entry of entries.value) {
    push(entry?.agent_id, '')
  }
  return options
})

const entries = ref([])
const nextCursor = ref('')
const agentID = ref(props.agents.some(agent => agentRecord(agent).id === props.initialAgentId) ? props.initialAgentId : '')
const loading = ref(false)
const loadingMore = ref(false)
const error = ref('')
const moreError = ref('')
const browsingHistory = ref(false)
const autoStopped = ref(false)
const failedCopy = ref(null)
const levelFilter = ref('')
const textFilter = ref('')
const autoRefresh = ref(false)
let generation = 0
let controller = null
let moreController = null
let autoRefreshTimer = 0
let consecutiveLoadFailures = 0

const levelOptions = computed(() => [
  { value: '', label: t('plugins.logs.levels.all') },
  { value: 'error', label: t('plugins.logs.levels.error') },
  { value: 'warning', label: t('plugins.logs.levels.warning') },
  { value: 'info', label: t('plugins.logs.levels.info') },
  { value: 'debug', label: t('plugins.logs.levels.debug') }
])

const agentFilterId = `plugin-log-agent-${useId()}`
const levelFilterId = `plugin-log-level-${useId()}`

// Nodes are picked with NodePicker (server-side search); only the instance's
// targets and nodes seen in its logs are pickable. Control-plane logs have
// their own toggle since the control plane is not a node.
const scopeNodeIds = computed(() => new Set(agentOptions.value
  .map((agent) => agent.id)
  .filter((id) => id !== CONTROL_PLANE_AGENT_ID)))
const showControlPlaneFilter = computed(() => agentOptions.value.some((agent) => agent.id === CONTROL_PLANE_AGENT_ID))
const pickedNodeId = computed(() => (agentID.value === CONTROL_PLANE_AGENT_ID ? '' : agentID.value))
function nodeOutOfScope(item) {
  const id = String(item?.id || '').trim()
  return scopeNodeIds.value.has(id) ? '' : t('plugins.logs.notInstanceTarget')
}
function pickLogNode(value) {
  agentID.value = String(value || '')
}
function toggleControlPlane() {
  agentID.value = agentID.value === CONTROL_PLANE_AGENT_ID ? '' : CONTROL_PLANE_AGENT_ID
}

function levelGroup(level) {
  const value = String(level || '').toLowerCase()
  if (['error', 'fatal', 'panic'].includes(value)) return 'error'
  if (['warning', 'warn'].includes(value)) return 'warning'
  if (['debug', 'trace'].includes(value)) return 'debug'
  return 'info'
}

const hasLocalFilters = computed(() => Boolean(levelFilter.value || textFilter.value.trim()))

const filterChips = computed(() => {
  const chips = []
  if (agentID.value) chips.push({ key: 'agent', label: t('plugins.logs.agentChip', { name: agentLabel(agentID.value) }) })
  if (levelFilter.value) {
    chips.push({
      key: 'level',
      label: t('plugins.logs.levelChip', { label: levelOptions.value.find((option) => option.value === levelFilter.value)?.label || levelFilter.value })
    })
  }
  return chips
})

function removeChip(key) {
  if (key === 'agent') agentID.value = ''
  else levelFilter.value = ''
}

const moreItems = computed(() => [
  { id: 'auto', label: t('plugins.logs.autoRefresh'), icon: 'i-ph-timer', checked: autoRefresh.value },
  { id: 'refresh', label: t('plugins.common.refresh'), icon: 'i-ph-arrow-clockwise', disabled: loading.value },
  { id: 'copy', label: t('plugins.logs.copyLogs'), icon: 'i-ph-copy', disabled: !filteredEntries.value.length }
])

function onMore(id) {
  if (id === 'auto') autoRefresh.value = !autoRefresh.value
  else if (id === 'refresh') void load({ force: true })
  else void copyLogs()
}

// The node is only worth a column when the lines come from several.
const showsAgent = computed(() => new Set(entries.value.map((entry) => entry?.agent_id)).size > 1)

const levelCounts = computed(() => {
  let errorCount = 0
  let warningCount = 0
  for (const entry of entries.value) {
    const group = levelGroup(entry?.level)
    if (group === 'error') errorCount += 1
    else if (group === 'warning') warningCount += 1
  }
  return { error: errorCount, warning: warningCount }
})

const showsMeta = computed(() => autoRefresh.value || browsingHistory.value
  || (entries.value.length > 0 && Boolean(hasLocalFilters.value || levelCounts.value.error || levelCounts.value.warning)))

function toggleQuickLevel(level) {
  levelFilter.value = levelFilter.value === level ? '' : level
}

const filteredEntries = computed(() => {
  const level = levelFilter.value
  const needle = textFilter.value.trim().toLowerCase()
  return entries.value.filter((entry) => {
    if (level && levelGroup(entry.level) !== level) return false
    if (!needle) return true
    const haystack = [entry?.message, agentLabel(entry?.agent_id)].join(' ').toLowerCase()
    return haystack.includes(needle)
  })
})

watch(filteredEntries, () => { failedCopy.value = null })

onMounted(() => load({ force: true, resetCursor: true }))
watch(() => [props.pluginId, props.instanceId], () => {
  const hadFilter = agentID.value !== ''
  agentID.value = ''
  entries.value = []
  nextCursor.value = ''
  loadingMore.value = false
  error.value = ''
  if (!hadFilter) load({ force: true, resetCursor: true })
})
watch(agentID, () => {
  // A failed request for a new target must never relabel the previous node's logs.
  entries.value = []
  load({ force: true, resetCursor: true })
})
watch([autoRefresh, browsingHistory], ([enabled, paused]) => {
  stopAutoRefresh()
  if (enabled && !paused) {
    autoStopped.value = false
    consecutiveLoadFailures = 0
    autoRefreshTimer = window.setInterval(() => load(), AUTO_REFRESH_INTERVAL_MS)
  }
})
onBeforeUnmount(() => {
  stopAutoRefresh()
  controller?.abort()
  moreController?.abort()
})

function stopAutoRefresh() {
  if (!autoRefreshTimer) return
  window.clearInterval(autoRefreshTimer)
  autoRefreshTimer = 0
}

function sortEntriesDesc(list) {
  return [...(Array.isArray(list) ? list : [])].sort((left, right) => {
    const leftTime = Date.parse(left?.created_at || '') || 0
    const rightTime = Date.parse(right?.created_at || '') || 0
    return rightTime - leftTime
  })
}

async function load({ force = false, resetCursor = false } = {}) {
  if (!force && (loading.value || loadingMore.value)) return
  if (force) {
    controller?.abort()
  }
  moreController?.abort()
  loadingMore.value = false
  moreError.value = ''
  if (resetCursor) {
    browsingHistory.value = false
    autoStopped.value = false
    consecutiveLoadFailures = 0
    nextCursor.value = ''
  }
  const requestGeneration = ++generation
  controller = new AbortController()
  loading.value = true
  error.value = ''
  const identity = { pluginID: props.pluginId, instanceID: props.instanceId, agentID: agentID.value }
  try {
    const page = await fetchPluginLogs(identity.pluginID, identity.instanceID, {
      agentID: identity.agentID,
      limit: DEFAULT_LOG_LIMIT,
      signal: controller.signal
    })
    if (requestGeneration !== generation) return
    consecutiveLoadFailures = 0
    browsingHistory.value = false
    autoStopped.value = false
    entries.value = sortEntriesDesc(page?.entries).slice(0, DEFAULT_LOG_LIMIT)
    nextCursor.value = String(page?.next_cursor || '').trim()
  } catch (cause) {
    if (requestGeneration === generation && cause?.name !== 'AbortError' && cause?.code !== 'ERR_CANCELED') {
      error.value = pluginLoadError(cause, t('plugins.logs.loadFailed'), t)
      consecutiveLoadFailures += 1
      if (autoRefresh.value && consecutiveLoadFailures >= AUTO_REFRESH_FAILURE_LIMIT) {
        autoStopped.value = true
        autoRefresh.value = false
      }
    }
  } finally {
    if (requestGeneration === generation) loading.value = false
  }
}

async function loadMore() {
  const cursor = nextCursor.value
  if (!cursor || loading.value || loadingMore.value) return
  moreController?.abort()
  const localController = new AbortController()
  moreController = localController
  const requestGeneration = generation
  // The next refresh would replace older pages with the first 50 entries.
  browsingHistory.value = true
  loadingMore.value = true
  moreError.value = ''
  error.value = ''
  const identity = { pluginID: props.pluginId, instanceID: props.instanceId, agentID: agentID.value }
  try {
    const page = await fetchPluginLogs(identity.pluginID, identity.instanceID, {
      agentID: identity.agentID,
      cursor,
      limit: DEFAULT_LOG_LIMIT,
      signal: localController.signal
    })
    if (requestGeneration !== generation) return
    const existingIds = new Set(entries.value.map((item) => item?.id).filter((id) => id !== undefined && id !== null && id !== ''))
    const incoming = sortEntriesDesc(page?.entries).filter((item) => {
      if (item?.id !== undefined && item?.id !== null && item?.id !== '') {
        if (existingIds.has(item.id)) return false
        existingIds.add(item.id)
      }
      return true
    })
    entries.value = [...entries.value, ...incoming]
    const next = String(page?.next_cursor || '').trim()
    nextCursor.value = next === cursor ? '' : next
  } catch (cause) {
    if (requestGeneration === generation && cause?.name !== 'AbortError' && cause?.code !== 'ERR_CANCELED') {
      moreError.value = pluginLoadError(cause, t('plugins.logs.loadMoreFailed'), t)
    }
  } finally {
    if (moreController === localController) {
      loadingMore.value = false
    }
  }
}

function clearFilters() {
  levelFilter.value = ''
  textFilter.value = ''
  if (agentID.value !== '') {
    agentID.value = ''
  }
}

async function copyLogs(line = null) {
  const visible = filteredEntries.value
  const list = line ? [line] : visible
  if (!list.length) return
  failedCopy.value = null
  const payload = list
    .map((entry) => `[${formatStamp(entry.created_at)}] [${entry.level || 'info'}] [${agentLabel(entry.agent_id)}] ${displayMessage(entry.message)}`)
    .join('\n')
  const result = await copyText(payload)
  if (result.ok) {
    messageStore.success(t('plugins.logs.copiedCount', { count: list.length }))
  } else if (visible === filteredEntries.value) {
    failedCopy.value = { line, payload }
    messageStore.error(t('plugins.logs.copyFailed'))
  }
}

function levelTone(level) {
  const value = String(level || '').toLowerCase()
  if (['error', 'fatal', 'panic'].includes(value)) return 'danger'
  if (['warning', 'warn'].includes(value)) return 'warning'
  if (['debug', 'trace'].includes(value)) return 'neutral'
  return 'primary'
}

function agentRecord(value) {
  if (value && typeof value === 'object') {
    return { id: String(value.id || '').trim(), name: String(value.name || '').trim() }
  }
  return { id: String(value || '').trim(), name: '' }
}

const agentNames = computed(() => new Map(agentOptions.value.map(({ id, name }) => [id, name])))

function agentLabel(agentID) {
  const id = String(agentID || '').trim()
  if (id === CONTROL_PLANE_AGENT_ID) return t('plugins.logs.controlPlane')
  return agentNames.value.get(id) || id
}

function formatStamp(value) {
  return formatPanelDateTime(value)
}

function displayMessage(value) {
  const text = String(value || '').replace(/^\d{4}\/\d{2}\/\d{2} \d{2}:\d{2}:\d{2}(?:[.,]\d+)?\s+/, '').trim()
  return text || t('plugins.logs.noBody')
}
</script>

<template>
  <div class="plugin-log-viewer">
    <FilterToolbar
      v-model:search="textFilter"
      compact
      :search-placeholder="t('plugins.logs.textPlaceholder')"
      :search-label="t('plugins.logs.textAria')"
      :chips="filterChips"
      :filter-title="t('plugins.logs.filtersTitle')"
      data-test="plugin-log-toolbar"
      @remove-chip="removeChip"
      @clear-all="clearFilters"
    >
      <template #filters>
        <div class="plugin-log-viewer__filter">
          <label :for="agentFilterId">{{ t('plugins.logs.agentFilter') }}</label>
          <NodePicker
            :id="agentFilterId"
            :model-value="pickedNodeId"
            kind="plugin_log_node"
            clearable
            :disabled-item="nodeOutOfScope"
            :placeholder="t('plugins.logs.allVisibleAgents')"
            :aria-label="t('plugins.logs.agentFilter')"
            data-test="plugin-log-agent-filter"
            data-item-test="plugin-log-agent-option"
            @update:model-value="pickLogNode"
          />
          <label v-if="showControlPlaneFilter" class="plugin-log-viewer__control-plane">
            <input
              type="checkbox"
              :checked="agentID === CONTROL_PLANE_AGENT_ID"
              data-test="plugin-log-control-plane"
              @change="toggleControlPlane"
            >
            {{ t('plugins.logs.controlPlaneOnly') }}
          </label>
        </div>
        <div class="plugin-log-viewer__filter">
          <label :for="levelFilterId">{{ t('plugins.logs.levelFilter') }}</label>
          <BaseSelect
            :id="levelFilterId"
            v-model="levelFilter"
            :options="levelOptions"
            :aria-label="t('plugins.logs.levelFilter')"
            data-test="plugin-log-level-filter"
          />
        </div>
      </template>
      <template #more>
        <ListMoreMenu :items="moreItems" @select="onMore" />
      </template>
    </FilterToolbar>

    <div v-if="showsMeta" class="plugin-log-viewer__meta" data-test="plugin-log-meta">
      <template v-if="browsingHistory">
        <span v-if="autoRefresh" role="status">{{ t('plugins.logs.paused') }}</span>
        <BaseButton
          variant="secondary"
          size="sm"
          :disabled="loading || loadingMore"
          data-test="plugin-log-latest"
          @click="load({ force: true })"
        >
          <span class="i-ph-arrow-up" aria-hidden="true" />
          {{ t(autoRefresh ? 'plugins.logs.resume' : 'plugins.logs.latest') }}
        </BaseButton>
      </template>
      <span v-else-if="autoRefresh" class="plugin-log-viewer__live" role="status" data-test="plugin-log-auto-status">{{ t('plugins.logs.autoRefreshOn') }}</span>
      <span v-if="hasLocalFilters">{{ t('plugins.logs.matchedOf', { count: filteredEntries.length, total: entries.length }) }}</span>
      <span v-else-if="entries.length">{{ t('plugins.logs.loaded', { count: entries.length }) }}</span>
      <button
        v-if="levelCounts.error > 0"
        type="button"
        class="plugin-log-viewer__level-pill plugin-log-viewer__level-pill--error"
        :class="{ 'is-active': levelFilter === 'error' }"
        :aria-pressed="levelFilter === 'error'"
        data-test="plugin-log-quick-error"
        @click="toggleQuickLevel('error')"
      >
        {{ t('plugins.logs.quickErrors', { count: levelCounts.error }) }}
      </button>
      <button
        v-if="levelCounts.warning > 0"
        type="button"
        class="plugin-log-viewer__level-pill plugin-log-viewer__level-pill--warning"
        :class="{ 'is-active': levelFilter === 'warning' }"
        :aria-pressed="levelFilter === 'warning'"
        data-test="plugin-log-quick-warning"
        @click="toggleQuickLevel('warning')"
      >
        {{ t('plugins.logs.quickWarnings', { count: levelCounts.warning }) }}
      </button>
    </div>

    <div v-if="error" class="plugin-log-viewer__error" role="alert" data-test="plugin-log-error">
      <span><template v-if="autoStopped">{{ t('plugins.logs.autoStopped') }} </template>{{ error }}</span>
      <BaseButton variant="secondary" size="sm" :disabled="loading" data-test="plugin-log-retry" @click="load({ force: true })">{{ t('plugins.common.retry') }}</BaseButton>
    </div>

    <ManualCopy v-if="failedCopy && !failedCopy.line" :text="failedCopy.payload" />
    <p v-if="loading && !entries.length" class="plugin-log-viewer__empty">{{ t('plugins.logs.loading') }}</p>
    <template v-else-if="filteredEntries.length">
      <ol class="plugin-log-list">
        <li
          v-for="(entry, index) in filteredEntries"
          :key="entry.id || `${entry.created_at}-${index}`"
          :data-level="entry.level"
          :data-level-group="levelGroup(entry.level)"
        >
          <header>
            <time :datetime="entry.created_at" :title="entry.created_at" :data-timezone="panelTimeZone">{{ formatStamp(entry.created_at) }}</time>
            <span class="plugin-log-level" :data-tone="levelTone(entry.level)">{{ entry.level || 'info' }}</span>
            <strong :class="{ 'visually-hidden': !showsAgent }" :title="agentLabel(entry.agent_id)">
              <LogMatch :value="agentLabel(entry.agent_id)" :query="textFilter" />
            </strong>
          </header>
          <span data-i18n-ignore><LogMatch :value="displayMessage(entry.message)" :query="textFilter" /></span>
          <button
            type="button"
            class="plugin-log-copy"
            :aria-label="t('plugins.logs.copyLine')"
            :title="t('plugins.logs.copyLine')"
            data-test="plugin-log-copy-line"
            @click="copyLogs(entry)"
          >
            <span class="i-ph-copy" aria-hidden="true" />
          </button>
          <ManualCopy v-if="failedCopy?.line === entry" :text="failedCopy.payload" />
          <em v-if="entry.truncated">{{ t('plugins.logs.truncated') }}</em>
        </li>
      </ol>
    </template>
    <div v-else-if="!loading && entries.length && hasLocalFilters" class="plugin-log-viewer__empty-box">
      <p class="plugin-log-viewer__empty">{{ t('plugins.logs.emptyFiltered') }}</p>
      <BaseButton variant="secondary" size="sm" @click="clearFilters">{{ t('plugins.logs.clearFilters') }}</BaseButton>
    </div>
    <p v-else-if="!loading && !entries.length && !error" class="plugin-log-viewer__empty">{{ t('plugins.logs.emptyAll') }}</p>

    <div v-if="moreError" class="plugin-log-viewer__error" role="alert" data-test="plugin-log-older-error">
      <span>{{ moreError }}</span>
      <BaseButton variant="secondary" size="sm" data-test="plugin-log-retry-older" @click="loadMore">{{ t('plugins.common.retry') }}</BaseButton>
    </div>
    <div v-else-if="nextCursor && entries.length" class="plugin-log-viewer__footer">
      <BaseButton
        variant="secondary"
        size="sm"
        :loading="loadingMore"
        :disabled="loading || loadingMore"
        data-test="plugin-log-load-more"
        @click="loadMore"
      >
        {{ loadingMore ? t('plugins.logs.loadingMore') : t('plugins.logs.loadMore') }}
      </BaseButton>
    </div>
  </div>
</template>

<style scoped>
.plugin-log-viewer {
  display: grid;
  gap: var(--space-3);
  min-width: 0;
  container: plugin-logs / inline-size;
}

.plugin-log-viewer__filter {
  display: grid;
  gap: var(--space-1-5);
  min-width: 0;
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
}

.plugin-log-viewer__filter :deep(.base-select) { width: 100%; }
.plugin-log-viewer__control-plane {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  min-height: 2.25rem;
  cursor: pointer;
}

.plugin-log-viewer__control-plane input { width: 1rem; height: 1rem; margin: 0; accent-color: var(--color-primary); }

.plugin-log-viewer__meta {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-1) var(--space-3);
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  font-variant-numeric: tabular-nums;
}

.plugin-log-viewer__live,
.plugin-log-viewer__level-pill {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1-5);
  min-height: 1.875rem;
  padding: var(--space-0-5) var(--space-2-5);
  border: 1px solid transparent;
  border-radius: var(--radius-full);
  font: inherit;
  font-weight: var(--font-medium);
}

.plugin-log-viewer__live {
  background: var(--color-success-soft);
  color: var(--color-success-text);
}

.plugin-log-viewer__live::before {
  content: '';
  width: 6px;
  height: 6px;
  border-radius: 50%;
  background: currentColor;
}

.plugin-log-viewer__level-pill { cursor: pointer; }
.plugin-log-viewer__level-pill:hover,
.plugin-log-viewer__level-pill.is-active { border-color: currentColor; }

.plugin-log-viewer__level-pill--error {
  color: var(--color-danger-text);
  background: var(--color-danger-soft);
}

.plugin-log-viewer__level-pill--warning {
  color: var(--color-warning-text);
  background: var(--color-warning-soft);
}

.plugin-log-viewer__error {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 0.5rem 0.75rem;
  margin: 0;
  color: var(--color-danger-text);
  background: var(--color-danger-soft);
  border-radius: var(--radius-md);
  padding: var(--space-2) var(--space-3);
  overflow-wrap: anywhere;
  font-size: var(--text-sm);
}

.plugin-log-viewer__empty {
  margin: 0;
  padding: 1.1rem 0.5rem;
  color: var(--color-text-muted);
  font-size: var(--text-sm);
  text-align: center;
}

.plugin-log-viewer__empty-box {
  display: grid;
  justify-items: center;
  gap: var(--space-2);
  padding: 0.75rem 0.5rem;
}

.plugin-log-viewer__footer {
  display: flex;
  justify-content: center;
  padding-top: 0.25rem;
}

.plugin-log-list {
  margin: 0;
  padding: 0;
  list-style: none;
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-lg);
  box-shadow: var(--shadow-sm);
  overflow: clip;
}

/* Time, level and node line up in columns; the text takes the rest. */
.plugin-log-list li {
  display: grid;
  grid-template-columns: auto minmax(0, 1fr) auto;
  gap: var(--space-0-5) var(--space-4);
  align-items: baseline;
  min-width: 0;
  padding: var(--space-2) var(--space-3) var(--space-2) var(--space-4);
}

.plugin-log-list li + li { border-top: 1px solid var(--color-border-subtle); }

.plugin-log-list li:is(:hover, :focus-within) { background: var(--color-bg-subtle); }
.plugin-log-list li[data-level-group="error"] { box-shadow: inset 3px 0 var(--color-danger-mark); }
.plugin-log-list li[data-level-group="warning"] { box-shadow: inset 3px 0 var(--color-warning-mark); }
.plugin-log-list .manual-copy { grid-column: 1 / -1; min-width: 0; }

.plugin-log-copy {
  display: grid;
  place-items: center;
  align-self: start;
  grid-column: 3;
  grid-row: 1;
  width: 2rem;
  height: 2rem;
  padding: 0;
  border: none;
  border-radius: var(--radius-md);
  background: transparent;
  color: var(--color-text-tertiary);
  cursor: pointer;
}

.plugin-log-copy:is(:focus-visible, :hover) { color: var(--color-primary); background: var(--color-primary-100); }
.plugin-log-copy:focus-visible, .plugin-log-viewer__level-pill:focus-visible { outline: 2px solid var(--color-focus-ring); outline-offset: 1px; }

.plugin-log-list header {
  display: flex;
  align-items: baseline;
  gap: var(--space-3);
  min-width: 0;
  padding-top: var(--space-1);
}

.plugin-log-level {
  min-width: 4.25rem;
  font-family: var(--font-mono);
  font-size: var(--text-xs);
  text-transform: uppercase;
  color: var(--color-text-tertiary);
}

.plugin-log-level[data-tone="danger"] { color: var(--color-danger-text); font-weight: var(--font-semibold); }
.plugin-log-level[data-tone="warning"] { color: var(--color-warning-text); font-weight: var(--font-semibold); }

.plugin-log-list strong:not(.visually-hidden) {
  width: 8rem;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-size: var(--text-xs);
  font-weight: var(--font-normal);
  color: var(--color-text-secondary);
}

.plugin-log-list time {
  color: var(--color-text-tertiary);
  font-family: var(--font-mono);
  font-size: var(--text-xs);
  white-space: nowrap;
}

.plugin-log-list > li > span {
  color: var(--color-text-primary);
  font-size: var(--text-sm);
  line-height: 1.6;
  white-space: pre-wrap;
  font-family: var(--font-mono);
  overflow-wrap: anywhere;
}

.plugin-log-list em {
  grid-column: 2;
  color: var(--color-warning);
  font-size: var(--text-xs);
  font-style: normal;
}

@container plugin-logs (max-width: 46rem) {
  .plugin-log-list li {
    grid-template-columns: minmax(0, 1fr) auto;
    gap: var(--space-1);
    padding: var(--space-2) var(--space-2) var(--space-3) var(--space-3);
  }
  .plugin-log-list header { align-self: center; flex-wrap: wrap; gap: var(--space-0-5) var(--space-2); padding-top: 0; }
  .plugin-log-list strong:not(.visually-hidden) { width: auto; max-width: 100%; }
  .plugin-log-copy { grid-column: 2; }
  .plugin-log-list > li > span { grid-column: 1 / -1; padding-right: var(--space-1); }
  .plugin-log-level { min-width: 0; }
  .plugin-log-list em { grid-column: 1; }
}
</style>
