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
            @click="emit(field.event, option.value)"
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
        @update:sort="emit('update:sortField', $event)"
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
import { useI18n } from '../i18n/index.js'
import FilterToolbar from './base/FilterToolbar.vue'

// Nodes list filters on the shared FilterToolbar: the search box stays
// visible; status, mode and tag live in the Filters popover (bottom drawer on
// phones). The layout switch also remains available in More. Active filters
// and a non-default sort show as removable chips. The owner (useAgentFilters)
// keeps the state and the URL query.
const DEFAULT_SORT = { field: 'last_seen_at', order: 'desc' }

const props = defineProps({
  view: { type: String, required: true },
  searchQuery: { type: String, default: '' },
  statusFilter: { type: String, required: true },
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
  'update:sortField', 'update:sortOrder', 'clear-filters', 'toggle-bulk', 'refresh',
])

const { t } = useI18n()

const sortOptions = computed(() => [
  { value: 'last_seen_at', label: t('agents.filter.sortLastSeen') },
  { value: 'name', label: t('agents.filter.sortName') },
  { value: 'services_count', label: t('agents.filter.sortServicesTotal') },
  { value: 'web_services_count', label: t('agents.filter.sortWebServices') },
  { value: 'port_services_count', label: t('agents.filter.sortPortServices') },
])

const statusOptions = computed(() => [
  { value: '', label: t('agents.filter.all') },
  { value: 'online', label: t('agents.status.synced') },
  { value: 'offline', label: t('agents.status.offline') },
  { value: 'failed', label: t('agents.status.failed') },
  { value: 'pending', label: t('agents.status.pending') },
  { value: 'upgrade', label: t('agents.status.needsUpgrade') },
])

const modeOptions = computed(() => [
  { value: '', label: t('agents.filter.all') },
  { value: 'local', label: t('agents.mode.local') },
  { value: 'master', label: t('agents.mode.master') },
  { value: 'pull', label: t('agents.mode.pull') },
])

const filterFields = computed(() => {
  const fields = [
    { key: 'status', label: t('agents.filter.statusLabel'), value: props.statusFilter, event: 'update:statusFilter', options: statusOptions.value },
    { key: 'mode', label: t('agents.filter.modeLabel'), value: props.modeFilter, event: 'update:modeFilter', options: modeOptions.value },
  ]
  // Keep a stale tag filter removable even when no agent carries it anymore.
  const tags = [...props.availableTags]
  if (props.tagFilter && !tags.includes(props.tagFilter)) tags.push(props.tagFilter)
  if (tags.length) {
    fields.push({
      key: 'tag',
      label: t('agents.filter.tagLabel'),
      value: props.tagFilter,
      event: 'update:tagFilter',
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
  if (props.sortField === DEFAULT_SORT.field && props.sortOrder === DEFAULT_SORT.order) return null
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

function resetSort() {
  emit('update:sortField', DEFAULT_SORT.field)
  emit('update:sortOrder', DEFAULT_SORT.order)
}

function clearAll() {
  if (sortChip.value) resetSort()
  emit('clear-filters')
}

const CHIP_EVENTS = {
  status: 'update:statusFilter',
  mode: 'update:modeFilter',
  tag: 'update:tagFilter',
}

function removeChip(key) {
  if (key === 'sort') return resetSort()
  const event = CHIP_EVENTS[key]
  if (event) emit(event, '')
}
</script>

<style scoped>
.agent-filter-bar :deep(.filter-toolbar__bar) { flex-wrap: nowrap; }
.agent-filter-bar :deep(.filter-toolbar__search) { max-width: 32rem; }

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

@media (max-width: 640px) {
  .agent-filter-bar :deep(.filter-toolbar__search) { max-width: none; }
}
</style>
