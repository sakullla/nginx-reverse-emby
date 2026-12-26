<template>
  <div class="mcp-picker" :data-testid="dataTestid" role="group" :aria-label="label" :aria-busy="loading">
    <div v-if="!actions" class="mcp-picker__head">
      <strong>{{ label }}</strong>
      <button
        v-if="!loading && (selected.size || selectedOnly)"
        type="button"
        class="mcp-picker__filter"
        data-testid="mcp-picker-selected"
        :aria-pressed="selectedOnly"
        :disabled="disabled"
        @click="toggleSelected"
      >
        {{ selectedOnly ? t('mcpCenter.grant.showAll') : t('mcpCenter.grant.showSelected', { count: selected.size }) }}
      </button>
    </div>
    <div v-if="loading" role="status" class="mcp-picker__empty">{{ t('mcpCenter.grant.loadingOptions') }}</div>
    <template v-else>
      <BaseInput
        v-if="!actions && available.length"
        ref="searchInput"
        v-model="search"
        input-type="search"
        size="sm"
        :disabled="disabled"
        :aria-label="searchPlaceholder"
        :placeholder="searchPlaceholder"
      />
      <div v-if="available.length > 1" class="mcp-picker__batch">
        <label>
          <input
            type="checkbox"
            data-testid="mcp-picker-select-all"
            :checked="allChecked"
            :indeterminate="checkedCount > 0 && !allChecked"
            :disabled="disabled || !matches.length"
            @change="toggleMatching"
          />
          {{ t(search.trim() ? 'mcpCenter.grant.selectMatching' : 'mcpCenter.grant.selectAll', { count: matches.length }) }}
        </label>
        <span v-if="(actions || selectedOnly) && selected.size !== matches.length" role="status">{{ t('mcpCenter.grant.selectedCount', { count: selected.size }) }}</span>
      </div>
      <div v-if="matches.length" ref="list" class="mcp-picker__list" :class="{ 'mcp-picker__list--actions': actions }">
        <label v-for="(item, index) in matches.slice(0, limit)" :key="item.id" class="mcp-picker__option">
          <input
            type="checkbox"
            :value="item.id"
            :checked="selected.has(item.id)"
            :disabled="disabled"
            @change="toggleId(item.id, index)"
          />
          <span class="mcp-picker__main">
            <span class="mcp-picker__title">
              {{ item.label }}
              <code v-if="!actions && item.id !== item.label && item.label !== '#' + item.id">{{ numeric ? '#' + item.id : item.id }}</code>
            </span>
            <span v-if="item.meta" class="mcp-picker__meta" :title="item.meta">{{ item.meta }}</span>
          </span>
          <span v-if="item.statusLabel" class="mcp-picker__state" :class="{ 'is-warning': item.warning }">{{ item.statusLabel }}</span>
        </label>
        <BaseButton v-if="matches.length > limit" size="sm" variant="ghost" @click="showMore">
          {{ t('mcpCenter.grant.more') }}
        </BaseButton>
      </div>
      <div v-else class="mcp-picker__empty" role="status">
        {{ t(search.trim() ? 'mcpCenter.grant.noMatches' : 'mcpCenter.grant.noOptions') }}
        <BaseButton v-if="search.trim()" size="sm" variant="ghost" @click="resetSearch">{{ t('mcpCenter.clients.clear') }}</BaseButton>
      </div>
    </template>
  </div>
</template>

<script setup>
import { computed, nextTick, ref, watch } from 'vue'
import { BaseButton, BaseInput } from '../base'
import { useI18n } from '../../i18n'

const props = defineProps({
  modelValue: { type: Array, default: () => [] },
  options: { type: Array, default: () => [] },
  label: { type: String, required: true },
  loading: { type: Boolean, default: false },
  numeric: { type: Boolean, default: false },
  disabled: { type: Boolean, default: false },
  restrictTo: { type: Array, default: null },
  searchPlaceholder: { type: String, default: '' },
  actions: { type: Boolean, default: false },
  dataTestid: { type: String, default: '' }
})

const emit = defineEmits(['update:modelValue'])
const { t } = useI18n()
const pageSize = 80
const search = ref('')
const searchInput = ref(null)
const list = ref(null)
const selectedOnly = ref(false)
const limit = ref(pageSize)
const selected = computed(() => new Set(props.modelValue.map(String)))
const available = computed(() => {
  if (!props.restrictTo) return props.options
  const allowed = new Set(props.restrictTo.map(String))
  return props.options.filter(item => allowed.has(item.id))
})
const matches = computed(() => {
  const query = search.value.trim().toLowerCase()
  return available.value.filter(item => {
    if (selectedOnly.value && !selected.value.has(item.id)) return false
    if (!query) return true
    if (props.numeric && query.startsWith('#')) return item.id === query.slice(1)
    return [item.id, item.label, item.meta].some(part => part?.toLowerCase().includes(query))
  })
})
const checkedCount = computed(() => matches.value.filter(item => selected.value.has(item.id)).length)
const allChecked = computed(() => matches.value.length > 0 && checkedCount.value === matches.value.length)

watch([search, selectedOnly], () => {
  limit.value = pageSize
  if (list.value) list.value.scrollTop = 0
})
watch(() => selected.value.size, count => {
  if (!count && selectedOnly.value) {
    selectedOnly.value = false
    resetSearch()
  }
})

function toggleSelected() {
  selectedOnly.value = !selectedOnly.value
  search.value = ''
}

function resetSearch() {
  search.value = ''
  nextTick(() => searchInput.value?.focus())
}

function toggleMatching() {
  const next = new Set(selected.value)
  for (const item of matches.value) {
    if (allChecked.value) next.delete(item.id)
    else next.add(item.id)
  }
  emit('update:modelValue', [...next])
}

function toggleId(id, index) {
  const next = new Set(selected.value)
  if (next.has(id)) next.delete(id)
  else next.add(id)
  emit('update:modelValue', [...next])
  if (selectedOnly.value) nextTick(() => focusOption(Math.min(index, matches.value.length - 1)))
}

function focusOption(index) {
  const input = list.value?.querySelectorAll('input')[index]
  if (input) input.focus()
  else searchInput.value?.focus()
}

function showMore() {
  const index = limit.value
  limit.value += pageSize
  nextTick(() => focusOption(index))
}
</script>

<style scoped>
.mcp-picker {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-1-5);
  min-width: 0;
  font-size: var(--text-sm);
}

.mcp-picker__head,
.mcp-picker__batch,
.mcp-picker__option,
.mcp-picker__batch label {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  min-width: 0;
}

.mcp-picker__head,
.mcp-picker__batch {
  flex-wrap: wrap;
  justify-content: space-between;
  min-height: 32px;
}

.mcp-picker__head strong {
  font-weight: var(--font-semibold);
}

.mcp-picker__filter {
  padding: var(--space-1) 0;
  border: 0;
  color: var(--color-primary);
  background: none;
  font: inherit;
  font-size: var(--text-xs);
  cursor: pointer;
}

.mcp-picker__filter:hover {
  text-decoration: underline;
}

.mcp-picker__batch,
.mcp-picker__empty,
.mcp-picker__meta,
.mcp-picker__state,
.mcp-picker__title code {
  font-size: var(--text-xs);
  font-variant-numeric: tabular-nums;
  color: var(--color-text-secondary);
}

.mcp-picker__batch {
  border-bottom: 1px solid var(--color-border-subtle);
  padding: 0 var(--space-1) var(--space-1);
}

.mcp-picker__list {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  max-height: 14rem;
  overflow-y: auto;
  scrollbar-width: thin;
}

.mcp-picker__list--actions {
  grid-template-columns: repeat(auto-fit, minmax(min(100%, 130px), 1fr));
  max-height: none;
}

.mcp-picker__option,
.mcp-picker__batch label {
  box-sizing: border-box;
  min-height: 36px;
  cursor: pointer;
  overflow-wrap: anywhere;
}

.mcp-picker__option {
  padding: var(--space-1-5) var(--space-1);
  border-radius: var(--radius-sm);
}

.mcp-picker__option:hover,
.mcp-picker__option:focus-within {
  background: var(--color-bg-hover);
}

.mcp-picker input[type="checkbox"] {
  flex: none;
  width: 1rem;
  height: 1rem;
  margin: 0;
  accent-color: var(--color-primary);
  cursor: inherit;
}

.mcp-picker__main {
  flex: 1;
  min-width: 0;
  display: grid;
  gap: 2px;
  line-height: 1.5;
}

.mcp-picker__meta {
  overflow: hidden;
  white-space: nowrap;
  text-overflow: ellipsis;
}

.mcp-picker__state.is-warning {
  color: var(--color-warning-text);
}

.mcp-picker__empty {
  padding-block: var(--space-3);
  text-align: center;
}

@media (pointer: coarse) {
  .mcp-picker__filter,
  .mcp-picker__option,
  .mcp-picker__batch label {
    min-height: 44px;
  }
}
</style>
