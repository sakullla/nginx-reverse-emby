<template>
  <span class="topbar__help-entry">
    <button
      id="shell-help-trigger"
      type="button"
      class="topbar__icon-btn topbar__help"
      :aria-label="t('help.buttonLabel')"
      :title="t('help.buttonLabel') + '  (?)'"
      aria-keyshortcuts="?"
      aria-haspopup="dialog"
      :aria-expanded="open ? 'true' : 'false'"
      data-testid="help-entry-btn"
      @click="$emit('open')"
    >
      <span class="i-ph-question" aria-hidden="true"></span>
    </button>
  </span>
</template>

<script setup>
import { useI18n } from '../../i18n'

defineProps({ open: Boolean })
defineEmits(['open'])
const { t } = useI18n()
</script>

<style scoped>
.topbar__help-entry { display: inline-flex; flex-shrink: 0; }

.topbar__icon-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: var(--control-height-icon);
  height: var(--control-height-icon);
  border: 0;
  border-radius: var(--radius-control);
  background: transparent;
  color: var(--color-text-tertiary);
  cursor: pointer;
  transition: background var(--duration-fast) var(--ease-default), color var(--duration-fast) var(--ease-default);
}

.topbar__icon-btn:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.topbar__icon-btn > span[aria-hidden] {
  width: 1.25rem;
  height: 1.25rem;
}

.topbar__icon-btn:hover {
  background: var(--color-bg-hover);
  color: var(--color-text-primary);
}

@media (max-width: 1023px) {
  .topbar__icon-btn { min-width: 2.75rem; height: 2.75rem; }
}
</style>
