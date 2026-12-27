<template>
  <div class="mcp-picker" :data-testid="dataTestid" role="group" :aria-label="label" :aria-busy="loading">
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
          >
          {{ t(selectLabel, { count: matches.length }) }}
        </label>
        <span v-if="actions && selected.size !== matches.length" role="status">{{ t('mcpCenter.grant.selectedCount', { count: selected.size }) }}</span>
        <button
          v-if="!actions && (selected.size || selectedOnly)"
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
      <div v-if="matches.length" ref="list" class="mcp-picker__list" :class="{ 'mcp-picker__list--actions': actions }">
        <div v-for="(item, index) in visible" :key="item.id" class="mcp-picker__row" :class="{ selected: !actions && selected.has(item.id) }">
          <label class="mcp-picker__option">
            <input
              type="checkbox"
              :value="item.id"
              :checked="selected.has(item.id)"
              :disabled="disabled"
              @change="toggleId(item.id, index)"
            >
            <span class="mcp-picker__main">
              <span class="mcp-picker__title" :title="actions ? undefined : item.label">{{ item.label }}</span>
              <span v-if="item.meta" class="mcp-picker__meta">{{ item.meta }}</span>
            </span>
            <span v-if="item.statusLabel" class="mcp-picker__state" :class="{ 'is-warning': item.warning }">{{ item.statusLabel }}</span>
          </label>
          <CopyButton
            v-if="!actions"
            class="mcp-picker__copy"
            :value="item.id"
            :label="t('mcpCenter.scope.copyId', { name: item.label })"
            data-testid="mcp-picker-copy"
          />
        </div>
        <div v-if="pages > 1" class="mcp-picker__pages">
          <BaseButton
            size="sm"
            variant="ghost"
            :disabled="page === 1"
            data-testid="mcp-picker-prev"
            @click="page--"
          >
            {{ t('mcpCenter.audit.prev') }}
          </BaseButton>
          <span role="status">{{ page }} / {{ pages }}</span>
          <BaseButton
            size="sm"
            variant="ghost"
            :disabled="page === pages"
            data-testid="mcp-picker-next"
            @click="page++"
          >
            {{ t('mcpCenter.audit.next') }}
          </BaseButton>
        </div>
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
import CopyButton from '../common/CopyButton.vue'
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
const pageSize = 6
const page = ref(1)
const search = ref('')
const searchInput = ref(null)
const list = ref(null)
const selectedOnly = ref(false)
const selectLabel = computed(() => {
  if (props.actions) return 'mcpCenter.grant.selectServiceActions'
  if (selectedOnly.value && !search.value.trim()) return 'mcpCenter.grant.clearSelected'
  return search.value.trim() ? 'mcpCenter.grant.selectMatching' : 'mcpCenter.grant.selectAll'
})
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
    return [item.id, item.label, item.meta, item.search].some(part => part?.toLowerCase().includes(query))
  })
})
const pages = computed(() => props.actions ? 1 : Math.max(1, Math.ceil(matches.value.length / pageSize)))
const visible = computed(() => props.actions ? matches.value : matches.value.slice((page.value - 1) * pageSize, page.value * pageSize))
const checkedCount = computed(() => matches.value.filter(item => selected.value.has(item.id)).length)
const allChecked = computed(() => matches.value.length > 0 && checkedCount.value === matches.value.length)

watch([search, selectedOnly], () => { page.value = 1 })
watch(pages, count => { page.value = Math.min(page.value, count) })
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
  if (selectedOnly.value) nextTick(() => focusOption(Math.min(index, visible.value.length - 1)))
}

function focusOption(index) {
  const input = list.value?.querySelectorAll('input')[index]
  if (input) input.focus()
  else searchInput.value?.focus()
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

.mcp-picker__batch,
.mcp-picker__row,
.mcp-picker__option,
.mcp-picker__batch label,
.mcp-picker__pages {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  min-width: 0;
}

.mcp-picker__batch {
  flex-wrap: wrap;
  justify-content: space-between;
  padding-inline: var(--space-1);
}

.mcp-picker__pages {
  justify-content: center;
  font-size: var(--text-xs);
  color: var(--color-text-secondary);
  font-variant-numeric: tabular-nums;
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
.mcp-picker__state {
  font-size: var(--text-xs);
  font-variant-numeric: tabular-nums;
  color: var(--color-text-secondary);
}

.mcp-picker__list {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  row-gap: var(--space-1);
}

.mcp-picker__list--actions {
  grid-template-columns: repeat(auto-fit, minmax(min(100%, 130px), 1fr));
}

.mcp-picker__option,
.mcp-picker__batch label {
  box-sizing: border-box;
  min-height: 36px;
  cursor: pointer;
  overflow-wrap: anywhere;
}

.mcp-picker__row {
  border-radius: var(--radius-sm);
}

.mcp-picker__option {
  flex: 1;
  padding: var(--space-2) var(--space-1);
}

.mcp-picker__list--actions .mcp-picker__option { padding-block: var(--space-1); }
.mcp-picker__row.selected { background: var(--color-primary-subtle); }
.mcp-picker__row:not(.selected):is(:hover, :focus-within) { background: var(--color-bg-hover); }

@media (hover: hover) {
  .mcp-picker__row:not(:hover, :focus-within) :deep(.mcp-picker__copy) { opacity: 0; }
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

.mcp-picker__state {
  flex: none;
  max-width: 6rem;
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
