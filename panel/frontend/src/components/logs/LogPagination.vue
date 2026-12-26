<template>
  <ListPagination
    v-if="total > 20 || (total > 0 && pageSize !== 50)"
    ref="pager"
    :page="page"
    :page-size="pageSize"
    :total="total"
    :test-prefix="kind"
    :data-testid="kind + '-pagination'"
    :busy="busy"
    @update:page="navigate('page', $event)"
  >
    <template #settings>
      <div class="log-page-size">
        {{ t('logs.pageSizeLabel') }}
        <BaseSelect
          :model-value="pageSize"
          :options="kind === 'audit' ? AUDIT_PAGE_SIZE_OPTIONS : CLIENT_PAGE_SIZE_OPTIONS"
          :disabled="busy"
          :aria-label="t('logs.pageSizeLabel')"
          size="sm"
          :data-testid="kind + '-page-size'"
          @update:model-value="navigate('size', $event)"
        />
      </div>
    </template>
  </ListPagination>
</template>

<script setup>
import { ref } from 'vue'
import BaseSelect from '../base/BaseSelect.vue'
import ListPagination from '../common/ListPagination.vue'
import { useI18n } from '../../i18n'
import { CLIENT_PAGE_SIZE_OPTIONS, AUDIT_PAGE_SIZE_OPTIONS } from './logHelpers'

defineProps({
  kind: { type: String, required: true },
  total: { type: Number, required: true },
  page: { type: Number, required: true },
  pageSize: { type: Number, required: true },
  busy: Boolean
})
const { t } = useI18n()
const emit = defineEmits(['page', 'size'])
const pager = ref(null)

function navigate(event, value) {
  const table = pager.value?.$el?.parentElement?.querySelector('.logs-table-wrap')
  if (table) {
    table.focus({ preventScroll: true })
    table.scrollIntoView?.({ block: 'start' })
  }
  emit(event, value)
}
</script>

<style scoped>
.log-page-size {
  display: inline-flex;
  align-items: center;
  gap: var(--space-2);
  font-size: var(--text-xs);
  color: var(--color-text-secondary);
  white-space: nowrap;
}
</style>
