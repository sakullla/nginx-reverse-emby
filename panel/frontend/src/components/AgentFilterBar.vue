<template>
  <FilterToolbar
    class="agent-filter-bar"
    :search="searchQuery"
    :search-placeholder="t('agents.filter.searchPlaceholder')"
    :search-label="t('agents.filter.searchLabel')"
    :chips="chips"
    :filter-count="chips.length"
    @update:search="(value) => emit('update:searchQuery', value)"
    @remove-chip="removeChip"
    @clear-all="emit('clear-filters')"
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

      <div class="agent-filter-bar__field" data-field-key="sort">
        <span id="agent-filter-sort-label" class="agent-filter-bar__label">{{ t('agents.filter.sortLabel') }}</span>
        <div class="sort-control">
          <div class="agent-filter-bar__options sort-select" role="group" :aria-label="t('agents.filter.sortFieldAria')">
            <button
              v-for="option in sortOptions"
              :key="option.value"
              type="button"
              class="agent-filter-bar__option"
              :class="{ 'agent-filter-bar__option--active': sortField === option.value }"
              :aria-pressed="sortField === option.value ? 'true' : 'false'"
              :data-value="option.value"
              @click="emit('update:sortField', option.value)"
            >{{ option.label }}</button>
          </div>
          <button
            type="button"
            class="sort-order-btn"
            :title="sortOrder === 'asc' ? t('agents.filter.sortAscTitle') : t('agents.filter.sortDescTitle')"
            :aria-label="sortOrder === 'asc' ? t('agents.filter.sortAscAria') : t('agents.filter.sortDescAria')"
            :aria-pressed="sortOrder === 'asc' ? 'true' : 'false'"
            @click="emit('toggle-sort-order')"
          >
            <span :class="sortOrder === 'asc' ? 'i-ph-sort-ascending' : 'i-ph-sort-descending'" aria-hidden="true"></span>
          </button>
        </div>
      </div>
    </template>

    <template #actions>
      <slot name="actions" />
      <div class="view-toggle" role="group" :aria-label="t('agents.filter.viewAria')">
        <button
          type="button"
          class="view-toggle__btn"
          :class="{ active: view === 'list' }"
          :title="t('agents.filter.viewList')"
          :aria-label="t('agents.filter.viewList')"
          :aria-pressed="view === 'list' ? 'true' : 'false'"
          @click="emit('update:view', 'list')"
        >
          <span class="i-ph-list-bullets" aria-hidden="true"></span>
        </button>
        <button
          type="button"
          class="view-toggle__btn"
          :class="{ active: view === 'monitor' }"
          :title="t('agents.filter.viewMonitor')"
          :aria-label="t('agents.filter.viewMonitor')"
          :aria-pressed="view === 'monitor' ? 'true' : 'false'"
          @click="emit('update:view', 'monitor')"
        >
          <span class="i-ph-squares-four" aria-hidden="true"></span>
        </button>
      </div>
    </template>
  </FilterToolbar>
</template>

<script setup>
import { computed } from 'vue'
import { useI18n } from '../i18n/index.js'
import FilterToolbar from './base/FilterToolbar.vue'

// Nodes list filters on the shared FilterToolbar: the search box stays
// visible; status, mode, tag and sort live in the Filters popover (bottom
// drawer on phones); active conditions show as removable chips. The owner
// (useAgentFilters) keeps the state and the URL query.
const props = defineProps({
  view: { type: String, required: true },
  searchQuery: { type: String, default: '' },
  statusFilter: { type: String, required: true },
  modeFilter: { type: String, required: true },
  tagFilter: { type: String, required: true },
  sortField: { type: String, required: true },
  sortOrder: { type: String, required: true },
  availableTags: { type: Array, default: () => [] },
  hasActiveFilters: { type: Boolean, default: false },
})

const emit = defineEmits([
  'update:view', 'update:searchQuery', 'update:statusFilter', 'update:modeFilter', 'update:tagFilter',
  'update:sortField', 'update:sortOrder', 'clear-filters', 'toggle-sort-order',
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
  { value: 'online', label: t('agents.status.online') },
  { value: 'offline', label: t('agents.status.offline') },
  { value: 'failed', label: t('agents.status.failed') },
  { value: 'pending', label: t('agents.status.pending') },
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

const chips = computed(() => filterFields.value
  .filter((field) => field.value)
  .map((field) => {
    const option = field.options.find((item) => item.value === field.value)
    return { key: field.key, label: `${field.label}: ${option?.label || field.value}` }
  }))

const CHIP_EVENTS = {
  status: 'update:statusFilter',
  mode: 'update:modeFilter',
  tag: 'update:tagFilter',
}

function removeChip(key) {
  const event = CHIP_EVENTS[key]
  if (event) emit(event, '')
}
</script>

<style scoped>
.agent-filter-bar__field {
  display: grid;
  gap: var(--space-1-5);
}

.agent-filter-bar__label {
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
}

.agent-filter-bar__options {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-1-5);
}

.agent-filter-bar__option {
  min-height: 2rem;
  padding: 0 var(--space-3);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-pill);
  background: var(--color-bg-surface);
  color: var(--color-text-secondary);
  font: inherit;
  font-size: var(--text-sm);
  cursor: pointer;
  transition: background-color var(--duration-fast) var(--ease-default), border-color var(--duration-fast) var(--ease-default), color var(--duration-fast) var(--ease-default);
}

.agent-filter-bar__option:hover {
  border-color: var(--color-border-strong);
  color: var(--color-text-primary);
}

.agent-filter-bar__option:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.agent-filter-bar__option--active,
.agent-filter-bar__option--active:hover {
  border-color: transparent;
  background: var(--color-primary-100);
  color: var(--color-primary);
  font-weight: var(--font-medium);
}

.sort-control {
  display: flex;
  align-items: flex-start;
  gap: var(--space-2);
}

.sort-select {
  flex: 1 1 auto;
  min-width: 0;
}

.sort-order-btn,
.view-toggle__btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  padding: 0;
  border: 0;
  color: var(--color-text-secondary);
  cursor: pointer;
  transition: background-color var(--duration-fast) var(--ease-default), color var(--duration-fast) var(--ease-default);
}

.sort-order-btn {
  width: var(--control-height-md);
  height: var(--control-height-md);
  flex-shrink: 0;
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-control);
  background: var(--color-bg-surface);
  font-size: 1.125rem;
}

.sort-order-btn:hover {
  border-color: var(--color-border-strong);
  color: var(--color-primary);
}

.view-toggle {
  display: inline-flex;
  gap: 2px;
  padding: 3px;
  border-radius: var(--radius-control);
  background: var(--color-bg-subtle);
}

.view-toggle__btn {
  width: 2rem;
  height: calc(var(--control-height-md) - 6px);
  border-radius: calc(var(--radius-control) - 3px);
  background: transparent;
  font-size: 1rem;
}

.view-toggle__btn:hover {
  color: var(--color-text-primary);
}

.view-toggle__btn.active {
  background: var(--color-bg-surface);
  color: var(--color-primary);
  box-shadow: var(--shadow-xs);
}

.sort-order-btn:focus-visible,
.view-toggle__btn:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}
</style>
