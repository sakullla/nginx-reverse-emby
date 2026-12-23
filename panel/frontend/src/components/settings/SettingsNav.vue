<template>
  <nav class="settings-nav" :aria-label="resolvedLabel">
    <div v-if="hasGroups" class="settings-nav__groups">
      <div
        v-for="group in groupedTabs"
        :key="group.id"
        class="settings-nav__group"
        role="group"
        :aria-labelledby="`settings-nav-group-${group.id}`"
        :data-testid="`settings-nav-group-${group.id}`"
      >
        <div
          v-if="group.label"
          :id="`settings-nav-group-${group.id}`"
          class="settings-nav__group-label"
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
            <span v-if="$slots['tab-icon'] || tab.icon" class="settings-nav__icon" aria-hidden="true">
              <slot name="tab-icon" :tab="tab"><span :class="tab.icon"></span></slot>
            </span>
            <span class="settings-nav__text">{{ tab.label }}</span>
          </button>
        </div>
      </div>
    </div>

    <div v-else class="settings-nav__list">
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

// Section navigation for the settings page: categorized vertical studio rail on
// desktop and a clean horizontal scrollable pill bar on narrow screens.
const props = defineProps({
  activeTab: { type: String, required: true },
  tabs: { type: Array, required: true },
  label: { type: String, default: '' }
})

defineEmits(['update:activeTab'])

const { t } = useI18n()
const resolvedLabel = computed(() => props.label || t('settings.navLabel'))

const hasGroups = computed(() => props.tabs.some((tab) => Boolean(tab?.group)))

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
  position: sticky;
  top: var(--space-4);
  align-self: start;
  min-width: 0;
  max-width: 100%;
}

.settings-nav__groups {
  display: flex;
  flex-direction: column;
  gap: var(--space-4);
  min-width: 0;
}

.settings-nav__group {
  display: flex;
  flex-direction: column;
  gap: var(--space-1);
  min-width: 0;
}

.settings-nav__group-label {
  padding: 0 var(--space-3) var(--space-1);
  font-size: 0.6875rem;
  font-weight: var(--font-semibold);
  letter-spacing: 0.06em;
  text-transform: uppercase;
  color: var(--color-text-muted);
  user-select: none;
}

.settings-nav__list {
  display: flex;
  flex-direction: column;
  gap: 2px;
  min-width: 0;
}

.settings-nav__item {
  position: relative;
  display: flex;
  align-items: center;
  gap: var(--space-2-5);
  width: 100%;
  min-height: var(--control-height-md);
  padding: 0 var(--space-3);
  border: 1px solid transparent;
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
  border-color: var(--color-border-subtle);
  box-shadow: var(--shadow-surface);
}

.settings-nav__item.active::before {
  content: '';
  position: absolute;
  left: 0;
  top: 7px;
  bottom: 7px;
  width: 3px;
  border-radius: 0 var(--radius-full) var(--radius-full) 0;
  background: var(--color-primary);
}

.settings-nav__icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  color: var(--color-text-tertiary);
  font-size: 1rem;
  flex-shrink: 0;
  transition: color var(--duration-fast) var(--ease-default);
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
    width: 100%;
    max-width: 100%;
    overflow: hidden;
  }

  .settings-nav__groups,
  .settings-nav > .settings-nav__list {
    display: flex;
    flex-direction: row;
    flex-wrap: nowrap;
    align-items: center;
    gap: var(--space-1-5);
    padding: 4px;
    border: 1px solid var(--color-border-subtle);
    border-radius: var(--radius-control-lg);
    background: var(--color-bg-subtle);
    overflow-x: auto;
    overscroll-behavior-x: contain;
    scroll-snap-type: x proximity;
    scrollbar-width: none;
    max-width: 100%;
    box-sizing: border-box;
  }

  .settings-nav__groups::-webkit-scrollbar,
  .settings-nav > .settings-nav__list::-webkit-scrollbar {
    display: none;
  }

  .settings-nav__group,
  .settings-nav__groups .settings-nav__list {
    display: contents;
  }

  .settings-nav__group-label {
    display: none;
  }

  .settings-nav__item {
    width: auto;
    flex: 0 0 auto;
    justify-content: center;
    gap: var(--space-1-5);
    min-height: calc(var(--control-height-md) - 4px);
    padding: 0 var(--space-3);
    border-radius: var(--radius-control);
    font-size: var(--text-xs);
    scroll-snap-align: start;
  }

  .settings-nav__item.active::before {
    display: none;
  }

  .settings-nav__item.active {
    box-shadow: var(--shadow-sm);
    border-color: var(--color-border-default);
  }
}
</style>
