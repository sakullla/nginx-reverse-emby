<template>
  <nav class="settings-nav" :aria-label="resolvedLabel">
    <BaseSelect
      class="settings-nav__picker"
      data-testid="settings-section-picker"
      :aria-label="resolvedLabel + ' · ' + activeLabel"
      :model-value="activeTab"
      :options="options"
      align="end"
      @update:model-value="$emit('update:activeTab', $event)"
    />
    <div class="settings-nav__groups">
      <div
        v-for="group in groupedTabs"
        :key="group.id"
        class="settings-nav__group"
        role="group"
        :aria-labelledby="group.label ? `settings-nav-group-${group.id}` : undefined"
        :data-testid="`settings-nav-group-${group.id}`"
      >
        <div
          v-if="group.label"
          :id="`settings-nav-group-${group.id}`"
          class="settings-nav__group-title"
        >
          {{ group.label }}
        </div>
        <div class="settings-nav__list">
          <button
            v-for="tab in group.tabs"
            :key="tab.id"
            type="button"
            class="settings-nav__item"
            :class="{ active: activeTab === tab.id }"
            :aria-current="activeTab === tab.id ? 'page' : undefined"
            :data-testid="`settings-nav-${tab.id}`"
            @click="$emit('update:activeTab', tab.id)"
          >
            <span v-if="tab.icon" class="settings-nav__icon" :class="tab.icon" aria-hidden="true"></span>
            <span class="settings-nav__text">{{ tab.label }}</span>
          </button>
        </div>
      </div>
    </div>

  </nav>
</template>

<script setup>
import { computed } from 'vue'
import { BaseSelect } from '../base'
import { useI18n } from '../../i18n'

const props = defineProps({
  activeTab: { type: String, required: true },
  tabs: { type: Array, required: true },
  label: { type: String, default: '' }
})

defineEmits(['update:activeTab'])

const { t } = useI18n()
const resolvedLabel = computed(() => props.label || t('settings.navLabel'))

const options = computed(() => props.tabs.map(({ id, label }) => ({ value: id, label })))
const activeLabel = computed(() => props.tabs.find(tab => tab.id === props.activeTab)?.label || '')

const groupedTabs = computed(() => {
  const groups = []
  const byId = new Map()
  for (const tab of props.tabs) {
    const id = String(tab?.group || 'default')
    let bucket = byId.get(id)
    if (!bucket) {
      bucket = { id, label: tab?.groupLabel || '', tabs: [] }
      byId.set(id, bucket)
      groups.push(bucket)
    }
    bucket.tabs.push(tab)
  }
  return groups
})
</script>

<style scoped>
.settings-nav {
  min-width: 0;
  max-width: 100%;
}

.settings-nav__groups, .settings-nav__list {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
}

.settings-nav__groups { gap: var(--space-4); }
.settings-nav__list { gap: var(--space-1); }
.settings-nav__picker { display: none; }

.settings-nav__group-title {
  padding: 0 var(--space-3) var(--space-1-5);
  color: var(--color-text-muted);
  font-size: 0.6875rem;
  font-weight: var(--font-semibold);
  letter-spacing: 0.04em;
  text-transform: uppercase;
}

.settings-nav__item {
  position: relative;
  display: flex;
  align-items: center;
  gap: var(--space-2-5);
  width: 100%;
  min-height: 2.25rem;
  padding: var(--space-1-5) var(--space-3);
  border: 0;
  border-radius: var(--radius-control);
  background: transparent;
  color: var(--color-text-secondary);
  font: inherit;
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
  text-align: left;
  cursor: pointer;
  transition:
    color var(--duration-fast) var(--ease-default),
    background-color var(--duration-fast) var(--ease-default),
    box-shadow var(--duration-fast) var(--ease-default);
}

.settings-nav__icon {
  width: 1.0625rem;
  height: 1.0625rem;
  flex-shrink: 0;
  color: var(--color-text-muted);
  transition: color var(--duration-fast) var(--ease-default);
}

.settings-nav__item:hover {
  color: var(--color-text-primary);
  background: var(--color-bg-hover);
}

.settings-nav__item:hover .settings-nav__icon {
  color: var(--color-text-primary);
}

.settings-nav__item.active {
  color: var(--color-text-primary);
  font-weight: var(--font-semibold);
  background: var(--color-sidebar-active-bg);
  box-shadow: var(--shadow-sidebar-active);
}

.settings-nav__item.active::before {
  content: '';
  position: absolute;
  left: 0;
  top: 0.4375rem;
  bottom: 0.4375rem;
  width: 2.5px;
  border-radius: 0 var(--radius-full) var(--radius-full) 0;
  background: var(--color-nav-indicator, var(--color-primary));
}

.settings-nav__item.active .settings-nav__icon {
  color: var(--color-primary);
}

.settings-nav__text { overflow-wrap: anywhere; }

@media (max-width: 839px) {
  .settings-nav__groups { display: none; }
  .settings-nav__picker {
    display: block;
    width: clamp(8.5rem, 42vw, 12.5rem);
  }

  .settings-nav__picker :deep(.base-select__trigger) {
    background: var(--color-bg-surface);
    border: 1px solid var(--color-border-control);
    box-shadow: none;
    font-weight: var(--font-medium);
  }
  .settings-nav__picker :deep(.base-select__trigger:focus-visible) { box-shadow: var(--shadow-focus); }
}
@media (max-width: 480px) {
  .settings-nav:lang(en) { flex: 1 0 min(100%, 11rem); }
  .settings-nav__picker:lang(en) { width: 100%; }
}
</style>
