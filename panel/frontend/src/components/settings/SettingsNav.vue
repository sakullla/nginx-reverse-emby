<template>
  <nav class="settings-nav" :aria-label="resolvedLabel">
    <div class="settings-nav__label">{{ resolvedLabel }}</div>
    <div class="settings-nav__list">
      <button
        v-for="tab in tabs"
        :key="tab.id"
        type="button"
        class="settings-nav__item"
        :class="{ active: activeTab === tab.id }"
        :aria-current="activeTab === tab.id ? 'page' : undefined"
        @click="$emit('update:activeTab', tab.id)"
      >
        <span v-if="$slots['tab-icon'] || tab.icon" class="settings-nav__icon">
          <slot name="tab-icon" :tab="tab">{{ tab.icon }}</slot>
        </span>
        <span class="settings-nav__text">{{ tab.label }}</span>
      </button>
    </div>
  </nav>
</template>

<script setup>
import { computed } from 'vue'
import { useI18n } from '../../i18n'

const props = defineProps({
  activeTab: { type: String, required: true },
  tabs: { type: Array, required: true },
  label: { type: String, default: '' }
})

defineEmits(['update:activeTab'])

const { t } = useI18n()
const resolvedLabel = computed(() => props.label || t('settings.navLabel'))
</script>

<style scoped>
.settings-nav {
  display: flex;
  flex-direction: column;
  gap: var(--space-2);
  padding: var(--space-5) var(--space-3);
  width: 212px;
  flex-shrink: 0;
  box-sizing: border-box;
}

.settings-nav__label {
  padding: 0 var(--space-3) var(--space-1);
  font-size: var(--text-2xs);
  color: var(--color-text-muted);
  text-transform: uppercase;
  letter-spacing: 0.06em;
  font-weight: var(--font-semibold);
}

.settings-nav__list {
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.settings-nav__item {
  display: flex;
  align-items: center;
  gap: var(--space-2-5);
  width: 100%;
  padding: var(--space-2) var(--space-3);
  border: 1px solid transparent;
  background: transparent;
  cursor: pointer;
  font-family: inherit;
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
  color: var(--color-text-secondary);
  border-radius: var(--radius-md);
  text-align: left;
  transition: color var(--duration-fast) var(--ease-default),
              background-color var(--duration-fast) var(--ease-default),
              border-color var(--duration-fast) var(--ease-default),
              box-shadow var(--duration-fast) var(--ease-default);
}

.settings-nav__item:hover {
  color: var(--color-text-primary);
  background: var(--color-bg-hover);
}

.settings-nav__item:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.settings-nav__item.active {
  color: var(--color-text-primary);
  font-weight: var(--font-semibold);
  background: var(--color-bg-surface);
  border-color: var(--color-border-default);
  box-shadow: var(--shadow-xs);
}

.settings-nav__item.active .settings-nav__icon {
  color: var(--color-primary);
}

.settings-nav__icon {
  display: inline-flex;
  align-items: center;
  color: var(--color-text-tertiary);
  flex-shrink: 0;
}

.settings-nav__icon svg {
  flex-shrink: 0;
}

.settings-nav__text {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

@media (max-width: 767px) {
  .settings-nav {
    width: auto;
    padding: var(--space-2-5);
    border-bottom: 1px solid var(--color-border-subtle);
  }

  .settings-nav__label {
    display: none;
  }

  .settings-nav__list {
    display: flex;
    flex-direction: row;
    flex-wrap: wrap;
    gap: var(--space-1-5);
  }

  .settings-nav__item {
    width: auto;
    flex: 1 1 auto;
    justify-content: center;
    min-height: 38px;
    padding: var(--space-2) var(--space-3);
    font-size: var(--text-xs);
  }
}
</style>
