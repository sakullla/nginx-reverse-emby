<template>
  <button
    type="button"
    class="list-sort"
    :class="{ 'list-sort--active': active }"
    :title="direction(nextOrder)"
    @click="$emit('sort', field, nextOrder)"
  >
    {{ label }}
    <span :class="icon" aria-hidden="true"></span>
    <span class="visually-hidden">{{ active ? direction(order) : direction(nextOrder) }}</span>
  </button>
</template>

<script setup>
import { computed } from 'vue'
import { useI18n } from '../../i18n'

const props = defineProps({
  field: { type: String, required: true },
  label: { type: String, required: true },
  sort: { type: String, default: '' },
  order: { type: String, default: 'desc' },
  defaultOrder: { type: String, default: 'desc' }
})
defineEmits(['sort'])
const { t } = useI18n()
const active = computed(() => props.field === props.sort)
const icon = computed(() => {
  if (!active.value) return 'i-ph-arrows-down-up'
  return props.order === 'asc' ? 'i-ph-arrow-up-bold' : 'i-ph-arrow-down-bold'
})
const direction = order => t(order === 'asc' ? 'ui.listMore.ascending' : 'ui.listMore.descending')
const nextOrder = computed(() => active.value
  ? (props.order === 'asc' ? 'desc' : 'asc')
  : props.defaultOrder)
</script>

<style scoped>
.list-sort {
  display: inline-flex;
  align-items: center;
  justify-self: start;
  min-width: 0;
  min-height: 2rem;
  gap: var(--space-1);
  border: 0;
  border-radius: var(--radius-sm);
  padding: 0;
  background: transparent;
  color: inherit;
  font: inherit;
  cursor: pointer;
}
.list-sort > [aria-hidden] { flex-shrink: 0; opacity: 0.72; }
.list-sort--active, .list-sort:hover { color: var(--color-primary); }
.list-sort--active > [aria-hidden], .list-sort:hover > [aria-hidden] { opacity: 1; }
.list-sort:focus-visible { outline: 2px solid var(--color-focus-ring); outline-offset: 2px; }
</style>
