<template>
  <div v-if="state?.loading || state?.failed" class="resource-notice" :class="{ 'is-error': state.failed }" role="status">
    <span :class="state.failed ? 'i-ph-warning-circle' : 'i-ph-clock'" aria-hidden="true"></span>
    <span>{{ text }}</span>
    <BaseButton
      v-if="state.failed"
      variant="secondary"
      size="sm"
      :loading="state.fetching"
      :data-testid="'detail-retry-' + kind"
      @click="$emit('retry', kind)"
    >{{ t('common.retry') }}</BaseButton>
  </div>
</template>

<script setup>
import { computed } from 'vue'
import { useI18n } from '../../../i18n'
import BaseButton from '../../base/BaseButton.vue'

const props = defineProps({
  kind: { type: String, required: true },
  state: { type: Object, default: null }
})
defineEmits(['retry'])
const { t } = useI18n()
const text = computed(() => {
  if (!props.state?.failed) return t('common.loading')
  return t(props.state.available ? 'agents.detail.overview.stale' : 'agents.detail.overview.failed')
})
</script>

<style scoped>
.resource-notice {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  min-height: 2.75rem;
  padding: var(--space-2) var(--space-3);
  background: var(--color-bg-subtle);
  border-radius: var(--radius-control);
  font-size: var(--text-sm);
  color: var(--color-text-secondary);
}
.resource-notice.is-error { color: var(--color-warning-text); background: var(--color-warning-soft); }
.resource-notice > :first-child { flex: none; font-size: var(--text-lg); }
.resource-notice button { margin-left: auto; flex: none; }
</style>
