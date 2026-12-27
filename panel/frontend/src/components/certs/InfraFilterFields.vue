<template>
  <div class="infra-filter-fields">
    <section
      v-for="field in fields"
      :key="field.key"
      class="infra-filter-fields__group"
      :data-group="field.key"
      role="group"
      :aria-labelledby="labelId(field)"
    >
      <h3 :id="labelId(field)" class="infra-filter-fields__label">{{ field.label }}</h3>

      <div
        v-if="field.type === 'multi'"
        class="infra-filter-fields__options"
        :data-field-key="field.key"
      >
        <button
          v-for="option in field.options"
          :key="`${field.key}:${option.value}`"
          type="button"
          class="infra-filter-fields__option"
          :class="{ 'infra-filter-fields__option--active': isSelected(field, option.value) }"
          :aria-pressed="isSelected(field, option.value) ? 'true' : 'false'"
          :data-value="option.value"
          @click="toggleMulti(field, option.value)"
        >
          <span v-if="isSelected(field, option.value)" class="i-ph-check-bold infra-filter-fields__check" aria-hidden="true"></span>
          {{ option.label }}
        </button>
        <span v-if="!field.options?.length" class="infra-filter-fields__empty">{{ t('infra.common.noData') }}</span>
      </div>

      <component
        :is="field.component"
        v-else-if="field.type === 'component' && field.component"
        v-bind="field.props || {}"
        class="infra-filter-fields__component"
        :model-value="singleValue(field)"
        :aria-label="field.label"
        :data-field-key="field.key"
        @update:model-value="emitValue(field, $event)"
      />

      <BaseSegmented
        v-else-if="useSegments(field)"
        class="infra-filter-fields__segments"
        :model-value="singleValue(field)"
        :options="normalizedOptions(field)"
        :aria-label="field.label"
        size="sm"
        block
        :data-field-key="field.key"
        @update:model-value="emitValue(field, $event)"
      />

      <BaseSelect
        v-else
        :model-value="singleValue(field)"
        :options="normalizedOptions(field)"
        :aria-label="field.label"
        :teleport="false"
        size="sm"
        :data-field-key="field.key"
        @update:model-value="emitValue(field, $event)"
      />
    </section>
  </div>
</template>

<script setup>
import { onMounted, useId } from 'vue'
import BaseSegmented from '../base/BaseSegmented.vue'
import BaseSelect from '../base/BaseSelect.vue'
import { useI18n } from '../../i18n'
import { filterBaseline } from './infraFilters.js'

// Renders declarative list filters inside the FilterToolbar panel:
// short single choices as segments, long single choices as a select,
// multi-value fields (tags) as toggle chips and `type: 'component'` fields
// as their own single-value control (`component` with `props`, for example a
// searchable picker; `options` then only label the active chip).
const props = defineProps({
  fields: { type: Array, default: () => [] },
  values: { type: Object, default: () => ({}) },
})

const emit = defineEmits(['update', 'open'])

// The fields render only while the Filters panel is open: owners load
// option lists (tags, certificates) lazily on this event.
onMounted(() => emit('open'))
const { t } = useI18n()
const uid = useId()

const SEGMENT_LIMIT = 5

function labelId(field) {
  return `infra-filter-${uid}-${field.key}`
}

function normalizedOptions(field) {
  return (field.options || []).map((option) => ({ ...option, value: String(option.value) }))
}

function useSegments(field) {
  return field.type === 'chip' && (field.options || []).length <= SEGMENT_LIMIT
}

function singleValue(field) {
  const value = props.values?.[field.key]
  if (value === undefined || value === null) return String(filterBaseline(field))
  return String(value)
}

function multiValue(field) {
  const value = props.values?.[field.key]
  return Array.isArray(value) ? value.map(String) : []
}

function isSelected(field, value) {
  return multiValue(field).includes(String(value))
}

function toggleMulti(field, value) {
  const current = multiValue(field)
  const key = String(value)
  const next = current.includes(key) ? current.filter((item) => item !== key) : [...current, key]
  emit('update', { key: field.key, value: next })
}

function emitValue(field, value) {
  emit('update', { key: field.key, value: String(value ?? '') })
}
</script>

<style scoped>
.infra-filter-fields {
  display: grid;
  gap: var(--space-3-5);
}

.infra-filter-fields__group {
  display: grid;
  gap: var(--space-1-5);
  min-width: 0;
}

.infra-filter-fields__label {
  margin: 0;
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
}

.infra-filter-fields__segments {
  max-width: 100%;
}

.infra-filter-fields__options {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-1-5);
  max-height: 9.5rem;
  overflow-y: auto;
}

.infra-filter-fields__option {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1);
  height: 1.875rem;
  padding: 0 var(--space-2-5);
  border: 0;
  border-radius: var(--radius-control);
  background: var(--color-bg-subtle);
  color: var(--color-text-secondary);
  font: inherit;
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  cursor: pointer;
  transition: background var(--duration-fast) var(--ease-default), color var(--duration-fast) var(--ease-default);
}

.infra-filter-fields__option:hover {
  background: var(--color-bg-hover);
  color: var(--color-text-primary);
}

.infra-filter-fields__option--active,
.infra-filter-fields__option--active:hover {
  background: var(--color-primary-50);
  color: var(--color-primary);
}

.infra-filter-fields__option:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.infra-filter-fields__check {
  width: 0.75rem;
  height: 0.75rem;
}

.infra-filter-fields__empty {
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
}
</style>
