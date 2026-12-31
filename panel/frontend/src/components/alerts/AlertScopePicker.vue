<template>
  <div class="scope-picker" :data-testid="nodes ? 'rule-scope-nodes' : 'rule-scope-services'">
    <div class="scope-toolbar">
      <span aria-live="polite">{{ t('settings.alerts.rules.scopeSelected', { count: modelValue.length }) }}</span>
      <button
        v-if="modelValue.length"
        type="button"
        class="scope-link"
        :aria-pressed="selectedOnly"
        data-testid="scope-selected-only"
        @click="selectedOnly = !selectedOnly"
      >
        <span v-if="selectedOnly" class="i-ph-check-bold" aria-hidden="true"></span>
        {{ t('settings.alerts.rules.scopeSelectedOnly') }}
      </button>
      <button v-if="modelValue.length" type="button" class="scope-link" data-testid="scope-clear" @click="change([])">
        {{ t('settings.alerts.rules.scopeClear') }}
      </button>
    </div>
    <div v-show="!selectedOnly" class="scope-search">
      <span class="i-ph-magnifying-glass" aria-hidden="true"></span>
      <input
        v-model="search"
        type="search"
        :placeholder="t(nodes ? 'settings.alerts.rules.scopeNodesSearchPlaceholder' : 'settings.alerts.rules.scopeServicesSearchPlaceholder')"
        :aria-label="label"
        autocomplete="off"
        @keydown.enter="submitSearch"
      />
    </div>
    <div v-if="selectedOnly" class="scope-selections">
      <button
        v-for="id in modelValue"
        :key="id"
        type="button"
        class="scope-remove"
        :aria-label="t('settings.alerts.rules.scopeRemove', { name: nameOf(id) })"
        @click="toggle(id)"
      >
        {{ nameOf(id) }}
        <span class="i-ph-x" aria-hidden="true"></span>
      </button>
    </div>
    <template v-else>
      <BaseCallout v-if="failed" tone="warning" compact>
        {{ t('settings.alerts.rules.scopeLoadFailed') }}
        <template #actions>
          <BaseButton size="sm" variant="secondary" @click="load(page)">{{ t('common.retry') }}</BaseButton>
        </template>
      </BaseCallout>
      <p v-else-if="pending" class="scope-hint" role="status">
        {{ t(nodes ? 'settings.alerts.rules.scopeNodesLoading' : 'settings.alerts.rules.scopeServicesLoading') }}
      </p>
      <p v-else-if="!items.length" class="scope-hint" role="status">
        {{ query ? t('settings.alerts.rules.scopeNoMatches') : t(nodes ? 'settings.alerts.rules.scopeNodesEmpty' : 'settings.alerts.rules.scopeServicesEmpty') }}
      </p>
      <div v-else class="scope-checklist" role="group" :aria-label="label">
        <label
          v-for="item in items"
          :key="item.id"
          class="scope-item"
          :class="{ 'scope-item--selected': selected.has(item.id) }"
        >
          <input type="checkbox" :value="item.id" :checked="selected.has(item.id)" @change="toggle(item.id)" />
          <span>
            <strong>{{ nameOf(item.id) }}</strong>
            <small v-if="item.name">{{ nodes ? item.id : '#' + item.id }}</small>
          </span>
        </label>
      </div>
      <div v-if="total > pageSize && !failed" class="scope-pages">
        <span>{{ t('ui.pagination.summary', { count: t('ui.pagination.count', { count: total }), page, pages }) }}</span>
        <BaseButton
          size="sm"
          variant="secondary"
          :disabled="pending || page === 1"
          :aria-label="t('ui.pagination.previous')"
          data-testid="scope-previous-page"
          @click="load(page - 1)"
        ><span class="i-ph-caret-left" aria-hidden="true"></span></BaseButton>
        <BaseButton
          size="sm"
          variant="secondary"
          :disabled="pending || page >= pages"
          :aria-label="t('ui.pagination.next')"
          data-testid="scope-next-page"
          @click="load(page + 1)"
        ><span class="i-ph-caret-right" aria-hidden="true"></span></BaseButton>
      </div>
    </template>
  </div>
</template>

<script setup>
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { fetchAgentOptions, fetchServicesPage } from '../../api'
import { useDebouncedRef } from '../../hooks/useDebouncedRef'
import { useI18n } from '../../i18n'
import { BaseButton, BaseCallout } from '../base'

const props = defineProps({
  nodes: Boolean,
  modelValue: { type: Array, required: true },
  names: { type: Map, required: true }
})
const emit = defineEmits(['update:modelValue', 'loaded'])
const { t } = useI18n()
const label = computed(() => t(props.nodes ? 'settings.alerts.rules.scopeNodesLabel' : 'settings.alerts.rules.scopeServicesLabel'))
const search = ref('')
const query = useDebouncedRef(() => search.value.trim())
const items = ref([])
const total = ref(0)
const page = ref(1)
const pageSize = 20
const pages = computed(() => Math.ceil(total.value / pageSize))
const failed = ref(false)
const loading = ref(false)
const pending = computed(() => loading.value || search.value.trim() !== query.value)
const selected = computed(() => new Set(props.modelValue))
const selectedOnly = ref(false)
let sequence = 0

function submitSearch(event) {
  if (event.isComposing || event.keyCode === 229) return
  event.preventDefault()
  query.flush()
}

function nameOf(id) {
  return props.names.get(id) || (props.nodes ? id : '#' + id)
}

function toggle(id) {
  change(selected.value.has(id) ? props.modelValue.filter(value => value !== id) : [...props.modelValue, id])
}

function change(ids) {
  if (!ids.length) selectedOnly.value = false
  emit('update:modelValue', ids)
}

async function load(next) {
  const request = ++sequence
  const fetchPage = props.nodes ? fetchAgentOptions : fetchServicesPage
  page.value = next
  failed.value = false
  loading.value = true
  try {
    const result = await fetchPage({ page: next, pageSize, ...(query.value ? { q: query.value } : {}) })
    if (request !== sequence) return
    const rows = result?.items || []
    total.value = Number(result?.total) || rows.length
    if (next > 1 && next > pages.value) return load(Math.max(1, pages.value))
    items.value = rows.map(item => ({ id: props.nodes ? String(item.id) : Number(item.id), name: item.name }))
    emit('loaded', items.value)
  } catch {
    if (request === sequence) failed.value = true
  } finally {
    if (request === sequence) loading.value = false
  }
}

watch(query, () => load(1), { immediate: true })
watch(() => props.modelValue.length, count => {
  if (!count) selectedOnly.value = false
})
onBeforeUnmount(() => { sequence++ })
</script>

<style scoped>
.scope-picker {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-2);
  font-size: var(--text-xs);
  color: var(--color-text-secondary);
}
.scope-toolbar, .scope-pages, .scope-selections {
  display: flex;
  align-items: center;
  gap: var(--space-1) var(--space-2);
  flex-wrap: wrap;
}
.scope-toolbar > span, .scope-pages > span { margin-inline-end: auto; font-variant-numeric: tabular-nums; }
.scope-link, .scope-remove {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1);
  min-width: 0;
  min-height: 1.875rem;
  max-width: 100%;
  padding: var(--space-1) var(--space-2);
  border: 0;
  border-radius: var(--radius-sm);
  background: transparent;
  color: var(--color-primary);
  font: inherit;
  overflow-wrap: anywhere;
  cursor: pointer;
}
.scope-link:hover, .scope-link[aria-pressed="true"], .scope-remove { background: var(--color-primary-subtle); }
.scope-remove:hover { color: var(--color-danger-text); background: var(--color-danger-soft); }
.scope-remove span { flex-shrink: 0; }
.scope-search {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  padding-inline: var(--space-3);
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border-control);
  border-radius: var(--radius-md);
  font-size: var(--text-sm);
}
.scope-search:focus-within { border-color: var(--color-primary); box-shadow: var(--shadow-focus); }
.scope-search input {
  flex: 1;
  min-width: 0;
  min-height: 2.375rem;
  padding: 0;
  border: none;
  font: inherit;
  background: transparent;
  color: var(--color-text-primary);
  outline: none;
}
.scope-checklist, .scope-selections {
  max-height: 14rem;
  overflow: auto;
  overscroll-behavior: contain;
}
.scope-checklist {
  display: grid;
  gap: var(--space-1);
  grid-template-columns: repeat(auto-fit, minmax(min(100%, 15rem), 1fr));
}
.scope-item {
  display: flex;
  align-items: center;
  min-width: 0;
  padding: var(--space-2);
  gap: var(--space-2);
  border-radius: var(--radius-sm);
  cursor: pointer;
  overflow-wrap: break-word; word-break: normal;
}
.scope-item > span { min-width: 0; }
.scope-item:hover { background: var(--color-bg-hover); }
.scope-item--selected { background: var(--color-primary-subtle); }
.scope-item input { flex: none; accent-color: var(--color-primary); }
.scope-item strong { color: var(--color-text-primary); font-weight: var(--font-medium); font-size: var(--text-sm); }
.scope-item small { display: block; font-size: inherit; }
.scope-hint { margin: 0; padding: var(--space-3); text-align: center; }
@media (pointer: coarse) {
  .scope-link, .scope-remove { min-height: 2.25rem; }
  .scope-search input { font-size: 1rem; }
}
</style>
