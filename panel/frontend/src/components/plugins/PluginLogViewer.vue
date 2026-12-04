<script setup>
import { computed, onBeforeUnmount, onMounted, ref, useId, watch } from 'vue'
import { fetchPluginLogs } from '../../api/plugins'
import { sanitizePluginText } from '../../api/pluginSecurity'
import { formatPanelDateTime, panelTimeZone } from '../../utils/panelDateTime.js'
import BaseBadge from '../base/BaseBadge.vue'
import BaseSelect from '../base/BaseSelect.vue'

const CONTROL_PLANE_AGENT_ID = 'control-plane'
const CONTROL_PLANE_LABEL = '控制面'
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
const agentID = ref('')
const loading = ref(false)
const error = ref('')
const levelFilter = ref('')
const textFilter = ref('')
const autoRefresh = ref(false)
let generation = 0
let controller = null
let autoRefreshTimer = 0
let consecutiveLoadFailures = 0

const levelOptions = [
  { value: '', label: '全部级别' },
  { value: 'error', label: '错误' },
  { value: 'warning', label: '警告' },
  { value: 'info', label: '信息' },
  { value: 'debug', label: '调试' }
]

const agentFilterId = `plugin-log-agent-${useId()}`
const levelFilterId = `plugin-log-level-${useId()}`

const agentSelectOptions = computed(() => [
  { value: '', label: '全部可见 Agent' },
  ...agentOptions.value.map((agent) => ({
    value: agent.id,
    label: agentLabel(agent.id)
  }))
])

function levelGroup(level) {
  const value = String(level || '').toLowerCase()
  if (['error', 'fatal', 'panic'].includes(value)) return 'error'
  if (['warning', 'warn'].includes(value)) return 'warning'
  if (['debug', 'trace'].includes(value)) return 'debug'
  return 'info'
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

onMounted(() => load(true))
watch(() => [props.pluginId, props.instanceId], () => {
  const hadFilter = agentID.value !== ''
  agentID.value = ''
  entries.value = []
  error.value = ''
  if (!hadFilter) load(true)
})
watch(agentID, () => load(true))
watch(autoRefresh, (enabled) => {
  stopAutoRefresh()
  if (enabled) {
    // Only failures observed while polling count toward stopping auto refresh.
    consecutiveLoadFailures = 0
    autoRefreshTimer = window.setInterval(() => load(), AUTO_REFRESH_INTERVAL_MS)
  }
})
onBeforeUnmount(() => {
  stopAutoRefresh()
  controller?.abort()
})

function stopAutoRefresh() {
  if (!autoRefreshTimer) return
  window.clearInterval(autoRefreshTimer)
  autoRefreshTimer = 0
}

async function load(selectionChanged = false) {
  if (loading.value && !selectionChanged) return
  if (selectionChanged) controller?.abort()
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
    entries.value = [...page.entries]
      .sort((left, right) => {
        const leftTime = Date.parse(left?.created_at || '') || 0
        const rightTime = Date.parse(right?.created_at || '') || 0
        return rightTime - leftTime
      })
      .slice(0, DEFAULT_LOG_LIMIT)
  } catch (cause) {
    if (requestGeneration === generation && cause?.name !== 'AbortError' && cause?.code !== 'ERR_CANCELED') {
      error.value = sanitizePluginText(cause?.message || '读取运行日志失败')
      consecutiveLoadFailures += 1
      // Stop polling a log backend that keeps failing so auto refresh never
      // retries forever; the manual agent filter or remount restarts it.
      if (autoRefresh.value && consecutiveLoadFailures >= AUTO_REFRESH_FAILURE_LIMIT) autoRefresh.value = false
    }
  } finally {
    if (requestGeneration === generation) loading.value = false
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
  if (id === CONTROL_PLANE_AGENT_ID) return CONTROL_PLANE_LABEL
  const match = agentOptions.value.find((item) => item.id === id)
  const name = String(match?.name || '').trim()
  return name || id
}

function formatStamp(value) {
  return formatPanelDateTime(value)
}

function displayMessage(value) {
  const text = String(value || '').replace(/^\d{4}\/\d{2}\/\d{2} \d{2}:\d{2}:\d{2}(?:[.,]\d+)?\s+/, '').trim()
  return text || '无日志正文'
}
</script>

<template>
  <div class="plugin-log-viewer">
    <div class="plugin-log-viewer__toolbar">
      <div class="plugin-log-viewer__filter">
        <label :for="agentFilterId">Agent 过滤</label>
        <BaseSelect
          :id="agentFilterId"
          v-model="agentID"
          :options="agentSelectOptions"
          aria-label="Agent 过滤"
          data-test="plugin-log-agent-filter"
        />
      </div>
      <div class="plugin-log-viewer__filter">
        <label :for="levelFilterId">级别过滤</label>
        <BaseSelect
          :id="levelFilterId"
          v-model="levelFilter"
          :options="levelOptions"
          aria-label="级别过滤"
          data-test="plugin-log-level-filter"
        />
      </div>
      <label class="plugin-log-viewer__filter">
        <span>文本过滤</span>
        <input
          v-model="textFilter"
          type="search"
          placeholder="搜索日志正文 / Agent"
          aria-label="搜索日志正文或 Agent"
          data-test="plugin-log-text-filter"
          @keydown.esc.prevent="textFilter = ''"
        >
      </label>
      <label class="plugin-log-viewer__auto">
        <input v-model="autoRefresh" type="checkbox" data-test="plugin-log-auto-refresh">
        <span>自动刷新</span>
      </label>
    </div>

    <p v-if="error" class="plugin-log-viewer__error" role="alert">{{ error }}</p>
    <p v-else-if="loading && !entries.length" class="plugin-log-viewer__empty">正在读取运行日志…</p>
    <ol v-else-if="filteredEntries.length" class="plugin-log-list">
      <li v-for="(entry, index) in filteredEntries" :key="`${entry.created_at}-${index}`" :data-level="entry.level">
        <header>
          <BaseBadge :tone="levelTone(entry.level)" size="sm">{{ entry.level || 'info' }}</BaseBadge>
          <strong>{{ agentLabel(entry.agent_id) }}</strong>
          <time :datetime="entry.created_at" :title="entry.created_at" :data-timezone="panelTimeZone">{{ formatStamp(entry.created_at) }}</time>
        </header>
        <span>{{ displayMessage(entry.message) }}</span>
        <em v-if="entry.truncated">已截断</em>
      </li>
    </ol>
    <p v-else-if="!loading && entries.length && (levelFilter || textFilter.trim())" class="plugin-log-viewer__empty">没有匹配的日志条目。</p>
    <p v-else-if="!loading && !entries.length" class="plugin-log-viewer__empty">暂无宿主持久化运行日志。</p>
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

.plugin-log-viewer__filter {
  display: grid;
  gap: 0.35rem;
  flex: 0 1 12rem;
  min-width: 0;
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
}

.plugin-log-viewer__filter :deep(.base-select) {
  width: 100%;
}

.plugin-log-viewer__filter input {
  min-width: 0;
  width: 100%;
  padding: 0.55rem 0.7rem;
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-md);
  background: var(--color-bg-canvas);
  color: var(--color-text-primary);
  font: inherit;
}

.plugin-log-viewer__auto {
  display: inline-flex;
  align-items: center;
  gap: 0.4rem;
  min-height: 2.4rem;
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
  cursor: pointer;
  user-select: none;
}

.plugin-log-viewer__auto input {
  width: 1rem;
  height: 1rem;
  accent-color: var(--color-primary);
}

.plugin-log-viewer__error {
  margin: 0;
  padding: 0.65rem 0.8rem;
  border-radius: var(--radius-lg);
  background: var(--color-danger-50);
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

.plugin-log-list {
  display: grid;
  gap: 0.5rem;
  margin: 0;
  padding: 0;
  list-style: none;
}

.plugin-log-list li {
  display: grid;
  gap: 0.35rem;
  min-width: 0;
  padding: 0.7rem 0.8rem;
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-lg);
  background: color-mix(in srgb, var(--color-bg-subtle) 45%, var(--color-bg-surface));
}

.plugin-log-list li[data-level='error'],
.plugin-log-list li[data-level='fatal'] {
  border-color: color-mix(in srgb, var(--color-danger) 28%, var(--color-border-subtle));
}

.plugin-log-list li[data-level='warning'],
.plugin-log-list li[data-level='warn'] {
  border-color: color-mix(in srgb, var(--color-warning) 28%, var(--color-border-subtle));
}

.plugin-log-list header {
  display: flex;
  align-items: center;
  gap: 0.45rem;
  min-width: 0;
}

.plugin-log-list strong {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-size: 0.8125rem;
}

.plugin-log-list time {
  margin-left: auto;
  color: var(--color-text-muted);
  font-family: var(--font-mono);
  font-size: 0.7rem;
  white-space: nowrap;
}

.plugin-log-list span {
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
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

  .plugin-log-list header {
    flex-wrap: wrap;
  }

  .plugin-log-list time {
    margin-left: 0;
    width: 100%;
  }
}
</style>
