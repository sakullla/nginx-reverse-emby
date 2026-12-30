<template>
  <button
    id="shell-search-trigger"
    type="button"
    aria-haspopup="dialog"
    class="topbar__search"
    :class="{ 'topbar__search--icon': iconOnly }"
    :aria-label="iconOnly ? t('topbar.globalSearch') : [t('topbar.searchPlaceholder'), t('topbar.globalSearch')].join(' · ')"
    aria-keyshortcuts="Control+K Meta+K /"
    :title="t('topbar.globalSearchTitle')"
    data-testid="topbar-search"
    @click="$emit('open-search')"
  >
    <span class="topbar__search-icon i-ph-magnifying-glass" aria-hidden="true"></span>
    <span class="topbar__search-label">{{ t('topbar.searchPlaceholder') }}</span>
    <kbd class="topbar__search-kbd" aria-hidden="true">{{ shortcutLabel }}</kbd>
  </button>
</template>

<script setup>
// Trigger of the global search palette (also Ctrl/Cmd+K and "/").
import { useI18n } from '../../i18n'

defineProps({ iconOnly: { type: Boolean, default: false } })
defineEmits(['open-search'])

const { t } = useI18n()
const isMac = typeof navigator !== 'undefined' && /Mac|iPhone|iPad/i.test(navigator.platform || navigator.userAgent || '')
const shortcutLabel = isMac ? '⌘K' : 'Ctrl K'
</script>

<style scoped>
.topbar__search {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  width: clamp(16rem, 26vw, 22rem);
  height: var(--control-height-icon);
  padding: 0 var(--space-2) 0 var(--space-3);
  margin-right: var(--space-1-5);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-control);
  background: var(--color-bg-surface);
  color: var(--color-text-muted);
  font: inherit;
  cursor: pointer;
  transition:
    background-color var(--duration-fast) var(--ease-default),
    border-color var(--duration-fast) var(--ease-default),
    box-shadow var(--duration-fast) var(--ease-default),
    color var(--duration-fast) var(--ease-default);
}

.topbar__search:hover {
  border-color: var(--color-border-strong);
  background: var(--color-bg-surface-raised);
  color: var(--color-text-primary);
}

.topbar__search:hover .topbar__search-icon {
  color: var(--color-primary);
}

.topbar__search-icon {
  width: 1.0625rem;
  height: 1.0625rem;
  flex-shrink: 0;
}

.topbar__search-label {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  text-align: left;
  font-size: var(--text-sm);
}

.topbar__search-kbd {
  padding: 1px var(--space-1-5);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-xs);
  background: var(--color-bg-surface);
  color: var(--color-text-tertiary);
  font-family: var(--font-sans);
  font-size: 0.6875rem;
  font-weight: var(--font-medium);
  line-height: 1.35;
  white-space: nowrap;
}

.topbar__search:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.topbar__search--icon {
  width: 2.5rem;
  height: 2.5rem;
  padding: 0;
  justify-content: center;
}

.topbar__search--icon .topbar__search-label,
.topbar__search--icon .topbar__search-kbd { display: none; }
</style>
