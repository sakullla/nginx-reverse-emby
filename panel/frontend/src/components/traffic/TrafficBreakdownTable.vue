<template>
  <div ref="root" class="traffic-breakdown" tabindex="-1">
    <div v-if="computedTabs.length > 1" class="traffic-breakdown__tabs">
      <button
        v-for="tab in computedTabs"
        :key="tab.id"
        type="button"
        class="traffic-breakdown__tab"
        :class="{ 'traffic-breakdown__tab--active': currentTab.id === tab.id }"
        :aria-pressed="currentTab.id === tab.id"
        @click="activeTabId = tab.id"
      >
        {{ tab.label }}
        <span v-if="tab.rows.length" class="traffic-breakdown__tab-count">{{ tab.rows.length }}</span>
      </button>
    </div>
    <div v-if="currentRows.length" class="traffic-breakdown__controls">
      <FilterToolbar
        v-if="currentRows.length > 6 || search"
        v-model:search="search"
        :search-label="t('overview.traffic.breakdown.search')"
        :search-placeholder="t('overview.traffic.breakdown.search')"
        data-testid="breakdown-search"
      />
      <div v-if="currentRows.length > 1" class="traffic-breakdown__sort" role="group" :aria-label="t('ui.listMore.sort')">
        <button
          v-for="option in sortOptions"
          :key="option.key"
          type="button"
          :class="{ 'is-active': sortKey === option.key }"
          :aria-pressed="sortKey === option.key"
          :aria-label="sortLabel(option)"
          :title="sortLabel(option)"
          :data-testid="'breakdown-sort-' + option.key"
          @click="setSort(option.key)"
        >
          {{ option.label }}
          <span
            v-if="sortKey === option.key"
            :class="sortAsc ? 'i-ph-arrow-up' : 'i-ph-arrow-down'"
            aria-hidden="true"
          ></span>
        </button>
      </div>
    </div>
    <div v-if="sortedRows.length" class="traffic-breakdown__table-header">
      <span class="traffic-breakdown__th traffic-breakdown__th--name">{{ t('overview.traffic.breakdown.name') }}</span>
      <span class="traffic-breakdown__th traffic-breakdown__th--usage">{{ t('overview.traffic.breakdown.usage') }}</span>
      <span class="traffic-breakdown__th traffic-breakdown__th--share">{{ t('overview.traffic.breakdown.share') }}</span>
      <span class="traffic-breakdown__th traffic-breakdown__th--io">{{ t('overview.traffic.breakdown.io') }}</span>
    </div>
    <div
      v-for="row in paginatedRows"
      :key="rowKey(row)"
      class="traffic-breakdown__row"
      :class="{ 'traffic-breakdown__row--clickable': clickable }"
      :title="clickable ? t('overview.traffic.breakdown.trend', { name: rowLabel(row) }) : rowLabel(row)"
      :role="clickable ? 'button' : undefined"
      :tabindex="clickable ? 0 : undefined"
      @click="clickable && $emit('click-row', row)"
      @keydown.enter.prevent="clickable && $emit('click-row', row)"
      @keydown.space.prevent="clickable && $emit('click-row', row)"
    >
      <span class="traffic-breakdown__name">
        <span v-if="clickable" class="i-ph-chart-line-up" aria-hidden="true"></span>
        <span>{{ rowLabel(row) }}</span>
      </span>
      <span class="traffic-breakdown__value">{{ byteLabel(row.accounted_bytes) }}</span>
      <div class="traffic-breakdown__share">
        <span class="traffic-breakdown__percent">{{ rowPercentLabel(row) }}</span>
        <div class="traffic-breakdown__share-track" aria-hidden="true">
          <div
            class="traffic-breakdown__share-bar"
            :style="{ width: rowPercentWidth(row) }"
          />
        </div>
      </div>
      <span class="traffic-breakdown__io">
        <span class="traffic-breakdown__io-pair">
          <span class="traffic-breakdown__io-label">RX</span>
          <span class="traffic-breakdown__io-value">{{ byteLabel(row.rx_bytes) }}</span>
        </span>
        <span class="traffic-breakdown__io-pair">
          <span class="traffic-breakdown__io-label">TX</span>
          <span class="traffic-breakdown__io-value">{{ byteLabel(row.tx_bytes) }}</span>
        </span>
      </span>
    </div>
    <p v-if="!sortedRows.length" class="traffic-breakdown__empty" role="status">
      {{ t(search.trim() ? 'overview.traffic.breakdown.noResult' : 'overview.traffic.breakdown.empty') }}
    </p>
    <ListPagination
      v-if="sortedRows.length > 10"
      :page="currentPage"
      :page-size="pageSize"
      :total="sortedRows.length"
      test-prefix="breakdown"
      @update:page="goToPage"
    >
      <template #settings>
        <BaseSelect
          v-model="pageSize"
          :options="pageSizeOptions"
          size="sm"
          align="end"
          :aria-label="t('overview.traffic.breakdown.perPageAria')"
          class="traffic-breakdown__page-size"
        />
      </template>
    </ListPagination>
  </div>
</template>

<script setup>
import { computed, nextTick, ref, watch } from 'vue'
import FilterToolbar from '../base/FilterToolbar.vue'
import ListPagination from '../common/ListPagination.vue'
import BaseSelect from '../base/BaseSelect.vue'
import { formatBytes } from '../../utils/trafficStats.js'
import { useI18n } from '../../i18n/index.js'

const { t } = useI18n()

const pageSizeOptions = computed(() => [
  { value: 10, label: t('overview.traffic.breakdown.perPage', { count: 10 }) },
  { value: 20, label: t('overview.traffic.breakdown.perPage', { count: 20 }) },
  { value: 50, label: t('overview.traffic.breakdown.perPage', { count: 50 }) }
])

const props = defineProps({
  rows: { type: Array, default: () => [] },
  tabs: { type: Array, default: null },
  clickable: { type: Boolean, default: false }
})

defineEmits(['click-row'])

const root = ref(null)
const search = ref('')
const sortOptions = computed(() => [
  { key: 'accounted_bytes', label: t('overview.traffic.breakdown.usage') },
  { key: 'rx_bytes', label: 'RX' },
  { key: 'tx_bytes', label: 'TX' }
])
const activeTabId = ref('')
const sortKey = ref('accounted_bytes')
const sortAsc = ref(false)
const currentPage = ref(1)
const pageSize = ref(10)

const computedTabs = computed(() => {
  if (Array.isArray(props.tabs) && props.tabs.length > 0) {
    return props.tabs
  }
  return [{ id: 'all', label: t('overview.traffic.breakdown.all'), rows: props.rows || [] }]
})

const currentTab = computed(() => computedTabs.value.find(tab => tab.id === activeTabId.value) || computedTabs.value[0])
const currentRows = computed(() => currentTab.value?.rows || [])

// Search only changes the visible rows. A host summary already includes
// its interfaces and must not be added to the same bytes a second time.
const tabTotal = computed(() => {
  const host = currentRows.value.find(row => row.scope_type === 'host_total')
  if (host) return host.accounted_bytes
  if (currentRows.value.some(row => row.accounted_bytes == null)) return null
  return currentRows.value.reduce((sum, row) => sum + row.accounted_bytes, 0)
})

const sortedRows = computed(() => {
  const key = sortKey.value
  const term = search.value.trim().toLowerCase()
  const id = term.match(/^#(?:id=)?([0-9]+)$/)?.[1]
  const rows = currentRows.value.filter(row => id
    ? String(row.scope_id) === id
    : !term || rowLabel(row).toLowerCase().includes(term) || String(row.scope_id).toLowerCase().includes(term))
  return rows.sort((a, b) => {
    if (a[key] == null || b[key] == null) return Number(a[key] == null) - Number(b[key] == null)
    return sortAsc.value ? a[key] - b[key] : b[key] - a[key]
  })
})

const totalPages = computed(() => Math.max(1, Math.ceil(sortedRows.value.length / pageSize.value)))

const paginatedRows = computed(() => {
  const start = (currentPage.value - 1) * pageSize.value
  return sortedRows.value.slice(start, start + pageSize.value)
})

watch(() => currentTab.value.id, () => {
  search.value = ''
  currentPage.value = 1
})
watch([sortKey, sortAsc, search, pageSize], () => { currentPage.value = 1 })
watch(totalPages, pages => { currentPage.value = Math.min(pages, currentPage.value) })

async function goToPage(page) {
  currentPage.value = page
  await nextTick()
  const first = root.value?.querySelector('.traffic-breakdown__row')
  if (props.clickable) first?.focus({ preventScroll: true })
  if (first?.getBoundingClientRect().top < 0) root.value.scrollIntoView?.({ block: 'start' })
}

function byteLabel(value) {
  return value == null ? '—' : formatBytes(value)
}

function setSort(key) {
  if (sortKey.value === key) {
    sortAsc.value = !sortAsc.value
  } else {
    sortKey.value = key
    sortAsc.value = false
  }
}

function sortLabel(option) {
  const label = t('overview.traffic.breakdown.sort', { field: option.label })
  if (option.key !== sortKey.value) return label
  return label + ' · ' + t(sortAsc.value ? 'ui.listMore.ascending' : 'ui.listMore.descending')
}

function rowKey(row) {
  return `${row.scope_type || 'scope'}-${row.scope_id || 'aggregate'}`
}

function rowLabel(row) {
  if (row.label) return row.label
  if (row.name) return row.name
  switch (row.scope_type) {
    case 'http': return 'HTTP'
    case 'l4': return 'L4'
    case 'relay': return 'Relay'
    case 'service': return t('overview.traffic.breakdown.serviceLabel', { id: row.scope_id })
    case 'http_rule': return t('overview.traffic.breakdown.httpRuleLabel', { id: row.scope_id })
    case 'l4_rule': return t('overview.traffic.breakdown.l4RuleLabel', { id: row.scope_id })
    case 'relay_listener': return t('overview.traffic.breakdown.relayLabel', { id: row.scope_id })
    case 'host_total': return t('overview.traffic.breakdown.hostTotal')
    case 'host_interface': return t('overview.traffic.breakdown.hostInterface', { id: row.scope_id })
    default: return row.scope_id ? `${row.scope_type} #${row.scope_id}` : row.scope_type || '-'
  }
}

function rowPercentValue(row) {
  const total = tabTotal.value
  if (!total) return 0
  const val = row.accounted_bytes || 0
  return Math.max(0, Math.min(100, (val / total) * 100))
}

function rowPercentLabel(row) {
  const total = tabTotal.value
  if (!total || row.accounted_bytes == null) return '—'
  const pct = Math.round(rowPercentValue(row))
  return pct < 1 && (row.accounted_bytes || 0) > 0 ? '<1%' : `${pct}%`
}

function rowPercentWidth(row) {
  const total = tabTotal.value
  if (!total) return '0%'
  const pct = rowPercentValue(row)
  if (pct <= 0) return '0%'
  // Keep a thin visible bar for tiny shares so the column still reads as a share rail.
  return `${Math.max(pct, 1.5)}%`
}
</script>

<style scoped>
.traffic-breakdown {
  container-type: inline-size;
  display: flex;
  flex-direction: column;
  min-width: 0;
  scroll-margin-block: var(--space-4);
}
.traffic-breakdown__controls {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-2);
  margin-bottom: var(--space-2);
}
.traffic-breakdown__controls > .filter-toolbar { flex: 1 1 14rem; min-width: 0; }
.traffic-breakdown__sort {
  display: inline-flex;
  align-items: center;
  gap: 2px;
  padding: 3px;
  border-radius: var(--radius-control);
  background: var(--color-bg-subtle);
}
.traffic-breakdown__sort button {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  min-height: 2rem;
  min-width: 2.75rem;
  padding: 0 var(--space-2-5);
  border: 0;
  border-radius: var(--radius-sm);
  background: transparent;
  color: var(--color-text-secondary);
  font: inherit;
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  cursor: pointer;
}
.traffic-breakdown__sort button.is-active {
  background: var(--color-bg-surface);
  color: var(--color-primary);
  box-shadow: var(--shadow-surface);
}
.traffic-breakdown__sort button:hover { color: var(--color-primary); }
.traffic-breakdown__sort button:focus-visible { outline: none; box-shadow: var(--shadow-focus); }
.traffic-breakdown__sort button span { margin-left: var(--space-1); }

.traffic-breakdown__tabs {
  display: flex;
  gap: 0.3rem;
  margin-bottom: 0.35rem;
  flex-wrap: wrap;
}
.traffic-breakdown__tab {
  min-height: 2rem;
  padding: 0 0.8rem;
  font: inherit;
  font-size: var(--text-sm);
  border-radius: var(--radius-pill);
  border: 0;
  background: var(--color-bg-subtle);
  color: var(--color-text-secondary);
  cursor: pointer;
  transition: background-color var(--duration-fast) var(--ease-default), color var(--duration-fast) var(--ease-default);
}
.traffic-breakdown__tab:hover { background: var(--color-bg-hover); color: var(--color-text-primary); }
.traffic-breakdown__tab:focus-visible { outline: none; box-shadow: var(--shadow-focus); }
.traffic-breakdown__tab--active,
.traffic-breakdown__tab--active:hover {
  background: var(--color-primary-100);
  color: var(--color-primary);
  font-weight: var(--font-semibold);
}
.traffic-breakdown__tab-count {
  margin-left: 0.25rem;
  font-size: 0.75rem;
  color: var(--color-text-muted);
}
.traffic-breakdown__tab--active .traffic-breakdown__tab-count { color: var(--color-primary); }
.traffic-breakdown__table-header {
  display: grid;
  grid-template-columns: minmax(0, 1.4fr) minmax(5.5rem, 0.5fr) minmax(7rem, 0.9fr) minmax(13rem, 0.9fr);
  gap: 0.85rem;
  align-items: center;
  padding: 0.45rem 0;
  font-size: var(--text-xs);
  color: var(--color-text-muted);
  font-weight: var(--font-medium);
  border-bottom: 1px solid var(--color-border-subtle);
}
.traffic-breakdown__th--usage,
.traffic-breakdown__th--share { text-align: right; }
.traffic-breakdown__th--io { text-align: right; font-weight: 500; color: var(--color-text-muted); }
.traffic-breakdown__row {
  display: grid;
  grid-template-columns: minmax(0, 1.4fr) minmax(5.5rem, 0.5fr) minmax(7rem, 0.9fr) minmax(13rem, 0.9fr);
  gap: 0.85rem;
  align-items: center;
  padding: 0.7rem 0;
  background: transparent;
  border-bottom: 1px solid var(--color-border-subtle);
  font-size: var(--text-sm);
  transition: background-color var(--duration-fast) var(--ease-default), box-shadow var(--duration-fast) var(--ease-default);
}
.traffic-breakdown__row--clickable { cursor: pointer; }
.traffic-breakdown__row--clickable:hover {
  background: var(--color-bg-subtle);
  box-shadow: -0.5rem 0 0 var(--color-bg-subtle), 0.5rem 0 0 var(--color-bg-subtle);
}
.traffic-breakdown__row--clickable:focus-visible {
  outline: none;
  box-shadow: inset 0 0 0 2px var(--color-primary);
}
.traffic-breakdown__name {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  min-width: 0;
  color: var(--color-text-primary);
  font-weight: var(--font-semibold);
  overflow-wrap: anywhere;
}
.traffic-breakdown__name .i-ph-chart-line-up { flex: none; color: var(--color-primary); font-size: 1rem; }
.traffic-breakdown__value {
  color: var(--color-text-primary);
  font-weight: var(--font-medium);
  font-variant-numeric: tabular-nums;
  white-space: nowrap;
  text-align: right;
}
.traffic-breakdown__share {
  display: flex;
  flex-direction: row-reverse;
  align-items: center;
  gap: 0.6rem;
  min-width: 0;
}
.traffic-breakdown__percent {
  color: var(--color-text-secondary);
  font-size: 0.75rem;
  flex-shrink: 0;
  min-width: 2rem;
  font-variant-numeric: tabular-nums;
  text-align: right;
  white-space: nowrap;
  line-height: 1.1;
}
.traffic-breakdown__share-track {
  flex: 1;
  height: 0.25rem;
  border-radius: var(--radius-full);
  background: var(--color-meter-track);
  overflow: hidden;
}
.traffic-breakdown__share-bar {
  height: 100%;
  border-radius: inherit;
  background: var(--color-primary);
  min-width: 0;
  transition: width 0.2s ease;
}
.traffic-breakdown__io {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  justify-items: end;
  gap: 0.75rem;
  min-width: 0;
}
.traffic-breakdown__io-pair {
  display: inline-flex;
  align-items: baseline;
  gap: 0.3rem;
  white-space: nowrap;
}
.traffic-breakdown__io-label {
  color: var(--color-text-muted);
  font-size: 0.6875rem;
}
.traffic-breakdown__io-value {
  color: var(--color-text-tertiary);
  font-family: var(--font-mono);
  font-size: 0.75rem;
  font-variant-numeric: tabular-nums;
}
.traffic-breakdown__empty {
  color: var(--color-text-tertiary);
  padding: 0.7rem 0;
  font-size: var(--text-sm);
  margin: 0;
}
.traffic-breakdown__page-size { width: 7.25rem; max-width: 100%; }
@container (max-width: 42rem) {
  .traffic-breakdown__table-header { display: none; }
  .traffic-breakdown__row {
    grid-template-columns: minmax(0, 1fr) auto;
    gap: 0.4rem 0.75rem;
  }
  .traffic-breakdown__name { grid-column: 1; }
  .traffic-breakdown__value { grid-column: 2; }
  .traffic-breakdown__share {
    grid-column: 1 / -1;
  }
  .traffic-breakdown__io {
    grid-column: 1 / -1;
    display: flex;
    flex-wrap: wrap;
  }
}
@container (max-width: 28rem) {
  .traffic-breakdown__controls > .filter-toolbar { flex-basis: 100%; }
  .traffic-breakdown__sort { width: 100%; }
  .traffic-breakdown__sort button { flex: 1; }
}
</style>
