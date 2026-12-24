<template>
  <div class="mcp-picker" :data-testid="dataTestid">
    <div v-if="selectedList.length && !actions" class="mcp-picker__chips">
      <span v-for="id in selectedList.slice(0, chipLimit)" :key="id" class="mcp-picker__chip">
        <span class="mcp-picker__chip-label">{{ displayLabel(id) }}</span>
        <button
          type="button"
          class="mcp-picker__chip-remove"
          :disabled="disabled"
          :aria-label="t('mcpCenter.grant.tagRemoveAria', { value: displayLabel(id) })"
          @click="toggleId(id)"
        >
          ×
        </button>
      </span>
      <button
        v-if="selectedList.length > 3"
        type="button"
        class="mcp-picker__chip mcp-picker__expand"
        :aria-expanded="chipLimit > 3"
        @click="chipLimit = chipLimit < selectedList.length ? chipLimit + 60 : 3"
      >
        {{ chipLimit < selectedList.length ? t('mcpCenter.grant.remaining', { count: selectedList.length - chipLimit }) : t('mcpCenter.grant.collapse') }}
      </button>
    </div>

    <div v-if="loading" class="mcp-picker__status">
      {{ t('mcpCenter.grant.loadingOptions') }}
    </div>

    <div v-else class="mcp-picker__box">
      <div class="mcp-picker__search-bar">
        <BaseInput
          v-model="search"
          input-type="search"
          size="sm"
          :aria-label="searchPlaceholder"
          :placeholder="searchPlaceholder || t('mcpCenter.grant.visualPickerSearch')"
        />
        <span class="mcp-picker__count">{{ t('mcpCenter.grant.selectedCount', { count: selectedList.length }) }}</span>
      </div>

      <div class="mcp-picker__batch">
        <BaseButton data-testid="mcp-picker-select-all" size="sm" variant="ghost" :disabled="disabled || !filteredOptions.length" @click="selectMatching">
          {{ t('mcpCenter.grant.selectMatching', { count: filteredOptions.length }) }}
        </BaseButton>
        <BaseButton data-testid="mcp-picker-clear" size="sm" variant="ghost" :disabled="disabled || !selectedList.length" @click="emit('update:modelValue', [])">
          {{ t('mcpCenter.grant.clear') }}
        </BaseButton>
      </div>
      <div v-if="filteredOptions.length" class="mcp-picker__list" :class="{ 'mcp-picker__list--actions': actions }">
        <button
          v-for="item in filteredOptions.slice(0, limit)"
          :key="item.id"
          type="button"
          class="mcp-picker__option"
          :class="{ 'mcp-picker__option--selected': isSelected(item.id) }"
          :aria-pressed="isSelected(item.id) ? 'true' : 'false'"
          :disabled="disabled"
          @click="toggleId(item.id)"
        >
          <span class="mcp-picker__check" aria-hidden="true">{{ isSelected(item.id) ? '✓' : '' }}</span>
          <span class="mcp-picker__option-main">
            <span class="mcp-picker__option-title">
              <strong>{{ item.label }}</strong>
              <code v-if="!actions && item.id !== item.label" class="mcp-picker__option-id">{{ numeric ? '#' + item.id : item.id }}</code>
            </span>
            <span v-if="item.meta" class="mcp-picker__option-meta">{{ item.meta }}</span>
          </span>
          <BaseBadge v-if="item.statusLabel" :tone="item.statusTone || 'neutral'" size="sm">
            {{ item.statusLabel }}
          </BaseBadge>
        </button>
        <BaseButton v-if="filteredOptions.length > limit" size="sm" variant="ghost" @click="limit += 80">{{ t('mcpCenter.grant.more') }}</BaseButton>
      </div>
      <div v-else class="mcp-picker__empty">{{ t('mcpCenter.grant.noMatches') }}</div>
    </div>
  </div>
</template>

<script setup>
import { computed, ref, watch } from 'vue'
import { BaseBadge, BaseInput, BaseButton } from '../base'
import { useI18n } from '../../i18n'

const props = defineProps({
  modelValue: { type: Array, default: () => [] },
  options: { type: Array, default: () => [] },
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
const search = ref('')

const chipLimit = ref(3)
const limit = ref(80)
watch(search, () => { limit.value = 80 })
const selectedList = computed(() => props.modelValue)
const selectedSet = computed(() => new Set(selectedList.value))

const optionMap = computed(() => {
  const map = new Map()
  for (const item of props.options) {
    map.set(String(item.id), item)
  }
  return map
})

const restrictSet = computed(() => {
  if (!Array.isArray(props.restrictTo)) return null
  return new Set(props.restrictTo.map((item) => String(item)))
})

const visibleOptions = computed(() => {
  if (!restrictSet.value) return props.options
  return props.options.filter((item) => restrictSet.value.has(String(item.id)))
})

const filteredOptions = computed(() => {
  const needle = search.value.trim().toLowerCase()
  const list = needle
    ? visibleOptions.value.filter((item) => {
      const text = `${item.id} ${item.label || ''} ${item.meta || ''}`.toLowerCase()
      return text.includes(needle)
    })
    : visibleOptions.value
  return list
})

function isSelected(id) {
  return selectedSet.value.has(String(id))
}

function displayLabel(id) {
  const hit = optionMap.value.get(String(id))
  if (!hit) return props.numeric ? `#${id}` : id
  return props.numeric ? `${hit.label} (#${id})` : `${hit.label} (${id})`
}

function selectMatching() {
  const ids = filteredOptions.value.map((item) => String(item.id))
  emit('update:modelValue', [...new Set([...selectedList.value, ...ids])])
}

function toggleId(rawId) {
  if (props.disabled) return
  const id = String(rawId)
  const next = isSelected(id)
    ? selectedList.value.filter((item) => item !== id)
    : [...selectedList.value, id]
  emit('update:modelValue', next)
}
</script>

<style scoped>
.mcp-picker {
  display: grid;
  gap: var(--space-2);
  min-width: 0;
}

.mcp-picker__chips {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-1-5);
  min-width: 0;
}

.mcp-picker__chip {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1);
  max-width: 100%;
  padding: 2px var(--space-1-5) 2px var(--space-2);
  border-radius: var(--radius-full);
  background: var(--color-primary-subtle);
  color: var(--color-primary);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
}

.mcp-picker__expand {
  border: 0;
  cursor: pointer;
  min-height: 1.5rem;
}

.mcp-picker__chip-label {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.mcp-picker__chip-remove {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 1.125rem;
  height: 1.125rem;
  border: 0;
  border-radius: var(--radius-full);
  background: transparent;
  color: inherit;
  cursor: pointer;
  font-size: var(--text-sm);
  line-height: 1;
}

.mcp-picker__chip-remove:hover:not(:disabled) {
  background: color-mix(in srgb, var(--color-primary) 16%, transparent);
}

.mcp-picker__status {
  padding: var(--space-2-5);
  border-radius: var(--radius-md);
  background: var(--color-bg-subtle);
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
}

.mcp-picker__box {
  display: grid;
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-lg);
  background: var(--color-bg-surface);
  overflow: hidden;
  min-width: 0;
}

.mcp-picker__search-bar {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  padding: var(--space-2);
  border-bottom: 1px solid var(--color-border-subtle);
  background: var(--color-bg-subtle);
}

.mcp-picker__search-bar :deep(.base-input) {
  flex: 1 1 auto;
  min-width: 0;
}

.mcp-picker__count {
  font-size: var(--text-2xs);
  color: var(--color-text-tertiary);
  white-space: nowrap;
  font-variant-numeric: tabular-nums;
}

.mcp-picker__list {
  display: grid;
  max-height: 176px;
  overflow-y: auto;
  padding: var(--space-1);
  gap: 2px;
}

.mcp-picker__option {
  display: grid;
  grid-template-columns: 1.125rem minmax(0, 1fr) auto;
  align-items: center;
  gap: var(--space-2);
  padding: var(--space-1-5) var(--space-2);
  border: 0;
  border-radius: var(--radius-md);
  background: transparent;
  color: var(--color-text-primary);
  text-align: left;
  cursor: pointer;
  font: inherit;
  transition: background var(--duration-fast) var(--ease-default);
}

.mcp-picker__option:hover:not(:disabled) {
  background: var(--color-bg-hover);
}

.mcp-picker__option--selected {
  background: var(--color-primary-subtle);
}

.mcp-picker__check {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 1rem;
  height: 1rem;
  border-radius: var(--radius-xs);
  border: 1px solid var(--color-border-strong);
  font-size: 0.7rem;
  font-weight: var(--font-semibold);
  color: #ffffff;
  background: var(--color-bg-surface);
}

.mcp-picker__option--selected .mcp-picker__check {
  border-color: var(--color-primary);
  background: var(--color-primary);
}

.mcp-picker__option-main {
  display: grid;
  gap: 2px;
  min-width: 0;
}

.mcp-picker__option-title {
  display: flex;
  flex-wrap: wrap;
  align-items: baseline;
  gap: var(--space-1-5);
  font-size: var(--text-xs);
  min-width: 0;
}

.mcp-picker__option-id {
  font-family: var(--font-mono);
  font-size: var(--text-2xs);
  color: var(--color-text-tertiary);
}

.mcp-picker__option-meta {
  font-size: var(--text-2xs);
  color: var(--color-text-tertiary);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.mcp-picker__empty {
  padding: var(--space-3);
  text-align: center;
  font-size: var(--text-xs);
  color: var(--color-text-muted);
}

.mcp-picker__batch {
  display: flex;
  flex-wrap: wrap;
  justify-content: space-between;
  padding: 0 var(--space-1);
}

.mcp-picker__chips {
  max-height: 8rem;
  overflow-y: auto;
}

.mcp-picker__list--actions {
  grid-template-columns: repeat(auto-fit, minmax(min(100%, 130px), 1fr));
  max-height: none;
}

.mcp-picker__option {
  min-width: 0;
  overflow-wrap: anywhere;
}

.mcp-picker__chip-remove {
  flex: none;
}
</style>
