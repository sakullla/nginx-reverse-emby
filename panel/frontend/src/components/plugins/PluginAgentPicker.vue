<script setup>
import { computed, ref, useId } from 'vue'
import BaseButton from '../base/BaseButton.vue'
import { getAgentStatus, getAgentStatusLabel } from '../../utils/agentHelpers'
import { useI18n } from '../../i18n'

const { t } = useI18n()

const props = defineProps({
  modelValue: { type: Array, default: () => [] },
  agents: { type: Array, default: () => [] },
  multiple: { type: Boolean, default: true },
  disabled: { type: Boolean, default: false },
  listAriaLabel: { type: String, default: '' },
  searchPlaceholder: { type: String, default: '' },
  emptyText: { type: String, default: '' },
  noMatchText: { type: String, default: '' },
  inputName: { type: String, default: '' },
  itemTestId: { type: String, default: 'plugin-agent-picker-item' },
  searchTestId: { type: String, default: 'plugin-agent-picker-search' },
  filterTestIdPrefix: { type: String, default: 'plugin-agent-picker-filter' },
  selectAllTestId: { type: String, default: 'plugin-agent-picker-select-all' },
  clearFilterTestId: { type: String, default: 'plugin-agent-picker-clear-filters' },
  summaryTestId: { type: String, default: 'plugin-agent-picker-summary' },
})

const emit = defineEmits(['update:modelValue', 'change'])

const fallbackName = `plugin-agent-picker-${useId()}`
const query = ref('')
const statusFilter = ref('')

const resolvedListAriaLabel = computed(() => props.listAriaLabel || t('plugins.agentPicker.defaultListAria'))
const resolvedSearchPlaceholder = computed(() => props.searchPlaceholder || t('plugins.agentPicker.defaultSearchPlaceholder'))
const resolvedEmptyText = computed(() => props.emptyText || t('plugins.agentPicker.defaultEmptyText'))
const resolvedNoMatchText = computed(() => props.noMatchText || t('plugins.agentPicker.defaultNoMatchText'))

const statusOptions = computed(() => [
  { value: '', label: t('plugins.agentPicker.statuses.all') },
  { value: 'online', label: t('plugins.agentPicker.statuses.online') },
  { value: 'offline', label: t('plugins.agentPicker.statuses.offline') },
  { value: 'failed', label: t('plugins.agentPicker.statuses.failed') },
])

const resolvedInputName = computed(() => props.inputName || fallbackName)

const sortedAgents = computed(() => (Array.isArray(props.agents) ? props.agents : [])
  .filter((agent) => agent && String(agent.id || '').trim())
  .slice()
  .sort((left, right) => String(left.name || left.id).localeCompare(String(right.name || right.id))))

const visibleAgents = computed(() => {
  const normalizedQuery = query.value.trim().toLowerCase()
  return sortedAgents.value.filter((agent) => {
    if (statusFilter.value && getAgentStatus(agent) !== statusFilter.value) return false
    if (!normalizedQuery) return true
    return String(agent.name || '').toLowerCase().includes(normalizedQuery)
      || String(agent.id || '').toLowerCase().includes(normalizedQuery)
  })
})

const selectedIds = computed(() => {
  const raw = Array.isArray(props.modelValue) ? props.modelValue : []
  const unique = [...new Set(raw.map((id) => String(id || '').trim()).filter(Boolean))]
  return props.multiple ? unique : unique.slice(0, 1)
})

const selectedSet = computed(() => new Set(selectedIds.value))

const hasActiveFilters = computed(() => Boolean(query.value.trim() || statusFilter.value))

const allVisibleSelected = computed(() => (
  visibleAgents.value.length > 0
  && visibleAgents.value.every((agent) => selectedSet.value.has(agent.id))
))

const selectedAgent = computed(() => (
  sortedAgents.value.find((agent) => agent.id === selectedIds.value[0]) || null
))

const summaryText = computed(() => {
  const total = sortedAgents.value.length
  if (!props.multiple) {
    if (selectedAgent.value) {
      return t('plugins.agentPicker.summarySingleSelected', { name: selectedAgent.value.name || selectedAgent.value.id })
    }
    if (selectedIds.value.length) {
      return t('plugins.agentPicker.summarySingleSelected', { name: selectedIds.value[0] })
    }
    return t('plugins.agentPicker.summarySingleNone', { total })
  }
  return hasActiveFilters.value
    ? t('plugins.agentPicker.summaryMultiMatched', { selected: selectedIds.value.length, total, matched: visibleAgents.value.length })
    : t('plugins.agentPicker.summaryMulti', { selected: selectedIds.value.length, total })
})

function emitSelection(next) {
  emit('update:modelValue', next)
  emit('change', next)
}

const singleSelection = computed({
  get() {
    return selectedIds.value[0] || ''
  },
  set(value) {
    if (props.disabled) return
    const next = String(value || '').trim()
    emitSelection(next ? [next] : [])
  },
})

const multiSelection = computed({
  get() {
    return selectedIds.value
  },
  set(values) {
    if (props.disabled) return
    const next = [...new Set((Array.isArray(values) ? values : [])
      .map((id) => String(id || '').trim())
      .filter(Boolean))]
    emitSelection(next)
  },
})

function toggleVisibleAgents() {
  if (props.disabled || !props.multiple || !visibleAgents.value.length) return
  const visibleIds = visibleAgents.value.map((agent) => agent.id)
  if (allVisibleSelected.value) {
    const visibleSet = new Set(visibleIds)
    emitSelection(selectedIds.value.filter((id) => !visibleSet.has(id)))
    return
  }
  const next = new Set(selectedIds.value)
  for (const id of visibleIds) next.add(id)
  emitSelection([...next])
}

function resetFilters() {
  query.value = ''
  statusFilter.value = ''
}

defineExpose({ resetFilters })
</script>

<template>
  <div v-if="sortedAgents.length" class="plugin-agent-picker" data-test="plugin-agent-picker">
    <div class="plugin-agent-picker__toolbar">
      <label class="plugin-agent-picker__search">
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true">
          <circle cx="11" cy="11" r="7" />
          <path d="M20 20l-3.5-3.5" />
        </svg>
        <input
          v-model="query"
          type="search"
          :placeholder="resolvedSearchPlaceholder"
          :aria-label="resolvedSearchPlaceholder"
          :data-test="searchTestId"
          :disabled="disabled"
        >
      </label>
      <div class="plugin-agent-picker__filters" role="group" :aria-label="t('plugins.agentPicker.statusGroupAria')">
        <button
          v-for="option in statusOptions"
          :key="option.value || 'all'"
          type="button"
          class="plugin-agent-picker__filter"
          :class="{ 'plugin-agent-picker__filter--active': statusFilter === option.value }"
          :aria-pressed="statusFilter === option.value"
          :data-test="`${filterTestIdPrefix}-${option.value || 'all'}`"
          :disabled="disabled"
          @click="statusFilter = option.value"
        >
          {{ option.label }}
        </button>
      </div>
      <button
        v-if="multiple"
        type="button"
        class="plugin-agent-picker__filter"
        :class="{ 'plugin-agent-picker__filter--active': allVisibleSelected }"
        :data-test="selectAllTestId"
        :disabled="disabled || !visibleAgents.length"
        @click="toggleVisibleAgents"
      >
        {{ allVisibleSelected ? t('plugins.common.deselectAll') : t('plugins.common.selectAll') }}
      </button>
    </div>

    <div class="plugin-agent-picker__meta">
      <span class="plugin-agent-picker__summary" :data-test="summaryTestId">{{ summaryText }}</span>
      <button
        v-if="hasActiveFilters && visibleAgents.length"
        type="button"
        class="plugin-agent-picker__reset-link"
        :disabled="disabled"
        @click="resetFilters"
      >
        {{ t('plugins.common.clearFilters') }}
      </button>
    </div>

    <div
      v-if="visibleAgents.length"
      class="plugin-agent-picker__list"
      role="group"
      :aria-label="resolvedListAriaLabel"
      :aria-multiselectable="multiple ? 'true' : 'false'"
    >
      <label
        v-for="agent in visibleAgents"
        :key="agent.id"
        class="plugin-agent-picker__item"
        :class="{
          'plugin-agent-picker__item--selected': selectedSet.has(agent.id),
          [`plugin-agent-picker__item--${getAgentStatus(agent)}`]: true,
        }"
      >
        <input
          v-if="!multiple"
          v-model="singleSelection"
          type="radio"
          :name="resolvedInputName"
          :value="agent.id"
          :data-test="itemTestId"
          :disabled="disabled"
        >
        <input
          v-else
          v-model="multiSelection"
          type="checkbox"
          :name="resolvedInputName"
          :value="agent.id"
          :data-test="itemTestId"
          :disabled="disabled"
        >
        <span
          class="plugin-agent-picker__dot"
          :class="`plugin-agent-picker__dot--${getAgentStatus(agent)}`"
          aria-hidden="true"
        />
        <span class="plugin-agent-picker__copy">
          <strong>{{ agent.name || agent.id }}</strong>
          <small>{{ getAgentStatusLabel(getAgentStatus(agent)) }}</small>
        </span>
      </label>
    </div>

    <div v-else class="plugin-agent-picker__no-match" data-test="plugin-agent-picker-no-match">
      <p>{{ resolvedNoMatchText }}</p>
      <BaseButton
        v-if="hasActiveFilters"
        variant="secondary"
        size="sm"
        :data-test="clearFilterTestId"
        :disabled="disabled"
        @click="resetFilters"
      >
        {{ t('plugins.common.clearFilters') }}
      </BaseButton>
    </div>
  </div>
  <p v-else class="plugin-agent-picker__empty" data-test="plugin-agent-picker-empty">{{ resolvedEmptyText }}</p>
</template>

<style scoped>
.plugin-agent-picker {
  min-width: 0;
  overflow: hidden;
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-lg);
  background: var(--color-bg-surface);
}

.plugin-agent-picker__toolbar {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0.5rem 0.65rem;
  padding: 0.5rem 0.65rem;
  border-bottom: 1px solid var(--color-border-subtle);
  background: var(--color-bg-subtle);
}

.plugin-agent-picker__search {
  display: flex;
  align-items: center;
  gap: 0.4rem;
  flex: 1 1 10.5rem;
  min-width: 0;
  color: var(--color-text-muted);
}

.plugin-agent-picker__search input {
  flex: 1;
  min-width: 0;
  padding: 0.2rem 0;
  border: 0;
  background: transparent;
  color: var(--color-text-primary);
  font: inherit;
  font-size: var(--text-sm);
  outline: none;
}

.plugin-agent-picker__search input::-webkit-search-cancel-button {
  appearance: none;
}

.plugin-agent-picker__filters {
  display: flex;
  flex-wrap: wrap;
  gap: 0.25rem;
}

.plugin-agent-picker__filter {
  padding: var(--space-0-5) var(--space-2);
  border: 1px solid transparent;
  border-radius: var(--radius-md);
  background: var(--color-bg-surface);
  color: var(--color-text-secondary);
  font: inherit;
  font-size: var(--text-xs);
  cursor: pointer;
  transition: background-color var(--duration-fast) var(--ease-default),
    color var(--duration-fast) var(--ease-default);
}

.plugin-agent-picker__filter:hover:not(:disabled):not(.plugin-agent-picker__filter--active) {
  background: var(--color-bg-hover);
  color: var(--color-text-primary);
}

.plugin-agent-picker__filter--active {
  background: var(--color-primary);
  color: var(--color-text-inverse);
}

.plugin-agent-picker__filter:disabled {
  cursor: not-allowed;
  opacity: 0.6;
}

.plugin-agent-picker__filter:focus-visible,
.plugin-agent-picker__reset-link:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus, 0 0 0 2px var(--color-primary-subtle));
}

.plugin-agent-picker__meta {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2);
  padding: 0.35rem 0.7rem;
  border-bottom: 1px solid var(--color-border-subtle);
  background: color-mix(in srgb, var(--color-bg-subtle) 45%, var(--color-bg-surface));
  font-size: var(--text-xs);
  color: var(--color-text-muted);
  font-variant-numeric: tabular-nums;
}

.plugin-agent-picker__summary {
  min-width: 0;
  overflow-wrap: anywhere;
}

.plugin-agent-picker__reset-link {
  padding: 0.1rem 0.35rem;
  border: 0;
  border-radius: var(--radius-xs);
  background: transparent;
  color: var(--color-primary);
  font: inherit;
  font-size: var(--text-xs);
  cursor: pointer;
}

.plugin-agent-picker__reset-link:hover:not(:disabled) {
  text-decoration: underline;
}

.plugin-agent-picker__reset-link:disabled {
  opacity: 0.5;
  cursor: not-allowed;
}

.plugin-agent-picker__list {
  display: grid;
  max-height: 12.75rem;
  overflow: auto;
  min-width: 0;
}

.plugin-agent-picker__item {
  display: flex;
  align-items: center;
  gap: 0.55rem;
  margin: 0;
  min-height: 2.35rem;
  padding: 0 0.7rem;
  border: 0;
  border-bottom: 1px solid var(--color-border-subtle);
  background: transparent;
  cursor: pointer;
}

.plugin-agent-picker__item:last-child {
  border-bottom: 0;
}

.plugin-agent-picker__item:hover {
  background: var(--color-bg-hover);
}

.plugin-agent-picker__item--selected {
  background: color-mix(in srgb, var(--color-primary) 8%, transparent);
}

.plugin-agent-picker__item input {
  flex-shrink: 0;
  width: 0.9rem;
  height: 0.9rem;
  margin: 0;
  accent-color: var(--color-primary);
}

.plugin-agent-picker__dot {
  width: 7px;
  height: 7px;
  border-radius: 50%;
  flex-shrink: 0;
  background: var(--color-text-muted);
}

.plugin-agent-picker__dot--online {
  background: var(--color-success);
}

.plugin-agent-picker__dot--offline {
  background: var(--color-text-muted);
}

.plugin-agent-picker__dot--failed {
  background: var(--color-danger);
}

.plugin-agent-picker__dot--pending {
  background: var(--color-warning);
}

.plugin-agent-picker__copy {
  min-width: 0;
  flex: 1;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 0.75rem;
}

.plugin-agent-picker__item strong,
.plugin-agent-picker__item small {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.plugin-agent-picker__item strong {
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
}

.plugin-agent-picker__item small {
  font-size: var(--text-xs);
  color: var(--color-text-muted);
}

.plugin-agent-picker__no-match {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2);
  padding: 0.75rem;
  color: var(--color-text-muted);
  font-size: var(--text-sm);
}

.plugin-agent-picker__no-match p {
  margin: 0;
}

.plugin-agent-picker__empty {
  margin: 0;
  color: var(--color-text-muted);
  font-size: var(--text-sm);
}
</style>
