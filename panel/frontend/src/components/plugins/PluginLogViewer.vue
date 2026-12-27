<script setup>
import { computed, onBeforeUnmount, onMounted, ref, useId, watch } from 'vue'
import { fetchPluginLogs } from '../../api/plugins'
import { sanitizePluginText } from '../../api/pluginSecurity'
import { copyText } from '../../utils/clipboard.js'
import { useI18n } from '../../i18n'
import { formatPanelDateTime, panelTimeZone } from '../../utils/panelDateTime.js'
import { messageStore } from '../../stores/messages'
import BaseButton from '../base/BaseButton.vue'
import BaseSelect from '../base/BaseSelect.vue'
import NodePicker from '../pickers/NodePicker.vue'

const { t } = useI18n()

const CONTROL_PLANE_AGENT_ID = 'control-plane'
const DEFAULT_LOG_LIMIT = 50
const AUTO_REFRESH_INTERVAL_MS = 10000
const AUTO_REFRESH_FAILURE_LIMIT = 3

const props = defineProps({
  pluginId: { type: String, required: true },
  instanceId: { type: String, required: true },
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
  for (const entry of entries.value) {
    push(entry?.agent_id, '')
  }
  return options
})

const entries = ref([])
const nextCursor = ref('')
const agentID = ref('')
const loading = ref(false)
const loadingMore = ref(false)
const error = ref('')
const levelFilter = ref('')
const textFilter = ref('')
const autoRefresh = ref(false)
const copied = ref(false)
let generation = 0
let controller = null
let moreController = null
let autoRefreshTimer = 0
let copiedTimer = 0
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
const hasActiveFilters = computed(() => Boolean(agentID.value || hasLocalFilters.value))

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
watch(agentID, () => load({ force: true, resetCursor: true }))
watch(autoRefresh, (enabled) => {
  stopAutoRefresh()
  if (enabled) {
    consecutiveLoadFailures = 0
    autoRefreshTimer = window.setInterval(() => load(), AUTO_REFRESH_INTERVAL_MS)
  }
})
onBeforeUnmount(() => {
  stopAutoRefresh()
  if (copiedTimer) window.clearTimeout(copiedTimer)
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
  if (resetCursor) {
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
    entries.value = sortEntriesDesc(page?.entries).slice(0, DEFAULT_LOG_LIMIT)
    nextCursor.value = String(page?.next_cursor || '').trim()
  } catch (cause) {
    if (requestGeneration === generation && cause?.name !== 'AbortError' && cause?.code !== 'ERR_CANCELED') {
      error.value = sanitizePluginText(cause?.message || t('plugins.logs.loadFailed'))
      consecutiveLoadFailures += 1
      if (autoRefresh.value && consecutiveLoadFailures >= AUTO_REFRESH_FAILURE_LIMIT) autoRefresh.value = false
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
  loadingMore.value = true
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
    nextCursor.value = String(page?.next_cursor || '').trim()
  } catch (cause) {
    if (requestGeneration === generation && cause?.name !== 'AbortError' && cause?.code !== 'ERR_CANCELED') {
      error.value = sanitizePluginText(cause?.message || t('plugins.logs.loadMoreFailed'))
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

async function copyVisibleLogs() {
  if (!filteredEntries.value.length) return
  const payload = filteredEntries.value
    .map((entry) => `[${formatStamp(entry.created_at)}] [${entry.level || 'info'}] [${agentLabel(entry.agent_id)}] ${displayMessage(entry.message)}`)
    .join('\n')
  const result = await copyText(payload)
  if (result.ok) {
    copied.value = true
    if (copiedTimer) window.clearTimeout(copiedTimer)
    copiedTimer = window.setTimeout(() => { copied.value = false }, 2000)
    messageStore.success(t('plugins.logs.copiedCount', { count: filteredEntries.value.length }))
  } else {
    messageStore.error(result.error || t('plugins.logs.copyFailed'))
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

function agentLabel(agentID) {
  const id = String(agentID || '').trim()
  if (id === CONTROL_PLANE_AGENT_ID) return t('plugins.logs.controlPlane')
  const match = agentOptions.value.find((item) => item.id === id)
  const name = String(match?.name || '').trim()
  return name || id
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
    <div class="plugin-log-viewer__toolbar">
      <div class="plugin-log-viewer__filter">
        <label :for="agentFilterId">{{ t('plugins.logs.agentFilter') }}</label>
        <div class="plugin-log-viewer__node-filter">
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
          <button
            v-if="showControlPlaneFilter"
            type="button"
            class="plugin-log-viewer__control-plane"
            :class="{ 'plugin-log-viewer__control-plane--active': agentID === CONTROL_PLANE_AGENT_ID }"
            :aria-pressed="agentID === CONTROL_PLANE_AGENT_ID ? 'true' : 'false'"
            data-test="plugin-log-control-plane"
            @click="toggleControlPlane"
          >
            {{ t('plugins.logs.controlPlane') }}
          </button>
        </div>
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
      <label class="plugin-log-viewer__filter">
        <span>{{ t('plugins.logs.textFilter') }}</span>
        <span class="plugin-log-viewer__search">
          <span class="i-ph-magnifying-glass plugin-log-viewer__search-icon" aria-hidden="true"></span>
          <input
            v-model="textFilter"
            type="search"
            :placeholder="t('plugins.logs.textPlaceholder')"
            :aria-label="t('plugins.logs.textAria')"
            data-test="plugin-log-text-filter"
            @keydown.esc.prevent="textFilter = ''"
          >
          <button
            v-if="textFilter"
            type="button"
            class="plugin-log-viewer__search-clear"
            :aria-label="t('plugins.logs.clearSearchAria')"
            data-test="plugin-log-text-clear"
            @click.prevent="textFilter = ''"
          >
            <span class="i-ph-x" aria-hidden="true"></span>
          </button>
        </span>
      </label>
      <div class="plugin-log-viewer__controls">
        <label class="plugin-log-viewer__auto" :class="{ 'is-active': autoRefresh }">
          <input v-model="autoRefresh" type="checkbox" data-test="plugin-log-auto-refresh">
          <span class="plugin-log-viewer__auto-dot" aria-hidden="true"></span>
          <span>{{ t('plugins.logs.autoRefresh') }}</span>
        </label>
        <BaseButton
          variant="ghost"
          size="sm"
          :loading="loading"
          :disabled="loading"
          data-test="plugin-log-refresh"
          @click="load({ force: true })"
        >
          {{ t('plugins.common.refresh') }}
        </BaseButton>
        <BaseButton
          v-if="hasActiveFilters"
          variant="ghost"
          size="sm"
          data-test="plugin-log-clear-filters"
          @click="clearFilters"
        >
          {{ t('plugins.logs.clearFilters') }}
        </BaseButton>
        <BaseButton
          variant="ghost"
          size="sm"
          :disabled="!filteredEntries.length"
          data-test="plugin-log-copy"
          @click="copyVisibleLogs"
        >
          {{ copied ? t('plugins.common.copied') : t('plugins.logs.copyLogs') }}
        </BaseButton>
      </div>
    </div>

    <div v-if="entries.length" class="plugin-log-viewer__meta" data-test="plugin-log-meta">
      <div class="plugin-log-viewer__meta-left">
        <span>
          {{ t('plugins.logs.loadedCount', { count: entries.length }) }}<template v-if="hasLocalFilters">{{ t('plugins.logs.matchedCount', { count: filteredEntries.length }) }}</template>
        </span>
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
      <span>{{ nextCursor ? t('plugins.logs.hasMore') : t('plugins.logs.allLoaded') }}</span>
    </div>

    <div v-if="error" class="plugin-log-viewer__error" role="alert" data-test="plugin-log-error">
      <span>{{ error }}</span>
      <BaseButton variant="secondary" size="sm" :disabled="loading" data-test="plugin-log-retry" @click="load({ force: true })">{{ t('plugins.common.retry') }}</BaseButton>
    </div>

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
            <span class="plugin-log-level" :data-tone="levelTone(entry.level)">{{ entry.level || 'info' }}</span>
            <strong>{{ agentLabel(entry.agent_id) }}</strong>
            <time :datetime="entry.created_at" :title="entry.created_at" :data-timezone="panelTimeZone">{{ formatStamp(entry.created_at) }}</time>
          </header>
          <span data-i18n-ignore>{{ displayMessage(entry.message) }}</span>
          <em v-if="entry.truncated">{{ t('plugins.logs.truncated') }}</em>
        </li>
      </ol>
    </template>
    <div v-else-if="!loading && entries.length && hasLocalFilters" class="plugin-log-viewer__empty-box">
      <p class="plugin-log-viewer__empty">{{ t('plugins.logs.emptyFiltered') }}</p>
      <BaseButton variant="secondary" size="sm" @click="clearFilters">{{ t('plugins.logs.clearFilters') }}</BaseButton>
    </div>
    <p v-else-if="!loading && !entries.length && !error" class="plugin-log-viewer__empty">{{ t('plugins.logs.emptyAll') }}</p>

    <div v-if="nextCursor && entries.length" class="plugin-log-viewer__footer">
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
}

.plugin-log-viewer__toolbar {
  display: flex;
  flex-wrap: wrap;
  align-items: end;
  gap: 0.65rem 0.85rem;
}

.plugin-log-viewer__node-filter {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  min-width: 0;
}

.plugin-log-viewer__node-filter > :first-child {
  flex: 1 1 auto;
  min-width: 0;
}

.plugin-log-viewer__control-plane {
  flex: none;
  padding: var(--space-1) var(--space-2);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-sm);
  background: var(--color-bg-surface);
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  cursor: pointer;
}

.plugin-log-viewer__control-plane--active {
  border-color: var(--color-primary);
  color: var(--color-primary);
}

.plugin-log-viewer__control-plane:focus-visible {
  outline: 2px solid var(--color-primary);
  outline-offset: 2px;
}

.plugin-log-viewer__filter {
  display: grid;
  gap: 0.35rem;
  flex: 0 1 16rem;
  min-width: 0;
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
}

.plugin-log-viewer__filter :deep(.base-select) {
  width: 100%;
}

.plugin-log-viewer__search {
  position: relative;
  display: flex;
  align-items: center;
  min-width: 0;
}

.plugin-log-viewer__search-icon {
  position: absolute;
  left: 0.65rem;
  color: var(--color-text-tertiary);
  font-size: 0.9rem;
  pointer-events: none;
}

.plugin-log-viewer__filter input {
  min-width: 0;
  width: 100%;
  min-height: var(--control-height-sm, 2.25rem);
  padding: 0.45rem 1.9rem 0.45rem 2rem;
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-control, var(--radius-md));
  background: var(--color-bg-surface);
  color: var(--color-text-primary);
  font: inherit;
  font-size: var(--text-sm);
  transition: border-color var(--duration-fast) var(--ease-default);
}

.plugin-log-viewer__filter input:focus-visible {
  outline: none;
  border-color: var(--color-primary);
  box-shadow: var(--shadow-focus);
}

.plugin-log-viewer__search-clear {
  position: absolute;
  right: 0.35rem;
  display: inline-grid;
  place-items: center;
  width: 1.4rem;
  height: 1.4rem;
  padding: 0;
  border: 0;
  border-radius: var(--radius-full);
  background: transparent;
  color: var(--color-text-tertiary);
  cursor: pointer;
}

.plugin-log-viewer__search-clear:hover {
  background: var(--color-bg-hover);
  color: var(--color-text-primary);
}

.plugin-log-viewer__controls {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0.5rem;
  margin-left: auto;
}

.plugin-log-viewer__auto {
  display: inline-flex;
  align-items: center;
  gap: 0.4rem;
  min-height: 2rem;
  padding: 0 var(--space-2);
  border: 0;
  border-radius: var(--radius-sm);
  background: transparent;
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  cursor: pointer;
  user-select: none;
  transition: background var(--duration-fast) var(--ease-default),
    color var(--duration-fast) var(--ease-default);
}

.plugin-log-viewer__auto:hover {
  background: var(--color-bg-hover);
}

.plugin-log-viewer__auto.is-active {
  background: var(--color-success-50, var(--color-success-subtle));
  color: var(--color-success-text, var(--color-success));
}

.plugin-log-viewer__auto input {
  width: 0.9rem;
  height: 0.9rem;
  margin: 0;
  accent-color: var(--color-primary);
}

.plugin-log-viewer__auto-dot {
  width: 6px;
  height: 6px;
  border-radius: var(--radius-full);
  background: var(--color-text-muted);
}

.plugin-log-viewer__auto.is-active .plugin-log-viewer__auto-dot {
  background: var(--color-success);
}

.plugin-log-viewer__meta {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 0.4rem 0.75rem;
  color: var(--color-text-muted);
  font-size: var(--text-xs);
  font-variant-numeric: tabular-nums;
}

.plugin-log-viewer__meta-left {
  display: inline-flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0.45rem;
}

.plugin-log-viewer__level-pill {
  display: inline-flex;
  align-items: center;
  padding: var(--space-0-5) var(--space-1-5);
  border: 0;
  border-radius: var(--radius-sm);
  background: transparent;
  font: inherit;
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  cursor: pointer;
}

.plugin-log-viewer__level-pill:hover {
  text-decoration: underline;
  text-underline-offset: 3px;
}

.plugin-log-viewer__level-pill--error {
  color: var(--color-danger-text, var(--color-danger));
}

.plugin-log-viewer__level-pill--error.is-active {
  background: var(--color-danger-50, var(--color-danger-subtle));
}

.plugin-log-viewer__level-pill--warning {
  color: var(--color-warning-text, var(--color-warning));
}

.plugin-log-viewer__level-pill--warning.is-active {
  background: var(--color-warning-50, var(--color-warning-subtle));
}

.plugin-log-viewer__error {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 0.5rem 0.75rem;
  margin: 0;
  padding: 0.65rem 0.8rem;
  border: 1px solid color-mix(in srgb, var(--color-danger) 28%, transparent);
  border-radius: var(--radius-lg);
  background: var(--color-danger-subtle);
  color: var(--color-danger);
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
  display: grid;
  gap: 0;
  max-height: 28rem;
  overflow-y: auto;
  overscroll-behavior: contain;
  margin: 0;
  padding: 0;
  list-style: none;
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-card);
  background: var(--color-bg-surface);
}

.plugin-log-list li {
  display: grid;
  gap: var(--space-1-5);
  min-width: 0;
  padding: var(--space-3) var(--space-4);
  border: 0;
  border-radius: 0;
  background: transparent;
  transition: background-color var(--duration-fast) var(--ease-default);
}

.plugin-log-list li + li {
  border-top: 1px solid var(--color-border-subtle);
}

.plugin-log-list li:hover {
  background: var(--color-bg-subtle);
}

.plugin-log-list header {
  display: flex;
  align-items: baseline;
  gap: var(--space-2-5);
  min-width: 0;
}

.plugin-log-level {
  font-family: var(--font-mono);
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
  text-transform: uppercase;
  letter-spacing: 0.02em;
  color: var(--color-text-muted);
  flex-shrink: 0;
}

.plugin-log-level[data-tone="danger"] {
  color: var(--color-danger);
}

.plugin-log-level[data-tone="warning"] {
  color: var(--color-warning);
}

.plugin-log-level[data-tone="primary"] {
  color: var(--color-text-secondary);
}

.plugin-log-list strong {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  color: var(--color-text-secondary);
}

.plugin-log-list time {
  margin-left: auto;
  color: var(--color-text-muted);
  font-family: var(--font-mono);
  font-size: var(--text-xs);
  white-space: nowrap;
}

.plugin-log-list > li > span {
  color: var(--color-text-primary);
  font-size: var(--text-sm);
  line-height: 1.6;
  font-family: var(--font-mono);
  overflow-wrap: anywhere;
}

.plugin-log-list em {
  color: var(--color-warning);
  font-size: 0.75rem;
  font-style: normal;
}

@media (max-width: 42rem) {
  .plugin-log-viewer__toolbar,
  .plugin-log-viewer__filter {
    width: 100%;
    flex-basis: 100%;
  }

  .plugin-log-viewer__controls {
    width: 100%;
    margin-left: 0;
  }

  .plugin-log-list header {
    flex-wrap: wrap;
  }

  .plugin-log-list time {
    margin-left: 0;
    width: 100%;
  }
}
</style>
