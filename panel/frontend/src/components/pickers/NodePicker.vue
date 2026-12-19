<template>
  <ResourcePicker
    ref="pickerRef"
    v-model:search="search"
    v-model:filters="filters"
    class="node-picker"
    :kind="kind"
    :model-value="modelValue"
    :multiple="multiple"
    :items="source.items.value"
    :total="source.total.value"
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
    :empty-value="emptyValue"
    :placeholder="placeholder || pickerText('nodePlaceholder')"
    :search-placeholder="searchPlaceholder || pickerText('nodeSearch')"
    :aria-label="ariaLabel || pickerText('nodeLabel')"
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
  >
    <template #option="{ item, reason }">
      <span class="node-picker__dot" :class="`node-picker__dot--${statusOf(item).tone}`" aria-hidden="true" />
      <span class="node-picker__main">
        <span class="node-picker__name">{{ item.name || item.id }}<span class="node-picker__sr">{{ ` · ${statusOf(item).label}` }}</span></span>
        <span class="node-picker__meta">{{ reason || item.host || item.id }}</span>
      </span>
      <span v-if="item.tags && item.tags.length" class="node-picker__tags">
        <span v-for="tag in item.tags.slice(0, 2)" :key="tag" class="node-picker__tag">{{ tag }}</span>
        <span v-if="item.tags.length > 2" class="node-picker__tag node-picker__tag--more">+{{ item.tags.length - 2 }}</span>
      </span>
    </template>
  </ResourcePicker>
</template>

<script setup>
// Node (agent) picker backed by GET /agents/options: server-side search and
// status/tag filters, infinite pages of 50, ids lookup for the selected and
// recent chips, and "select all matching" through ids_only.
import { computed, ref, watch } from 'vue'
import ResourcePicker from './ResourcePicker.vue'
import { pickerText } from './pickerMessages.js'
import { nodeStatus } from './pickerStatus.js'
import { useRecentPicks } from './recentPicks.js'
import { fetchAllMatchingAgentIds, useAgentOptions, useAgentOptionsByIds } from '../../hooks/useAgentOptions'

const props = defineProps({
  modelValue: { type: [String, Array], default: '' },
  multiple: { type: Boolean, default: false },
  // Offline nodes stay visible but cannot be picked.
  requireOnline: { type: Boolean, default: false },
  kind: { type: String, default: 'node' },
  // Fixed server-side tag filter, and optional tag chips offered in the popover.
  tag: { type: String, default: '' },
  tags: { type: Array, default: () => [] },
  // Initial status chip: all | online | offline.
  status: { type: String, default: 'all' },
  // Extra per-scene rule: (item) => reason string when it cannot be picked.
  disabledItem: { type: Function, default: null },
  emptyValue: { type: String, default: '' },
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
const filters = ref({ status: props.status || 'all', tag: '' })
watch(() => props.status, (value) => {
  filters.value = { ...filters.value, status: value || 'all' }
})

const activeTag = computed(() => filters.value.tag || props.tag || '')

const source = useAgentOptions({
  q: search,
  status: computed(() => filters.value.status),
  tag: activeTag,
  pageSize: computed(() => props.pageSize),
  enabled: open,
  debounceMs: props.debounceMs
})

const selectedIds = computed(() => {
  const value = props.modelValue
  if (Array.isArray(value)) return value.filter(Boolean)
  return value ? [value] : []
})
const recentPicks = useRecentPicks(props.kind)
const selectedLookup = useAgentOptionsByIds(selectedIds)
const recentLookup = useAgentOptionsByIds(computed(() => recentPicks.keys.value.map(String)), { enabled: open })

const knownItems = computed(() => [
  ...(recentLookup.data.value?.items || []),
  ...(selectedLookup.data.value?.items || [])
])

const filterGroups = computed(() => {
  const groups = [{
    key: 'status',
    label: pickerText('statusFilter'),
    options: [
      { value: 'all', label: pickerText('filterAll') },
      { value: 'online', label: pickerText('statusOnline') },
      { value: 'offline', label: pickerText('statusOffline') }
    ]
  }]
  const tagOptions = (props.tags || []).map((tag) => String(tag)).filter(Boolean)
  if (tagOptions.length) {
    groups.push({
      key: 'tag',
      label: pickerText('tagFilter'),
      options: [{ value: '', label: pickerText('filterAll') }, ...tagOptions.map((tag) => ({ value: tag, label: tag }))]
    })
  }
  return groups
})

function itemKey(item) {
  return item?.id
}

function itemLabel(item) {
  return item?.name || item?.id || ''
}

function statusOf(item) {
  return nodeStatus(item)
}

function reasonFor(item) {
  if (props.requireOnline && statusOf(item).key === 'offline') return pickerText('nodeOfflineReason')
  return props.disabledItem ? props.disabledItem(item) || '' : ''
}

async function fetchAllIds() {
  let status = filters.value.status
  if (props.requireOnline) {
    if (status === 'offline') return { ids: [], total: 0, truncated: false }
    status = 'online'
  }
  return fetchAllMatchingAgentIds({ q: source.searchQuery.value, status, tag: activeTag.value })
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
.node-picker__dot {
  flex: 0 0 auto;
  width: var(--status-dot-size, 8px);
  height: var(--status-dot-size, 8px);
  border-radius: var(--radius-full);
  background: var(--color-text-muted);
}

.node-picker__dot--success {
  background: var(--color-success);
}

.node-picker__dot--warning {
  background: var(--color-warning);
}

.node-picker__dot--danger {
  background: var(--color-danger);
}

.node-picker__main {
  display: flex;
  flex: 1 1 auto;
  flex-direction: column;
  min-width: 0;
  line-height: 1.3;
}

.node-picker__name,
.node-picker__meta {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.node-picker__name {
  color: var(--color-text-primary);
}

.node-picker__meta {
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
}

.node-picker__sr {
  position: absolute;
  width: 1px;
  height: 1px;
  overflow: hidden;
  clip: rect(0 0 0 0);
  white-space: nowrap;
}

.node-picker__tags {
  display: inline-flex;
  flex: 0 1 auto;
  gap: var(--space-1);
  min-width: 0;
  overflow: hidden;
}

.node-picker__tag {
  max-width: 6rem;
  padding: 0 var(--space-1-5);
  overflow: hidden;
  border-radius: var(--radius-sm);
  background: var(--color-bg-subtle);
  color: var(--color-text-secondary);
  font-size: var(--text-2xs, 11px);
  line-height: 1.6;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.node-picker__tag--more {
  flex: 0 0 auto;
}
</style>
