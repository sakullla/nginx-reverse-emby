<template>
  <ResourcePicker
    ref="pickerRef"
    v-model:search="search"
    class="certificate-picker"
    :kind="kind"
    :multiple="multiple"
    :max-chips="maxChips"
    :model-value="value"
    :items="source.items.value"
    :total="source.total.value"
    :has-more="Boolean(source.hasNextPage.value)"
    :loading="Boolean(source.isLoading.value)"
    :loading-more="Boolean(source.isFetchingNextPage.value)"
    :searching="Boolean(source.isFetching.value) && !source.isFetchingNextPage.value && !source.isLoading.value"
    :error="source.error.value || null"
    :known-items="knownItems"
    :item-key="itemKey"
    :item-label="itemLabel"
    :recent="false"
    :empty-value="emptyValue"
    :placeholder="placeholder || pickerText('certificatePlaceholder')"
    :search-placeholder="searchPlaceholder || pickerText('certificateSearch')"
    :aria-label="ariaLabel || pickerText('certificateLabel')"
    :aria-describedby="ariaDescribedby"
    :id="id"
    :disabled="disabled"
    :invalid="invalid"
    :clearable="clearable"
    :item-height="48"
    @update:model-value="onUpdate"
    @load-more="loadMore"
    @retry="retry"
    @open="open = true"
    @close="open = false"
    @intent="prefetch"
  >
    <template #option="{ item }">
      <span class="certificate-picker__main">
        <span class="certificate-picker__title">
          <span class="certificate-picker__id">#{{ item.id }}</span>
          <span class="certificate-picker__domain">{{ item.domain || `#${item.id}` }}</span>
        </span>
        <span class="certificate-picker__meta">{{ metaOf(item) }}</span>
      </span>
    </template>
  </ResourcePicker>
</template>

<script setup>
// Certificate picker over the paged GET /certificates: server-side
// search ("#id=N" exact), optional node scope, infinite pages of 50, and an
// exact id lookup for the selected chip. Values are certificate ids as
// strings, or arrays of strings in multiple mode.
import { computed, ref } from 'vue'
import { useQueryClient } from '@tanstack/vue-query'
import ResourcePicker from './ResourcePicker.vue'
import { pickerText } from './pickerMessages.js'
import { prefetchCertificateOptions, useCertificateOptions, useSelectedCertificates } from '../../hooks/useCertificateOptions'
import { useAuthState } from '../../context/useAuthState'
import { useI18n } from '../../i18n'
import { usageLabel } from '../certs/certificatePresentation'

const props = defineProps({
  modelValue: { type: [Number, String, Array], default: '' },
  multiple: { type: Boolean, default: false },
  kind: { type: String, default: 'certificate' },
  // Node scope (agent id); empty lists the certificates of every node.
  agentId: { type: String, default: '' },
  emptyValue: { type: String, default: '' },
  placeholder: { type: String, default: '' },
  searchPlaceholder: { type: String, default: '' },
  ariaLabel: { type: String, default: '' },
  ariaDescribedby: { type: String, default: '' },
  id: { type: String, default: '' },
  disabled: { type: Boolean, default: false },
  invalid: { type: Boolean, default: false },
  clearable: { type: Boolean, default: true },
  pageSize: { type: Number, default: 50 },
  debounceMs: { type: Number, default: undefined }
})

const emit = defineEmits(['update:modelValue'])

const pickerRef = ref(null)
const open = ref(false)
const search = ref('')

const maxChips = 3
const value = computed(() => {
  if (props.multiple) return Array.isArray(props.modelValue) ? props.modelValue.map(String) : []
  return props.modelValue == null ? '' : String(props.modelValue)
})

const queryClient = useQueryClient()
const { hasToken } = useAuthState()
const { t } = useI18n()

const source = useCertificateOptions({
  q: search,
  agentId: computed(() => props.agentId),
  pageSize: computed(() => props.pageSize),
  queryEnabled: open,
  debounceMs: props.debounceMs
})

function prefetch() {
  if (!hasToken.value) return
  prefetchCertificateOptions(queryClient, {
    q: search.value,
    agentId: props.agentId,
    pageSize: props.pageSize
  })
}
const selectedIds = computed(() => props.multiple ? value.value : [value.value])
const knownItems = useSelectedCertificates(selectedIds, source.items, maxChips)

function itemKey(item) {
  return item?.id === undefined || item?.id === null ? '' : String(item.id)
}

function itemLabel(item) {
  if (!item) return ''
  return `#${item.id} ${item.domain || ''}`.trim()
}

function metaOf(item) {
  return [usageLabel(item, t), !props.agentId && (item.agent_name || item.agent_id)].filter(Boolean).join(' · ')
}

function onUpdate(next) {
  if (props.multiple) {
    emit('update:modelValue', Array.isArray(next) ? next.map(String) : [])
    return
  }
  emit('update:modelValue', next === null || next === undefined ? props.emptyValue : String(next))
}

function loadMore() {
  if (source.hasNextPage.value && !source.isFetchingNextPage.value) source.fetchNextPage()
}

function retry() {
  if (source.isFetchNextPageError?.value) source.fetchNextPage()
  else source.refetch()
}

defineExpose({
  open: () => pickerRef.value?.open(),
  close: () => pickerRef.value?.close(),
  focus: () => pickerRef.value?.focus()
})
</script>

<style scoped>
.certificate-picker__main {
  display: flex;
  flex: 1 1 auto;
  flex-direction: column;
  min-width: 0;
  line-height: 1.3;
}

.certificate-picker__title {
  display: flex;
  gap: var(--space-1-5);
  min-width: 0;
}

.certificate-picker__id {
  flex: 0 0 auto;
  color: var(--color-text-tertiary);
  font-family: var(--font-mono);
  font-size: var(--text-xs);
  line-height: inherit;
}

.certificate-picker__domain,
.certificate-picker__meta {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.certificate-picker__domain {
  color: var(--color-text-primary);
}

.certificate-picker__meta {
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
}
</style>
