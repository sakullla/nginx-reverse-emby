<template>
  <nav class="settings-nav" :aria-label="resolvedLabel">
    <div class="settings-nav__label">{{ resolvedLabel }}</div>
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
  gap: var(--space-1);
  padding: var(--space-6) 0;
  min-width: 180px;
  flex-shrink: 0;
}
.settings-nav__label {
  padding: 0 var(--space-5) var(--space-3);
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
  text-transform: uppercase;
  letter-spacing: 0.05em;
  font-weight: var(--font-semibold);
}
.settings-nav__item {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  padding: var(--space-2-5) var(--space-4);
  margin: 0 var(--space-2);
  border: none;
  border-left: 3px solid transparent;
  background: none;
  cursor: pointer;
  font-family: inherit;
  font-size: var(--text-sm);
  color: var(--color-text-secondary);
  border-radius: var(--radius-sm);
  transition: color var(--duration-fast) var(--ease-default),
              background-color var(--duration-fast) var(--ease-default),
              border-color var(--duration-fast) var(--ease-default);
  width: calc(100% - var(--space-4));
  text-align: left;
}
.settings-nav__item:hover {
  color: var(--color-text-primary);
  background: var(--color-bg-subtle);
}
.settings-nav__item.active {
  color: var(--color-primary);
  font-weight: var(--font-semibold);
  border-left-color: var(--color-primary);
  background: var(--color-primary-subtle);
}
.settings-nav__icon {
  display: inline-flex;
  align-items: center;
  font-size: var(--text-base);
  line-height: 1;
}

.settings-nav__icon svg { flex-shrink: 0; }

@media (max-width: 767px) {
  .settings-nav {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    padding: var(--space-2);
    min-width: unset;
    border-bottom: 1px solid var(--color-border-default);
    gap: var(--space-1);
  }
  .settings-nav__label { display: none; }
  .settings-nav__item {
    padding: var(--space-3);
    justify-content: center;
    min-height: 44px;
    margin: 0;
    width: auto;
    border-left: none;
    border-bottom: 2px solid transparent;
    border-radius: var(--radius-md);
    white-space: nowrap;
  }
  .settings-nav__item.active {
    border-left-color: transparent;
    border-bottom-color: var(--color-primary);
    background: var(--color-primary-subtle);
  }
}
</style>
