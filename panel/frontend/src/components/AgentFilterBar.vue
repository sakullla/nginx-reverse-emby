<template>
  <FilterToolbar
    class="agent-filter-bar"
    compact
    :search="searchQuery"
    :search-placeholder="t('agents.filter.searchPlaceholder')"
    :search-label="t('agents.filter.searchLabel')"
    :chips="chips"
    :filter-count="filterChips.length"
    @update:search="(value) => emit('update:searchQuery', value)"
    @remove-chip="removeChip"
    @clear-all="clearAll"
  >
    <template #after-segments>
      <div class="agent-filter-bar__status">
        <AgentStatusFilters
          :model-value="statusFilter"
          :counts="counts"
          @update:model-value="emit('update:statusFilter', $event)"
        />
      </div>
    </template>

    <template #filters>
      <div
        v-for="field in filterFields"
        :key="field.key"
        class="agent-filter-bar__field"
        :data-field-key="field.key"
      >
        <span :id="`agent-filter-${field.key}-label`" class="agent-filter-bar__label">{{ field.label }}</span>
        <div class="agent-filter-bar__options" role="group" :aria-labelledby="`agent-filter-${field.key}-label`">
          <button
            v-for="option in field.options"
            :key="option.value"
            type="button"
            class="agent-filter-bar__option"
            :class="{ 'agent-filter-bar__option--active': field.value === option.value }"
            :aria-pressed="field.value === option.value ? 'true' : 'false'"
            :data-value="option.value"
            @click="setFilter(field.key, option.value)"
          >{{ option.label }}</button>
        </div>
      </div>
    </template>

    <template #actions>
      <ViewToggle
        :view="view"
        card-value="monitor"
        test-prefix="agents-view"
        @update:view="emit('update:view', $event)"
      />
    </template>
    <template #more>
      <ListMoreMenu
        :can-bulk="canBulk"
        :bulk-mode="bulkMode"
        :view="view"
        card-value="monitor"
        :sort="sortField"
        :sort-options="sortOptions"
        :sort-order="sortOrder"
        :items="moreItems"
        @toggle-bulk="emit('toggle-bulk')"
        @update:view="emit('update:view', $event)"
        @update:sort="setSort"
        @update:sort-order="emit('update:sortOrder', $event)"
        @select="onMoreSelect"
      />
    </template>
  </FilterToolbar>
</template>

<script setup>
import { computed } from 'vue'
import ListMoreMenu from './common/ListMoreMenu.vue'
import ViewToggle from './common/ViewToggle.vue'
import AgentStatusFilters from './agent/AgentStatusFilters.vue'
import { DEFAULT_AGENT_SORT, defaultAgentSortOrder } from '../hooks/useAgentFilters'
import { useI18n } from '../i18n/index.js'
import FilterToolbar from './base/FilterToolbar.vue'

// Nodes list filters on the shared FilterToolbar: the search box and the
// status counts, which are the status filter, stay visible; mode and tag live
// in the Filters popover (bottom drawer on phones). The layout switch also
// remains available in More. Mode, tag and a non-default sort show as
// removable chips. The owner (useAgentFilters) keeps the state and the URL query.

const props = defineProps({
  view: { type: String, required: true },
  searchQuery: { type: String, default: '' },
  statusFilter: { type: String, required: true },
  conditions: { type: Object, default: () => ({}) },
  counts: { type: Object, default: () => ({}) },
  modeFilter: { type: String, required: true },
  tagFilter: { type: String, required: true },
  sortField: { type: String, required: true },
  sortOrder: { type: String, required: true },
  availableTags: { type: Array, default: () => [] },
  canBulk: { type: Boolean, default: false },
  bulkMode: { type: Boolean, default: false },
  refreshing: { type: Boolean, default: false },
})

const emit = defineEmits([
  'update:view', 'update:searchQuery', 'update:statusFilter', 'update:modeFilter', 'update:tagFilter',
  'update:conditions', 'update:sortField', 'update:sortOrder', 'clear-filters', 'toggle-bulk', 'refresh',
])

const { t } = useI18n()

const sortOptions = computed(() => [
  { value: 'status', label: t('agents.filter.sortStatus') },
  { value: 'last_seen_at', label: t('agents.filter.sortLastSeen') },
  { value: 'name', label: t('agents.filter.sortName') },
  { value: 'services_count', label: t('agents.filter.sortServicesTotal') },
  { value: 'web_services_count', label: t('agents.filter.sortWebServices') },
  { value: 'port_services_count', label: t('agents.filter.sortPortServices') },
])

const modeOptions = computed(() => [
  { value: '', label: t('agents.filter.all') },
  { value: 'local', label: t('agents.mode.local') },
  { value: 'master', label: t('agents.mode.master') },
  { value: 'pull', label: t('agents.mode.pull') },
])

const filterFields = computed(() => {
  const options = (choices) => [
    { value: '', label: t('agents.filter.all') },
    ...Object.entries(choices).map(([value, key]) => ({ value, label: t(key) }))
  ]
  const duration = options({
    3600: 'agents.impact.hour', 86400: 'agents.impact.day', 604800: 'agents.impact.week'
  })
  const offlineFor = props.conditions.offline_for
  if (offlineFor && !duration.some(option => option.value === offlineFor)) {
    duration.push({ value: offlineFor, label: t('agents.impact.seconds', { count: offlineFor }) })
  }
  const fields = [
    { key: 'connection', label: t('agents.impact.connection'), value: props.conditions.connection || '', options: options({
      online: 'agents.impact.online', offline: 'agents.status.offline'
    }) },
    { key: 'offline_for', label: t('agents.impact.duration'), value: offlineFor || '', options: duration },
    { key: 'sync', label: t('agents.impact.sync'), value: props.conditions.sync || '', options: options({
      failed: 'agents.status.failed', pending: 'agents.status.pending', synced: 'agents.status.synced'
    }) },
    { key: 'upgrade', label: t('agents.impact.upgrade'), value: props.conditions.upgrade || '', options: options({
      1: 'agents.status.needsUpgrade', 0: 'agents.impact.noUpgrade'
    }) },
    { key: 'mode', label: t('agents.filter.modeLabel'), value: props.modeFilter, options: modeOptions.value },
  ]
  // Keep a stale tag filter removable even when no agent carries it anymore.
  const tags = [...props.availableTags]
  if (props.tagFilter && !tags.includes(props.tagFilter)) tags.push(props.tagFilter)
  if (tags.length) {
    fields.push({
      key: 'tag',
      label: t('agents.filter.tagLabel'),
      value: props.tagFilter,
      options: [{ value: '', label: t('agents.filter.all') }, ...tags.map((tag) => ({ value: tag, label: tag }))],
    })
  }
  return fields
})

const filterChips = computed(() => filterFields.value
  .filter((field) => field.value)
  .map((field) => {
    const option = field.options.find((item) => item.value === field.value)
    return { key: field.key, label: `${field.label}: ${option?.label || field.value}` }
  }))

const sortChip = computed(() => {
  if (props.sortField === DEFAULT_AGENT_SORT.field && props.sortOrder === DEFAULT_AGENT_SORT.order) return null
  const field = sortOptions.value.find((item) => item.value === props.sortField)?.label || props.sortField
  const order = t(props.sortOrder === 'asc' ? 'ui.listMore.ascending' : 'ui.listMore.descending')
  return { key: 'sort', label: `${t('agents.filter.sortLabel')}: ${field} · ${order}` }
})
const chips = computed(() => (sortChip.value ? [...filterChips.value, sortChip.value] : filterChips.value))

const moreItems = computed(() => [{
  id: 'refresh',
  label: t(props.refreshing ? 'agents.page.refreshing' : 'agents.page.refreshTitle'),
  icon: 'i-ph-arrow-clockwise',
  disabled: props.refreshing,
}])

function onMoreSelect(id) {
  if (id === 'refresh') emit('refresh')
}

function setSort(field) {
  emit('update:sortField', field)
  emit('update:sortOrder', defaultAgentSortOrder(field))
}

function resetSort() {
  emit('update:sortField', DEFAULT_AGENT_SORT.field)
  emit('update:sortOrder', DEFAULT_AGENT_SORT.order)
}

function clearAll() {
  if (sortChip.value) resetSort()
  emit('clear-filters')
}

function setFilter(key, value) {
  if (key === 'mode' || key === 'tag') return emit(`update:${key}Filter`, value)
  const next = { ...props.conditions, [key]: value }
  // A minimum offline duration requires an offline node. Avoid silently
  // applying conflicting presets when switching back to connected nodes.
  if (key === 'connection' && value === 'online') next.offline_for = ''
  if (key === 'offline_for' && value && next.connection === 'online') next.connection = ''
  if (value && (
    (props.statusFilter === 'offline' && next.connection === 'online') ||
    (['online', 'failed', 'pending'].includes(props.statusFilter) &&
      (next.connection === 'offline' || next.offline_for || next.sync)) ||
    (props.statusFilter === 'upgrade' && next.upgrade === '0')
  )) emit('update:statusFilter', '')
  emit('update:conditions', next)
}

function removeChip(key) {
  if (key === 'sort') return resetSort()
  setFilter(key, '')
}
</script>

<style scoped>
/* One row while the search box keeps a readable width. With longer labels or
   counts the status filter wraps, and the opposite margins (at least the width
   of the tools) make the tools wrap with it instead of alone. */
.agent-filter-bar { --tools-reserve: 18.5rem; }
.agent-filter-bar :deep(.filter-toolbar__search) { flex: 999 1 12.5rem; max-width: 32rem; }
.agent-filter-bar__status { flex: 1 0 auto; margin-inline-end: var(--tools-reserve); }
.agent-filter-bar :deep(.filter-toolbar__tools) { margin-inline-start: calc(-1 * var(--tools-reserve)); }

.agent-filter-bar__field {
  display: grid;
  gap: var(--space-2);
}

.agent-filter-bar__label {
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
}

.agent-filter-bar__options {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-1-5);
}

.agent-filter-bar__option {
  min-height: 2rem;
  padding: 0 var(--space-3);
  border: 0;
  border-radius: var(--radius-control);
  background: var(--color-bg-subtle);
  overflow-wrap: anywhere;
  color: var(--color-text-secondary);
  font: inherit;
  font-size: var(--text-sm);
  cursor: pointer;
  transition: background-color var(--duration-fast) var(--ease-default), color var(--duration-fast) var(--ease-default);
}

.agent-filter-bar__option:hover {
  background: var(--color-bg-hover);
  color: var(--color-text-primary);
}

.agent-filter-bar__option:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.agent-filter-bar__option--active,
.agent-filter-bar__option--active:hover {
  background: var(--color-primary-50);
  color: var(--color-primary);
  font-weight: var(--font-medium);
}

@media (max-width: 640px), (pointer: coarse) {
  .agent-filter-bar__option { min-height: 2.5rem; }
}

/* Beside the sidebar the status filter needs its own line. */
@media (max-width: 1319px) {
  .agent-filter-bar :deep(.filter-toolbar__search) { flex-grow: 1; max-width: none; }
  .agent-filter-bar :deep(.filter-toolbar__tools) { margin-inline-start: auto; }
  .agent-filter-bar__status { order: 1; flex: 0 0 auto; margin-inline-end: 0; max-width: 100%; }
}

@media (max-width: 640px) {
  .agent-filter-bar :deep(.filter-toolbar__search) { flex-basis: 10rem; }
  .agent-filter-bar__status { flex: 1 0 100%; }
}
</style>
