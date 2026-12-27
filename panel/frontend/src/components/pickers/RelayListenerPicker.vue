<template>
  <ResourcePicker
    ref="pickerRef"
    v-model:search="search"
    v-model:filters="filters"
    class="relay-listener-picker"
    :kind="kind"
    :model-value="modelValue"
    :multiple="multiple"
    :items="items"
    :total="source.total.value + (showDirect ? 1 : 0)"
    :has-more="Boolean(source.hasNextPage.value)"
    :loading="Boolean(source.isLoading.value)"
    :loading-more="Boolean(source.isFetchingNextPage.value)"
    :searching="Boolean(source.isFetching.value) && !source.isFetchingNextPage.value && !source.isLoading.value"
    :error="source.error.value || null"
    :known-items="knownItems"
    :item-key="itemKey"
    :item-label="itemLabel"
    :disabled-reason="reasonFor"
    :filter-groups="filterGroups"
    :fetch-all-ids="multiple ? fetchAllIds : null"
    :select-all-count="selectAllCount"
    :recent="!downloadForAgent"
    :recent-filter="inScope"
    :empty-value="emptyValue"
    :empty-text="downloadForAgent && !search.trim() ? t('agents.edit.downloadEmpty') : ''"
    :placeholder="placeholder || pickerText('listenerPlaceholder')"
    :search-placeholder="searchPlaceholder || pickerText('listenerSearch')"
    :aria-label="ariaLabel || pickerText('listenerLabel')"
    :aria-describedby="ariaDescribedby"
    :id="id"
    :disabled="disabled"
    :invalid="invalid"
    :clearable="clearable"
    :max-chips="maxChips"
    :item-height="48"
    @update:model-value="emit('update:modelValue', $event)"
    @change="emit('change', $event)"
    @load-more="loadMore"
    @retry="retry"
    @open="open = true"
    @close="open = false"
    @intent="prefetch"
  >
    <template v-if="!agentId && !downloadForAgent" #filters>
      <div class="relay-listener-picker__node-filter" role="group" :aria-label="pickerText('nodeFilter')">
        <span class="relay-listener-picker__filter-label" aria-hidden="true">{{ pickerText('nodeFilter') }}</span>
        <NodePicker
          v-model="nodeFilter"
          class="relay-listener-picker__node-select"
          kind="relay_listener_node_filter"
          :placeholder="pickerText('allNodes')"
          :aria-label="pickerText('nodeFilter')"
        />
      </div>
    </template>
    <template #option="{ item, reason }">
      <span v-if="item.id === 0" class="relay-listener-picker__name">{{ item.name }}</span>
      <span v-else class="relay-listener-picker__main">
        <span class="relay-listener-picker__title">
          <span class="relay-listener-picker__id">#{{ item.id }}</span>
          <span class="relay-listener-picker__name">{{ item.name || endpointOf(item) }}</span>
        </span>
        <span class="relay-listener-picker__meta">{{ reason || metaOf(item) }}</span>
      </span>
      <span v-if="!downloadForAgent || (item.id && statusOf(item).key !== 'enabled')" class="relay-listener-picker__status">
        <span class="relay-listener-picker__dot" :class="`relay-listener-picker__dot--${statusOf(item).tone}`" aria-hidden="true" />
        {{ statusOf(item).label }}
      </span>
    </template>
  </ResourcePicker>
</template>

<script setup>
// Relay listener picker backed by GET /relay-listeners/options. Listeners
// already used by another hop of the same chain stay visible but disabled
// ("已在第 N 跳使用"), so the user sees why they cannot be picked.
import { computed, ref } from 'vue'
import { useQuery, useQueryClient } from '@tanstack/vue-query'
import * as api from '../../api'
import ResourcePicker from './ResourcePicker.vue'
import NodePicker from './NodePicker.vue'
import { pickerText } from './pickerMessages.js'
import { listenerStatus } from './pickerStatus.js'
import { useRecentPicks } from './recentPicks.js'
import {
  RELAY_LISTENER_OPTIONS_QUERY_KEY,
  fetchAllMatchingRelayListenerIds,
  prefetchRelayListenerOptions,
  useRelayListenerOptions,
  useRelayListenerOptionsByIds
} from '../../hooks/useRelayListenerOptions'
import { useAuthState } from '../../context/useAuthState'
import { useI18n } from '../../i18n'

const props = defineProps({
  modelValue: { type: [Number, String, Array], default: null },
  multiple: { type: Boolean, default: false },
  kind: { type: String, default: 'relay_listener' },
  // Listener ids used by the hops of the chain, in hop order: entry i is hop
  // i + 1 (null for an empty hop). Entries may also be { id, hop }.
  excludeIds: { type: Array, default: () => [] },
  // Fixed node filter (agent id); empty means every node and offers a node
  // filter inside the popover instead.
  agentId: { type: String, default: '' },
  // Single-hop panel download. The server scopes results to eligible peers.
  downloadForAgent: { type: String, default: '' },
  // Tag chips offered in the popover (for example from facets).
  tags: { type: Array, default: () => [] },
  // Disabled listeners stay visible but cannot be picked.
  requireEnabled: { type: Boolean, default: false },
  disabledItem: { type: Function, default: null },
  emptyValue: { type: [Number, String], default: null },
  placeholder: { type: String, default: '' },
  searchPlaceholder: { type: String, default: '' },
  ariaLabel: { type: String, default: '' },
  ariaDescribedby: { type: String, default: '' },
  id: { type: String, default: '' },
  disabled: { type: Boolean, default: false },
  invalid: { type: Boolean, default: false },
  clearable: { type: Boolean, default: true },
  maxChips: { type: Number, default: 3 },
  pageSize: { type: Number, default: 50 },
  debounceMs: { type: Number, default: undefined }
})

const emit = defineEmits(['update:modelValue', 'change'])

const pickerRef = ref(null)
const open = ref(false)
const search = ref('')
const filters = ref({ enabled: 'all', tag: '' })
// Node chosen in the popover's node filter (only without a fixed agentId).
const nodeFilter = ref('')
const scopeAgentId = computed(() => props.agentId || nodeFilter.value || '')
const activeTag = computed(() => filters.value.tag || '')

const enabledFilter = computed(() => {
  if (filters.value.enabled === 'enabled') return true
  if (filters.value.enabled === 'disabled') return false
  return undefined
})

const queryClient = useQueryClient()
const { hasToken } = useAuthState()
const { t } = useI18n()
const downloadForAgent = computed(() => props.downloadForAgent)

const source = useRelayListenerOptions({
  q: search,
  agentId: scopeAgentId,
  downloadForAgent,
  enabled: enabledFilter,
  tag: activeTag,
  pageSize: computed(() => props.pageSize),
  queryEnabled: open,
  debounceMs: props.debounceMs
})

const direct = computed(() => ({ id: 0, name: t('agents.edit.downloadDirect') }))
const showDirect = computed(() => downloadForAgent.value && !search.value.trim() && source.items.value.length > 0)
const items = computed(() => showDirect.value ? [direct.value, ...source.items.value] : source.items.value)

function prefetch() {
  if (!hasToken.value) return
  prefetchRelayListenerOptions(queryClient, {
    q: search.value,
    agentId: scopeAgentId.value,
    downloadForAgent: downloadForAgent.value,
    enabled: enabledFilter.value,
    tag: activeTag.value,
    pageSize: props.pageSize
  })
}

const selectedIds = computed(() => {
  const value = props.modelValue
  const list = Array.isArray(value) ? value : [value]
  return list.filter((id) => id !== null && id !== undefined && id !== '' && id !== 0)
})
const selectedSet = computed(() => new Set(selectedIds.value.map(String)))

// listener id → hop number (1-based) for every other hop of the chain.
const usedHops = computed(() => {
  const map = new Map()
  props.excludeIds.forEach((entry, index) => {
    const id = entry && typeof entry === 'object' ? entry.id : entry
    if (id === null || id === undefined || id === '') return
    const hop = entry && typeof entry === 'object' && Number(entry.hop) > 0 ? Number(entry.hop) : index + 1
    const key = String(id)
    if (!map.has(key)) map.set(key, hop)
  })
  return map
})

const recentPicks = useRecentPicks(props.kind)
const selectedLookup = useRelayListenerOptionsByIds(selectedIds, { downloadForAgent })
const recentLookup = useRelayListenerOptionsByIds(computed(() => recentPicks.keys.value), {
  enabled: computed(() => open.value && !downloadForAgent.value)
})

const knownItems = computed(() => {
  const selected = selectedLookup.data.value?.items || []
  if (!downloadForAgent.value) return [...(recentLookup.data.value?.items || []), ...selected]
  const id = selectedIds.value[0]
  if (!id || selected.some((item) => item.id === id)) return [direct.value, ...selected]
  const name = selectedLookup.isFetching.value ? `Relay #${id}` : t('agents.edit.downloadUnknown', { id })
  return [direct.value, { id, name }]
})

const filterGroups = computed(() => {
  if (downloadForAgent.value) return []
  const groups = [{
    key: 'enabled',
    label: pickerText('statusFilter'),
    options: [
      { value: 'all', label: pickerText('filterAll') },
      { value: 'enabled', label: pickerText('statusEnabled') },
      { value: 'disabled', label: pickerText('statusDisabled') }
    ]
  }]
  const tagOptions = [...new Set((props.tags || []).map((tag) => String(tag)).filter(Boolean))]
  if (tagOptions.length) {
    groups.push({
      key: 'tag',
      label: pickerText('tagFilter'),
      options: [{ value: '', label: pickerText('filterAll') }, ...tagOptions.map((tag) => ({ value: tag, label: tag }))]
    })
  }
  return groups
})

// Recent picks follow the node scope (fixed agentId or the node filter), so
// a listener on another node is never offered here.
function inScope(item) {
  const agent = scopeAgentId.value
  return !agent || item?.agent_id === agent
}

function itemKey(item) {
  return item?.id
}

function endpointOf(item) {
  if (!item) return ''
  const host = item.host || '*'
  return item.port ? `${host}:${item.port}` : host
}

function itemLabel(item) {
  if (!item) return ''
  if (downloadForAgent.value) return [item.agent_name || item.agent_id, item.name || endpointOf(item)].filter(Boolean).join(' · ')
  return `#${item.id} ${item.name || endpointOf(item)}`.trim()
}

function metaOf(item) {
  return [endpointOf(item), item?.agent_name || item?.agent_id].filter(Boolean).join(' · ')
}

function statusOf(item) {
  return listenerStatus(item)
}

function usedReason(id) {
  const key = String(id)
  if (selectedSet.value.has(key) && !props.multiple) return ''
  const hop = usedHops.value.get(key)
  if (hop === undefined) return ''
  return pickerText('listenerUsedReason', { hop })
}

function reasonFor(item) {
  const used = usedReason(item?.id)
  if (used) return used
  if (props.requireEnabled && item?.enabled === false) return pickerText('listenerDisabledReason')
  return props.disabledItem ? props.disabledItem(item) || '' : ''
}

// Enabled filter for "select all matching": with requireEnabled only
// enabled listeners can be picked (null: nothing can be picked).
const selectableEnabled = computed(() => {
  if (!props.requireEnabled) return enabledFilter.value
  return enabledFilter.value === false ? null : true
})
const usedIdList = computed(() => [...usedHops.value.keys()].map(Number).filter((id) => Number.isFinite(id)).sort((a, b) => a - b))

// The list total counts disabled and already-used listeners, which select
// all skips. When either can be in the list, ask the server for the exact
// selectable count (one-row page, same filters, used hops excluded).
const countParams = computed(() => {
  const params = { page: 1, pageSize: 1 }
  const q = String(source.searchQuery.value || '').trim()
  if (q) params.q = q
  if (scopeAgentId.value) params.agentId = scopeAgentId.value
  if (downloadForAgent.value) params.downloadForAgent = downloadForAgent.value
  if (typeof selectableEnabled.value === 'boolean') params.enabled = selectableEnabled.value
  if (activeTag.value) params.tag = activeTag.value
  if (usedIdList.value.length) params.excludeIds = usedIdList.value
  return params
})
const needsExactCount = computed(() => props.multiple
  && selectableEnabled.value !== null
  && (usedIdList.value.length > 0 || (props.requireEnabled && enabledFilter.value === undefined)))
const countQuery = useQuery({
  queryKey: computed(() => [RELAY_LISTENER_OPTIONS_QUERY_KEY, 'selectable-count', countParams.value]),
  queryFn: () => api.fetchRelayListenerOptions(countParams.value),
  enabled: computed(() => open.value && needsExactCount.value),
  shallow: true
})

// null: the list total is exact. While the exact count loads the action
// stays hidden (0) instead of showing a number select all would not reach;
// if the count fails it falls back to the list total.
const selectAllCount = computed(() => {
  if (!props.multiple) return null
  if (selectableEnabled.value === null) return 0
  if (!needsExactCount.value) return null
  if (countQuery.isError.value) return null
  const total = countQuery.data.value?.total
  return total == null ? 0 : Math.max(0, Number(total) || 0)
})

async function fetchAllIds() {
  const enabled = selectableEnabled.value
  if (enabled === null) return { ids: [], total: 0, truncated: false }
  const result = await fetchAllMatchingRelayListenerIds({ q: source.searchQuery.value, agentId: scopeAgentId.value, downloadForAgent, enabled, tag: activeTag.value })
  const ids = (result?.ids || []).filter((id) => !usedHops.value.has(String(id)))
  return { ...result, ids }
}

function loadMore() {
  if (source.hasNextPage.value && !source.isFetchingNextPage.value) source.fetchNextPage()
}

function retry() {
  if (source.isFetchNextPageError?.value) source.fetchNextPage()
  else source.refetch()
}

defineExpose({
  open: () => pickerRef.value?.open(),
  close: () => pickerRef.value?.close(),
  focus: () => pickerRef.value?.focus()
})
</script>

<style scoped>
.relay-listener-picker__node-filter {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  min-width: 0;
}

.relay-listener-picker__filter-label {
  flex: 0 0 auto;
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
}

.relay-listener-picker__node-select {
  flex: 1 1 auto;
  min-width: 0;
}

.relay-listener-picker__main {
  display: flex;
  flex: 1 1 auto;
  flex-direction: column;
  min-width: 0;
  line-height: 1.3;
}

.relay-listener-picker__title {
  display: flex;
  gap: var(--space-1-5);
  min-width: 0;
}

.relay-listener-picker__id {
  flex: 0 0 auto;
  color: var(--color-text-tertiary);
  font-family: var(--font-mono);
  font-size: var(--text-xs);
  line-height: inherit;
}

.relay-listener-picker__name,
.relay-listener-picker__meta {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.relay-listener-picker__name {
  color: var(--color-text-primary);
}

.relay-listener-picker__meta {
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
}

.relay-listener-picker__status {
  display: inline-flex;
  flex: 0 0 auto;
  align-items: center;
  gap: var(--space-1);
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
}

.relay-listener-picker__dot {
  width: var(--status-dot-size, 8px);
  height: var(--status-dot-size, 8px);
  border-radius: var(--radius-full);
  background: var(--color-text-muted);
}

.relay-listener-picker__dot--success {
  background: var(--color-success);
}

.relay-listener-picker__dot--warning {
  background: var(--color-warning);
}

.relay-listener-picker__dot--danger {
  background: var(--color-danger);
}
</style>
