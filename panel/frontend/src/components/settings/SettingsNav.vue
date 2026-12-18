<template>
  <nav class="settings-nav" :aria-label="resolvedLabel">
    <div class="settings-nav__list">
      <button
        v-for="tab in tabs"
        :key="tab.id"
        type="button"
        class="settings-nav__item"
        :class="{ active: activeTab === tab.id }"
        :aria-current="activeTab === tab.id ? 'page' : undefined"
        :data-testid="`settings-nav-${tab.id}`"
        @click="$emit('update:activeTab', tab.id)"
      >
        <span v-if="$slots['tab-icon'] || tab.icon" class="settings-nav__icon" aria-hidden="true">
          <slot name="tab-icon" :tab="tab"><span :class="tab.icon"></span></slot>
        </span>
        <span class="settings-nav__text">{{ tab.label }}</span>
      </button>
    </div>
  </nav>
</template>

<script setup>
import { computed } from 'vue'
import { useI18n } from '../../i18n'

// Section navigation for the settings page: a vertical list on desktop and a
// row of wrapping segments on narrow screens. `tab.icon` is an icon class
// (e.g. `i-ph-bell`); the `tab-icon` slot can still render a custom icon.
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
  position: sticky;
  top: var(--space-4);
  align-self: start;
  min-width: 0;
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
  min-height: var(--control-height-md);
  padding: 0 var(--space-3);
  border: 0;
  border-radius: var(--radius-control);
  background: transparent;
  color: var(--color-text-secondary);
  font-family: inherit;
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
  text-align: left;
  cursor: pointer;
  transition: color var(--duration-fast) var(--ease-default),
              background-color var(--duration-fast) var(--ease-default),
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
  box-shadow: var(--shadow-surface);
}

.settings-nav__icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  color: var(--color-text-tertiary);
  font-size: 1rem;
  flex-shrink: 0;
}

.settings-nav__item.active .settings-nav__icon {
  color: var(--color-primary);
}

.settings-nav__text {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

@media (max-width: 767px) {
  .settings-nav {
    position: static;
  }

  .settings-nav__list {
    flex-direction: row;
    flex-wrap: wrap;
    gap: var(--space-1);
    padding: 3px;
    border-radius: var(--radius-control-lg);
    background: var(--color-bg-hover);
  }

  .settings-nav__item {
    width: auto;
    flex: 1 1 auto;
    justify-content: center;
    gap: var(--space-1-5);
    min-height: calc(var(--control-height-md) - 4px);
    padding: 0 var(--space-2-5);
    border-radius: var(--radius-sm);
    font-size: var(--text-xs);
  }

  .settings-nav__item:hover {
    background: transparent;
  }

  .settings-nav__item.active {
    box-shadow: var(--shadow-sm), 0 0 0 1px var(--color-border-subtle);
  }
}
</style>
