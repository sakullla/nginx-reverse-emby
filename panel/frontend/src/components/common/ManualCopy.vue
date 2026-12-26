<template>
  <label class="manual-copy">
    <span role="alert">{{ t('ui.manualCopy') }}</span>
    <textarea readonly rows="2" :value="text" @focus="$event.target.select()" />
  </label>
</template>

<script setup>
import { useI18n } from '../../i18n'

defineProps({ text: { type: String, required: true } })
const { t } = useI18n()
</script>

<style scoped>
.manual-copy {
  display: grid;
  flex: 1 0 100%;
  gap: var(--space-1);
  font-size: var(--text-xs);
}

.manual-copy textarea {
  width: 100%;
  min-width: 0;
  color: inherit;
  background: var(--color-bg-subtle);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-control);
  padding: var(--space-1-5);
  box-sizing: border-box;
  font: inherit;
  resize: none;
}
</style>
