<script setup>
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { useI18n } from '../../i18n'
import { SEARCH_DEBOUNCE_MS } from '../../hooks/useDebouncedRef'
import { sanitizePluginText } from '../../api/pluginSecurity'
import { bindingServicesForTargets, fetchVisibleServicePage, mergeServiceRows, serviceEntrySummary } from './pluginServiceSelection'
import BaseBadge from '../base/BaseBadge.vue'
import BaseButton from '../base/BaseButton.vue'

const props = defineProps({
  modelValue: { type: Array, required: true },
  services: { type: Array, required: true },
  seed: { type: Object, default: null },
  targets: { type: Array, required: true },
  kinds: { type: Set, required: true },
  bindings: { type: Array, default: () => [] },
  disabled: Boolean,
  itemTest: { type: String, required: true }
})
const emit = defineEmits(['update:modelValue', 'pick'])
const { t } = useI18n()
const query = ref('')
const selectedOnly = ref(false)
const remote = ref([])
const loading = ref(false)
const failed = ref(false)
const nextPage = ref(0)
const term = computed(() => query.value.trim())
let timer
let generation = 0

// Existing bindings can be on later pages. Keep them reviewable by ID even
// when their service metadata hasn't been loaded yet.
const existing = computed(() => bindingServicesForTargets((props.bindings || [])
  .filter(row => ['http_rule', 'l4_rule'].includes(row?.consumer?.kind))
  .map(row => ({
    id: row.consumer.id,
    agent_id: row.target_agent_id,
    kind: row.consumer.kind === 'l4_rule' ? 'port' : 'web'
  })), props.targets, props.kinds))
const selected = computed(() => new Set(props.modelValue.map(Number)))
const rows = computed(() => mergeServiceRows(mergeServiceRows(props.services, remote.value), existing.value).map(service => {
  const id = Number(service.id ?? service.service_id)
  const name = sanitizePluginText(service.name || t('plugins.common.servicePrefix', { id }))
  const address = sanitizePluginText(serviceEntrySummary(service))
  const agent = sanitizePluginText(service.entry_agent_name || service.entry_agent_id || service.agent_id)
  return { service, name, id, address, agent, checked: selected.value.has(id) }
}))
const selectedCount = computed(() => rows.value.filter(row => row.checked).length)
const showSearch = computed(() => props.seed?.more || props.seed?.failed || rows.value.length > 6 || query.value)
const visible = computed(() => {
  const needle = term.value.toLowerCase()
  return rows.value.filter(row => (!selectedOnly.value || row.checked) &&
    (!needle || [row.name, row.address, row.agent, '#' + row.id].some(value => value.toLowerCase().includes(needle))))
})

function clearSearch(event) {
  if (!query.value) return
  event.preventDefault()
  event.stopPropagation()
  query.value = ''
}

function toggle(row) {
  const ids = new Set(selected.value)
  if (row.checked) ids.delete(row.id)
  else {
    ids.add(row.id)
    emit('pick', row.service)
  }
  emit('update:modelValue', Array.from(ids))
  if (row.checked && selectedCount.value === 1) selectedOnly.value = false
}

function reviewSelection() {
  const next = !selectedOnly.value
  if (next && query.value) query.value = ''
  selectedOnly.value = next
}

async function fetchNext() {
  const page = nextPage.value
  if (!page) return
  const request = ++generation
  loading.value = true
  failed.value = false
  try {
    // Continue the shared page in its original order. A new search can
    // narrow that scope on the server, then recheck each row locally.
    const result = await fetchVisibleServicePage({
      page,
      q: term.value,
      kind: term.value && props.kinds.size === 1 ? [...props.kinds][0] : '',
      agentId: term.value && props.targets.length === 1 ? props.targets[0] : ''
    })
    if (request !== generation) return
    const scoped = bindingServicesForTargets(result.items, props.targets, props.kinds)
    remote.value = mergeServiceRows(remote.value, scoped)
    nextPage.value = result.more ? page + 1 : 0
  } catch {
    if (request === generation) failed.value = true
  } finally {
    if (request === generation) loading.value = false
  }
}

function cancelPending() {
  clearTimeout(timer)
  generation++
}
const scope = computed(() => JSON.stringify([props.targets, Array.from(props.kinds)]))
watch([scope, term, () => props.seed?.more, () => props.seed?.failed], ([key], [previous] = []) => {
  cancelPending()
  remote.value = []
  if (term.value || key !== previous) selectedOnly.value = false
  failed.value = Boolean(props.seed?.failed && !term.value)
  loading.value = false
  const incomplete = props.seed?.more || props.seed?.failed
  nextPage.value = incomplete ? (term.value || failed.value ? 1 : 2) : 0
  if (term.value && incomplete) {
    loading.value = true
    timer = setTimeout(fetchNext, SEARCH_DEBOUNCE_MS)
  }
}, { immediate: true })
onBeforeUnmount(cancelPending)
</script>

<template>
  <div class="plugin-bindings">
    <div v-if="showSearch || selectedCount" class="plugin-bindings__tools">
      <input
        v-if="showSearch"
        v-model="query"
        type="search"
        autocomplete="off"
        :aria-label="t('plugins.deploy.serviceSearch')"
        :placeholder="t('plugins.deploy.serviceSearch')"
        data-test="binding-search"
        @keydown.esc="clearSearch"
      >
      <button
        v-if="selectedCount"
        type="button"
        :aria-pressed="selectedOnly"
        :title="t('plugins.deploy.serviceSelectionOnly')"
        data-test="binding-selected"
        @click="reviewSelection"
      >
        <span class="i-ph-check-square" aria-hidden="true" />
        {{ t('plugins.deploy.serviceSelected', { count: selectedCount }) }}
      </button>
    </div>
    <div v-if="visible.length" class="plugin-bindings__list">
      <label v-for="row in visible" :key="row.id" :class="{ 'is-selected': row.checked }">
        <input type="checkbox" :checked="row.checked" :value="row.id" :data-test="itemTest" :disabled="disabled" @change="toggle(row)">
        <span class="plugin-bindings__main">
          <strong>{{ row.name }}</strong>
          <small>#{{ row.id }} · {{ row.agent }}<template v-if="row.address"> · {{ row.address }}</template></small>
        </span>
        <BaseBadge tone="neutral" size="sm">
          {{ t(row.service.kind === 'port' ? 'plugins.deploy.boundServicesKindPort' : 'plugins.deploy.boundServicesKindWeb') }}
        </BaseBadge>
      </label>
    </div>
    <p v-else-if="!loading && !failed" role="status">
      {{ t(nextPage ? 'plugins.deploy.serviceNoPage' : term ? 'plugins.deploy.serviceMatches' : 'plugins.deploy.boundServicesEmpty') }}
    </p>
    <div v-if="failed && !selectedOnly" class="plugin-bindings__tools" role="alert">
      <span>{{ t('plugins.deploy.servicePageError') }}</span>
      <BaseButton variant="secondary" size="sm" data-test="binding-retry" @click="fetchNext">{{ t('plugins.common.retry') }}</BaseButton>
    </div>
    <BaseButton v-else-if="nextPage && !selectedOnly" variant="ghost" size="sm" :loading="loading" :disabled="loading" data-test="binding-more" @click="fetchNext">
      {{ t(loading ? 'plugins.deploy.boundServicesLoading' : 'plugins.deploy.serviceMore') }}
    </BaseButton>
  </div>
</template>

<style scoped>
.plugin-bindings { display: grid; grid-template-columns: minmax(0, 1fr); gap: var(--space-2); min-width: 0; }
.plugin-bindings__tools { display: flex; gap: var(--space-2); align-items: center; flex-wrap: wrap; }
.plugin-bindings__tools input {
  flex: 1 1 8rem;
  min-width: 0;
  min-height: 2.375rem;
  padding: var(--space-2) var(--space-3);
  color: var(--color-text-primary);
  border: 1px solid var(--color-border-control);
  border-radius: var(--radius-control);
  background: var(--color-bg-surface);
  font-size: var(--text-sm);
}
.plugin-bindings__tools > button[aria-pressed] {
  display: flex;
  gap: var(--space-1-5);
  align-items: center;
  min-height: 2.25rem;
  padding: 0 var(--space-2);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-control);
  background: var(--color-bg-surface);
  font-size: var(--text-xs);
  color: var(--color-text-secondary);
  cursor: pointer;
}
.plugin-bindings__tools > button[aria-pressed="true"] { color: var(--color-primary); border-color: currentColor; background: var(--color-primary-100); }
.plugin-bindings__tools :is(input, button):focus-visible { outline: 2px solid var(--color-focus-ring); outline-offset: 1px; }
.plugin-bindings__tools[role="alert"] { font-size: var(--text-sm); color: var(--color-danger-text); }
.plugin-bindings__list { max-height: 15rem; overflow-y: auto; border: 1px solid var(--color-border-subtle); border-radius: var(--radius-md); }
.plugin-bindings__list label { display: flex; align-items: center; min-width: 0; gap: var(--space-2-5); padding: var(--space-2) var(--space-3); cursor: pointer; }
.plugin-bindings__list label + label { border-top: 1px solid var(--color-border-subtle); }
.plugin-bindings__list label:hover { background: var(--color-bg-hover); }
.plugin-bindings__list .is-selected { background: var(--color-primary-100); }
.plugin-bindings__list input { flex: none; accent-color: var(--color-primary); width: 1rem; height: 1rem; margin: 0; }
.plugin-bindings__main { display: grid; grid-template-columns: minmax(0, 1fr); gap: var(--space-0-5); flex: 1; min-width: 0; overflow-wrap: break-word; word-break: normal; }
.plugin-bindings__main strong { font-size: var(--text-sm); font-weight: var(--font-medium); }
.plugin-bindings p, .plugin-bindings__main small { margin: 0; color: var(--color-text-secondary); font-size: var(--text-xs); }
</style>
