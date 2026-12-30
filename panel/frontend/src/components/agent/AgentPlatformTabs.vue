<template>
  <div class="platform-tabs">
    <BaseTabs
      :tabs="tabs"
      :aria-label="t('agents.join.platformLabel')"
      :model-value="modelValue"
      @update:model-value="$emit('update:modelValue', $event)"
    />
    <div :id="panelId" class="platform-tabs__panel" role="tabpanel" :aria-label="currentLabel">
      <slot />
    </div>
  </div>
</template>

<script setup>
import { computed, useId } from 'vue'
import { useI18n } from '../../i18n'
import BaseTabs from '../base/BaseTabs.vue'

const props = defineProps({
  modelValue: { type: String, required: true },
  testPrefix: { type: String, required: true }
})
defineEmits(['update:modelValue'])
const { t } = useI18n()
const panelId = 'platform-panel-' + useId()
const tabs = [
  { id: 'linux', label: 'Linux', iconClass: 'i-ph-linux-logo' },
  { id: 'macos', label: 'macOS', iconClass: 'i-ph-apple-logo' },
  { id: 'windows', label: 'Windows', iconClass: 'i-ph-windows-logo' }
].map(tab => ({ ...tab, testId: props.testPrefix + '-' + tab.id, panelId }))
const currentLabel = computed(() => tabs.find(tab => tab.id === props.modelValue)?.label)
</script>

<style scoped>
.platform-tabs, .platform-tabs__panel {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-3);
  min-width: 0;
}
.platform-tabs { container: platforms / inline-size; }
.platform-tabs :deep(.base-tabs) {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: var(--space-1);
  padding: var(--space-1);
  background: var(--color-bg-subtle);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-lg);
}
.platform-tabs :deep(.base-tabs__tab) {
  min-height: 2.375rem;
  padding: var(--space-1-5) var(--space-1);
  border-radius: var(--radius-md);
  color: var(--color-text-secondary);
}
.platform-tabs :deep(.base-tabs__icon) {
  display: inline-block;
  font-size: 1.1875rem;
}
.platform-tabs :deep(.base-tabs__tab--active) {
  background: var(--color-bg-surface);
  color: var(--color-primary);
  box-shadow: 0 0 0 1px var(--color-primary-200), var(--shadow-xs);
}
.platform-tabs :deep(.base-tabs__tab--active::after) { content: none; }
@container platforms (width < 21rem) {
  .platform-tabs :deep(.base-tabs__tab) { flex-direction: column; gap: 2px; font-size: var(--text-xs); }
}
</style>
