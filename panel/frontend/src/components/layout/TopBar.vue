<template>
  <header class="topbar" :class="{ 'topbar--scrolled': scrolled }">
    <RouterLink to="/" class="topbar__brand" :aria-label="t('brand.homeAria', { brand: BRAND_NAME })">
      <span class="topbar__logo"><BrandMark /></span>
      <span class="topbar__name">{{ BRAND_NAME }}</span>
    </RouterLink>

    <div class="topbar__actions">
      <ShellSearch icon-only @open-search="$emit('open-search')" />
      <HelpEntry />
      <AccountMenu compact />
    </div>
  </header>
</template>

<script setup>
// Phones and tablets only. On desktop the sidebar carries search, help and the
// account, so pages start at the top of the window.
import { RouterLink } from 'vue-router'
import BrandMark from '../base/BrandMark.vue'
import AccountMenu from './AccountMenu.vue'
import HelpEntry from './HelpEntry.vue'
import ShellSearch from './ShellSearch.vue'
import { BRAND_NAME } from '../../constants/brand'
import { useI18n } from '../../i18n'

defineProps({ scrolled: { type: Boolean, default: false } })
defineEmits(['open-search'])

const { t } = useI18n()
</script>

<style scoped>
.topbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2);
  height: calc(3.5rem + env(safe-area-inset-top, 0px));
  padding-top: env(safe-area-inset-top, 0px);
  padding-inline: max(var(--content-gutter), env(safe-area-inset-left)) max(var(--space-2), env(safe-area-inset-right));
  background: var(--color-glass-bg);
  backdrop-filter: blur(var(--chrome-blur));
  -webkit-backdrop-filter: blur(var(--chrome-blur));
  border-bottom: 1px solid transparent;
  position: sticky;
  top: 0;
  z-index: var(--z-sticky);
  flex-shrink: 0;
  box-sizing: border-box;
  transition:
    border-color var(--duration-normal) var(--ease-default),
    box-shadow var(--duration-normal) var(--ease-default);
}

.topbar--scrolled {
  border-bottom-color: var(--color-glass-border);
  box-shadow: var(--shadow-xs);
}

.topbar__brand {
  display: flex;
  align-items: center;
  gap: var(--space-2-5);
  min-width: 0;
  color: var(--color-text-primary);
  text-decoration: none;
}

.topbar__logo {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 30px;
  height: 30px;
  border-radius: var(--radius-md);
  background: var(--color-brand-bg);
  color: var(--color-brand-ink);
  box-shadow: var(--shadow-btn-primary);
  flex-shrink: 0;
}

.topbar__name {
  font-size: var(--text-xl);
  font-weight: var(--font-bold);
  letter-spacing: -0.035em;
  white-space: nowrap;
}

.topbar__actions {
  display: flex;
  align-items: center;
  gap: var(--space-0-5);
  min-width: 0;
}

.topbar__actions :deep(.topbar__search) {
  width: 2.75rem;
  height: 2.75rem;
  border-color: transparent;
  background: transparent;
  box-shadow: none;
  color: var(--color-text-tertiary);
}

.topbar__actions :deep(.topbar__search:hover) {
  background: var(--color-bg-hover);
  color: var(--color-text-primary);
}

.topbar__actions :deep(.topbar__search:focus-visible) { box-shadow: var(--shadow-focus); }

.topbar__actions :deep(.topbar__search-icon) {
  width: 1.25rem;
  height: 1.25rem;
}
</style>
