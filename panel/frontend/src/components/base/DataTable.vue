<template>
  <div class="data-table" :class="{ 'data-table--stack': stackOnMobile, 'data-table--dense': dense }">
    <table class="data-table__table" :aria-label="ariaLabel || undefined" :aria-busy="loading ? 'true' : undefined">
      <thead>
        <tr>
          <th v-if="selectable" class="data-table__select" scope="col">
            <input
              ref="selectAllRef"
              type="checkbox"
              class="data-table__checkbox"
              :checked="allSelected"
              :disabled="!rows.length"
              :aria-label="t('ui.table.selectAll')"
              @change="toggleAll"
            />
          </th>
          <th
            v-for="column in columns"
            :key="column.key"
            scope="col"
            :class="[`data-table__th--${column.align || 'start'}`, column.hideBelow ? `data-table__hide-${column.hideBelow}` : null]"
            :style="column.width ? { width: column.width } : undefined"
            :aria-sort="column.sortable ? ariaSort(column.key) : undefined"
          >
            <button
              v-if="column.sortable"
              type="button"
              class="data-table__sort"
              :data-sort-key="column.key"
              @click="toggleSort(column.key)"
            >
              <span>{{ column.label }}</span>
              <svg class="data-table__sort-icon" :class="sortIconClass(column.key)" width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true">
                <path d="m7 10 5-5 5 5" /><path d="m7 14 5 5 5-5" />
              </svg>
            </button>
            <span v-else>{{ column.label }}</span>
          </th>
          <th v-if="$slots['row-actions']" class="data-table__actions" scope="col">
            <span class="visually-hidden">{{ t('ui.table.actions') }}</span>
          </th>
        </tr>
      </thead>
      <tbody>
        <tr
          v-for="row in displayRows"
          :key="keyOf(row)"
          :class="{ 'data-table__row--selected': isSelected(row), 'data-table__row--clickable': rowClickable }"
          :data-row-key="keyOf(row)"
          @click="onRowClick(row, $event)"
        >
          <td v-if="selectable" class="data-table__select">
            <input
              type="checkbox"
              class="data-table__checkbox"
              :checked="isSelected(row)"
              :aria-label="t('ui.table.selectRow', { name: rowLabel(row) })"
              @click.stop
              @change="toggleRow(row)"
            />
          </td>
          <td
            v-for="column in columns"
            :key="column.key"
            :data-label="column.label"
            :class="[`data-table__td--${column.align || 'start'}`, { 'data-table__td--mono': column.mono }, column.hideBelow ? `data-table__hide-${column.hideBelow}` : null]"
          >
            <slot :name="`cell-${column.key}`" :row="row" :value="row[column.key]">{{ formatCell(row[column.key]) }}</slot>
          </td>
          <td v-if="$slots['row-actions']" class="data-table__actions" @click.stop>
            <slot name="row-actions" :row="row" />
          </td>
        </tr>
      </tbody>
    </table>
    <div v-if="!loading && !rows.length" class="data-table__empty">
      <slot name="empty">{{ emptyText || t('ui.table.empty') }}</slot>
    </div>
  </div>
</template>

<script setup>
import { computed, ref, watchPostEffect } from 'vue'
import { useI18n } from '../../i18n'

const props = defineProps({
  columns: {
    type: Array,
    required: true,
    validator: (list) => Array.isArray(list) && list.every((column) => column && typeof column.key === 'string' && typeof column.label === 'string'),
  },
  rows: { type: Array, default: () => [] },
  rowKey: { type: [String, Function], default: 'id' },
  // Column used to name a row for assistive tech (checkbox labels).
  labelKey: { type: String, default: '' },
  selectable: { type: Boolean, default: false },
  selected: { type: Array, default: () => [] },
  // { key, dir: 'asc' | 'desc' } — controlled when `manualSort` is true.
  sort: { type: Object, default: null },
  manualSort: { type: Boolean, default: false },
  rowClickable: { type: Boolean, default: false },
  loading: { type: Boolean, default: false },
  emptyText: { type: String, default: '' },
  ariaLabel: { type: String, default: '' },
  stackOnMobile: { type: Boolean, default: true },
  dense: { type: Boolean, default: false },
})

const emit = defineEmits(['update:selected', 'update:sort', 'row-click'])
const { t } = useI18n()

const selectAllRef = ref(null)
const localSort = ref(props.sort ? { ...props.sort } : null)
const activeSort = computed(() => (props.manualSort ? props.sort : localSort.value))

function keyOf(row) {
  return typeof props.rowKey === 'function' ? props.rowKey(row) : row?.[props.rowKey]
}

function rowLabel(row) {
  const key = props.labelKey || props.columns[0]?.key
  const value = key ? row?.[key] : ''
  return value === undefined || value === null || value === '' ? String(keyOf(row)) : String(value)
}

function formatCell(value) {
  if (value === null || value === undefined || value === '') return '—'
  if (Array.isArray(value)) return value.join(', ')
  return value
}

function compare(a, b) {
  if (a === b) return 0
  if (a === null || a === undefined || a === '') return 1
  if (b === null || b === undefined || b === '') return -1
  if (typeof a === 'number' && typeof b === 'number') return a - b
  return String(a).localeCompare(String(b), undefined, { numeric: true, sensitivity: 'base' })
}

const displayRows = computed(() => {
  const sort = activeSort.value
  if (props.manualSort || !sort?.key) return props.rows
  const factor = sort.dir === 'desc' ? -1 : 1
  return [...props.rows].sort((left, right) => factor * compare(left?.[sort.key], right?.[sort.key]))
})

function ariaSort(key) {
  const sort = activeSort.value
  if (!sort || sort.key !== key) return 'none'
  return sort.dir === 'desc' ? 'descending' : 'ascending'
}

function sortIconClass(key) {
  const state = ariaSort(key)
  return state === 'none' ? null : `data-table__sort-icon--${state}`
}

function toggleSort(key) {
  const sort = activeSort.value
  const next = !sort || sort.key !== key
    ? { key, dir: 'asc' }
    : sort.dir === 'asc'
      ? { key, dir: 'desc' }
      : null
  if (!props.manualSort) localSort.value = next
  emit('update:sort', next)
}

const selectedSet = computed(() => new Set(props.selected))
const allSelected = computed(() => props.rows.length > 0 && props.rows.every((row) => selectedSet.value.has(keyOf(row))))
const someSelected = computed(() => props.rows.some((row) => selectedSet.value.has(keyOf(row))))

watchPostEffect(() => {
  if (selectAllRef.value) selectAllRef.value.indeterminate = someSelected.value && !allSelected.value
})

function isSelected(row) {
  return selectedSet.value.has(keyOf(row))
}

function toggleRow(row) {
  const key = keyOf(row)
  const next = isSelected(row)
    ? props.selected.filter((item) => item !== key)
    : [...props.selected, key]
  emit('update:selected', next)
}

function toggleAll() {
  const pageKeys = props.rows.map(keyOf)
  const next = allSelected.value
    ? props.selected.filter((key) => !pageKeys.includes(key))
    : [...new Set([...props.selected, ...pageKeys])]
  emit('update:selected', next)
}

function onRowClick(row, event) {
  if (!props.rowClickable) return
  if (event?.target?.closest?.('a, button, input, select, textarea, label')) return
  emit('row-click', row)
}
</script>

<style scoped>
/* Refined layered table card on canvas; flattens inside SectionCard and overlays. */
.data-table {
  --table-edge-pad: var(--space-4);
  overflow-x: auto;
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-xl);
  box-shadow: var(--shadow-surface);
  box-sizing: border-box;
}

.data-table__table {
  width: 100%;
  border-collapse: separate;
  border-spacing: 0;
  font-size: var(--text-sm);
}

.data-table__table th {
  height: 2.375rem;
  padding: 0 var(--space-3);
  border-bottom: 1px solid var(--color-border-default);
  background: var(--color-bg-subtle);
  color: var(--color-text-muted);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  text-align: left;
  white-space: nowrap;
}

.data-table__table td {
  height: 2.875rem;
  padding: var(--space-2-5) var(--space-3);
  border-bottom: 1px solid var(--color-border-subtle);
  color: var(--color-text-primary);
  vertical-align: middle;
}

.data-table__table :is(th, td):first-child { padding-left: var(--table-edge-pad); }
.data-table__table :is(th, td):last-child { padding-right: var(--table-edge-pad); }

.data-table--dense .data-table__table td {
  height: 2.25rem;
  padding-block: var(--space-1);
}

.data-table__table tbody tr:last-child td {
  border-bottom: 0;
}

.data-table__table tbody tr:hover { --row-fill: var(--color-bg-subtle); }
.data-table__table tbody .data-table__row--selected { --row-fill: var(--color-primary-50); }
.data-table__table tbody td {
  background: var(--row-fill, transparent);
  transition: background-color var(--duration-fast) var(--ease-default);
}

.data-table__row--clickable {
  cursor: pointer;
}

.data-table__th--end,
.data-table__td--end {
  text-align: right !important;
  font-variant-numeric: tabular-nums;
}

.data-table__th--center,
.data-table__td--center {
  text-align: center !important;
}

.data-table__td--mono {
  font-family: var(--font-mono);
  font-variant-numeric: tabular-nums;
  font-size: var(--text-xs);
}

.data-table__select {
  width: 2.5rem;
  padding-right: 0 !important;
}

.data-table__actions {
  width: 1%;
  text-align: right;
  white-space: nowrap;
}

.data-table__checkbox {
  width: 15px;
  height: 15px;
  margin: 0;
  accent-color: var(--color-primary);
  cursor: pointer;
}

.data-table__sort {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1);
  margin: 0 calc(-1 * var(--space-1));
  padding: var(--space-0-5) var(--space-1);
  border: 0;
  border-radius: var(--radius-xs);
  background: transparent;
  color: inherit;
  font: inherit;
  cursor: pointer;
}

.data-table__sort:hover {
  color: var(--color-text-primary);
}

.data-table__sort:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.data-table__sort-icon {
  opacity: 0.45;
}

.data-table__sort-icon--ascending,
.data-table__sort-icon--descending {
  opacity: 1;
  color: var(--color-primary);
}

.data-table__sort-icon--ascending path:last-child,
.data-table__sort-icon--descending path:first-child {
  opacity: 0.25;
}

.data-table__empty {
  padding: var(--space-8) var(--space-4);
  color: var(--color-text-tertiary);
  font-size: var(--text-sm);
  text-align: center;
}

@media (max-width: 1023px) {
  .data-table__hide-lg { display: none; }
}

@media (max-width: 767px) {
  .data-table__hide-md { display: none; }
}

/* Narrow screens: rows fold into labelled blocks split by hairlines. */
@media (max-width: 720px) {
  .data-table--stack {
    overflow: visible;
  }

  .data-table--stack .data-table__table thead {
    position: absolute;
    width: 1px;
    height: 1px;
    overflow: hidden;
    clip: rect(0 0 0 0);
  }

  .data-table--stack .data-table__table,
  .data-table--stack .data-table__table tbody {
    display: block;
  }

  .data-table--stack .data-table__table tbody tr {
    display: grid;
    gap: var(--space-1-5);
    padding: var(--space-3) var(--table-edge-pad);
    background: var(--row-fill, transparent);
  }

  .data-table--stack .data-table__table tbody tr + tr {
    border-top: 1px solid var(--color-border-subtle);
  }

  .data-table--stack .data-table__table td {
    display: flex;
    justify-content: space-between;
    gap: var(--space-3);
    height: auto;
    padding: 0;
    border: 0;
    background: transparent;
    box-shadow: none !important;
    text-align: right;
    overflow-wrap: anywhere;
  }

  .data-table--stack .data-table__table td[data-label]::before {
    content: attr(data-label);
    color: var(--color-text-tertiary);
    font-family: var(--font-sans);
    font-size: var(--text-xs);
    text-align: left;
    flex-shrink: 0;
  }

  .data-table--stack .data-table__select,
  .data-table--stack .data-table__actions {
    width: auto;
    justify-content: flex-end !important;
  }
}
</style>

<style>
:is(.section-block, [role="dialog"], [role="alertdialog"], .modal, .drawer) .data-table.data-table {
  --table-edge-pad: 0px;
  background: transparent;
  border: 0;
  border-radius: 0;
  box-shadow: none;
}

:is(.section-block, [role="dialog"], [role="alertdialog"], .modal, .drawer) .data-table .data-table__table th {
  background: transparent;
  border-bottom-color: var(--color-border-subtle);
}
</style>
