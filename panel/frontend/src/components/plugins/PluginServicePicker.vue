<template>
  <ResourcePicker
    v-model:search="search"
    class="plugin-service-select"
    kind="plugin_service"
    :model-value="modelValue ?? ''"
    :items="rows"
    :total="total"
    :has-more="Boolean(source.hasNextPage.value)"
    :loading="Boolean(source.isLoading.value)"
    :loading-more="Boolean(source.isFetchingNextPage.value)"
    :searching="Boolean(source.isFetching.value) && !source.isFetchingNextPage.value && !source.isLoading.value"
    :error="source.error.value || null"
    :known-items="knownRows"
    :item-key="itemKey"
    :item-label="itemLabel"
    :recent="false"
    :placeholder="t('plugins.declarative.servicePicker.placeholder')"
    :search-placeholder="t('plugins.declarative.servicePicker.search')"
    :empty-text="t('plugins.declarative.servicePicker.empty')"
    :aria-label="ariaLabel"
    :id="id"
    :disabled="disabled"
    :invalid="invalid"
    :clearable="clearable"
    :item-height="48"
    data-test="declarative-service-picker"
    @update:model-value="emit('update:modelValue', $event)"
    @change="onChange"
    @load-more="loadMore"
    @retry="source.refetch()"
    @open="open = true"
    @close="open = false"
  >
    <template #option="{ item }">
      <span class="plugin-service-select__main">
        <span class="plugin-service-select__name">{{ item.label }}</span>
        <span v-if="item.meta" class="plugin-service-select__meta">{{ item.meta }}</span>
      </span>
    </template>
  </ResourcePicker>
</template>

<script setup>
// Searchable, paged service source for declarative plugin service selects:
// server-side q on GET /services (debounced), name-sorted pages of 50
// (within the 100 page_size cap) loaded while scrolling, so every visible
// service can be chosen. Values keep the select's option shape (numeric
// service id, or the rule_ref string in http_rule mode); a pick is reported
// through `pick` so the host can add it to the field's allowed options.
import { computed, ref } from 'vue'
import { useInfiniteQuery } from '@tanstack/vue-query'
import ResourcePicker from '../pickers/ResourcePicker.vue'
import * as hostApi from '../../api'
import { useI18n } from '../../i18n'
import { useDebouncedRef } from '../../hooks/useDebouncedRef'
import { serviceEntrySummary, serviceSelectOptions } from './pluginServiceSelection.js'

const PLUGIN_SERVICE_PICKER_PAGE_SIZE = 50

const props = defineProps({
  modelValue: { type: [String, Number], default: '' },
  // 'service_id' (numeric ids) or 'http_rule' (rule_ref strings).
  mode: { type: String, default: 'service_id' },
  // '' | 'web' | 'port'
  kind: { type: String, default: '' },
  // Already known options ({ value, label }), e.g. the current value.
  options: { type: Array, default: () => [] },
  ariaLabel: { type: String, default: '' },
  id: { type: String, default: '' },
  disabled: { type: Boolean, default: false },
  invalid: { type: Boolean, default: false },
  clearable: { type: Boolean, default: true }
})

const emit = defineEmits(['update:modelValue', 'pick'])
const { t } = useI18n()

const open = ref(false)
const search = ref('')
const searchQuery = useDebouncedRef(() => search.value.trim())
const params = computed(() => ({
  ...(props.kind ? { kind: props.kind } : {}),
  ...(searchQuery.value ? { q: searchQuery.value } : {}),
  pageSize: PLUGIN_SERVICE_PICKER_PAGE_SIZE,
  sort: 'name'
}))

const source = useInfiniteQuery({
  queryKey: computed(() => ['services', 'plugin-service-picker', params.value]),
  queryFn: ({ pageParam }) => hostApi.fetchServicesPage({ ...params.value, page: pageParam }),
  initialPageParam: 1,
  getNextPageParam: (lastPage, allPages) => {
    const loaded = allPages.reduce((sum, page) => sum + (page?.items?.length || 0), 0)
    return loaded < (Number(lastPage?.total) || 0) && (lastPage?.items?.length || 0) > 0 ? allPages.length + 1 : undefined
  },
  enabled: open,
  placeholderData: (previous) => previous,
  shallow: true
})

function rowOf(service) {
  const [option] = serviceSelectOptions([service], { mode: props.mode, kind: props.kind })
  if (!option) return null
  const meta = serviceEntrySummary(service)
  return { value: option.value, label: option.label, meta: meta && !option.label.includes(meta.replace(/^https?:\/\//i, '')) ? meta : '', service }
}

const rows = computed(() => (source.data.value?.pages || [])
  .flatMap((page) => page?.items || [])
  .map(rowOf)
  .filter(Boolean))
const total = computed(() => Number(source.data.value?.pages?.[0]?.total) || 0)
const knownRows = computed(() => (props.options || [])
  .filter((option) => option && option.value !== '' && option.value != null)
  .map((option) => ({ value: option.value, label: String(option.label ?? option.value), meta: '' })))

const itemKey = (row) => row?.value
const itemLabel = (row) => String(row?.label ?? row?.value ?? '')

function loadMore() {
  if (source.hasNextPage.value && !source.isFetchingNextPage.value) source.fetchNextPage()
}

function onChange(row) {
  if (row && row.service) emit('pick', row.service)
}
</script>

<style scoped>
.plugin-service-select { width: 100%; }
.plugin-service-select__main { display: flex; flex-direction: column; min-width: 0; }
.plugin-service-select__name,
.plugin-service-select__meta { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.plugin-service-select__meta { color: var(--color-text-tertiary); font-size: 0.75rem; }
</style>
