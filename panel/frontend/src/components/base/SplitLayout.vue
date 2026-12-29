<template>
  <div class="split-layout" :class="{ 'split-layout--expanded': expanded }">
    <div class="split-layout__main">
      <slot />
    </div>
    <aside
      class="split-layout__aside"
      :aria-label="asideLabel || t('ui.split.summary')"
      data-testid="split-layout-aside"
    >
      <div :id="panelId" class="split-layout__panel" data-testid="split-layout-panel">
        <slot name="aside" />
      </div>
      <div class="split-layout__footer">
        <!-- Below 1024px: one-line summary that expands the full panel. -->
        <button
          type="button"
          class="split-layout__toggle"
          :aria-expanded="expanded ? 'true' : 'false'"
          :aria-controls="panelId"
          data-testid="split-layout-toggle"
          @click="setExpanded(!expanded)"
        >
          <span class="split-layout__compact"><slot name="aside-compact">{{ asideLabel || t('ui.split.summary') }}</slot></span>
          <span class="split-layout__toggle-label">{{ expanded ? t('ui.split.hideSummary') : t('ui.split.showSummary') }}</span>
          <span class="split-layout__chevron i-ph-caret-up" aria-hidden="true"></span>
        </button>
        <div v-if="$slots['aside-actions']" class="split-layout__actions">
          <slot name="aside-actions" />
        </div>
      </div>
    </aside>
  </div>
</template>

<script setup>
import { ref, useId, watch } from 'vue'
import { useI18n } from '../../i18n'

// Form + live summary layout. ≥ 1024px: the form on the left and a sticky
// summary column on the right (#aside, then #aside-actions). Below 1024px the
// summary becomes a bar pinned to the bottom of the scrolling content with a
// one-line #aside-compact and the actions; the toggle expands the full
// summary above the bar. Each slot renders exactly once.
const props = defineProps({
  asideLabel: { type: String, default: '' },
  // v-model:expanded — small-screen summary state (ignored on desktop).
  expanded: { type: Boolean, default: false },
})

const emit = defineEmits(['update:expanded'])

const { t } = useI18n()
const panelId = `split-layout-panel-${useId()}`
const expanded = ref(props.expanded)

watch(() => props.expanded, (value) => { expanded.value = value })

function setExpanded(value) {
  expanded.value = value
  emit('update:expanded', value)
}
</script>

<style scoped>
.split-layout {
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(18rem, 22.5rem);
  align-items: start;
  gap: var(--space-6);
  min-width: 0;
}

.split-layout__main {
  display: grid;
  gap: var(--space-5);
  min-width: 0;
}

/* Desktop: sticky refined surface summary card */
.split-layout__aside {
  position: sticky;
  top: var(--space-6);
  display: flex;
  flex-direction: column;
  min-width: 0;
  max-height: calc(100vh - var(--header-height) - var(--space-12));
  max-height: calc(100dvh - var(--header-height) - var(--space-12));
  padding: var(--space-5);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-xl);
  background: var(--color-bg-surface);
  box-shadow: var(--shadow-surface);
  box-sizing: border-box;
}

.split-layout__panel {
  display: grid;
  gap: var(--space-4);
  min-height: 0;
  padding: 0 0 var(--space-5);
  overflow-y: auto;
}

.split-layout__footer {
  display: flex;
  align-items: center;
  gap: var(--space-2);
}

.split-layout__toggle {
  display: none;
}

.split-layout__actions {
  display: flex;
  flex: 1 1 auto;
  flex-wrap: wrap;
  gap: var(--space-2);
  padding: var(--space-4) 0 0;
  border-top: 1px solid var(--color-border-subtle);
}

.split-layout__actions > :deep(*) {
  flex: 1 1 auto;
}

@media (max-width: 1023px) {
  .split-layout {
    grid-template-columns: minmax(0, 1fr);
    gap: var(--space-4);
  }

  /* Pinned to the bottom of the scroll container while the form scrolls. */
  .split-layout__aside {
    top: auto;
    bottom: 0;
    z-index: var(--z-sticky);
    max-height: none;
    padding: 0;
    border: 0;
    border-top: 1px solid var(--color-border-default);
    border-radius: var(--radius-2xl) var(--radius-2xl) 0 0;
    background: var(--color-bg-surface-raised);
    box-shadow: 0 -12px 28px -16px rgb(var(--shadow-color) / var(--shadow-alpha-lg));
  }

  .split-layout__panel {
    display: none;
    max-height: 60vh;
    max-height: 60dvh;
    padding: var(--space-4) var(--space-4) var(--space-2);
  }

  .split-layout--expanded .split-layout__panel {
    display: grid;
  }

  .split-layout__footer {
    padding: var(--space-2) var(--space-3);
    padding-bottom: max(var(--space-2), env(safe-area-inset-bottom, 0px));
  }

  .split-layout--expanded .split-layout__footer {
    border-top: 1px solid var(--color-border-subtle);
  }

  .split-layout__toggle {
    flex: 1 1 auto;
    display: flex;
    align-items: center;
    gap: var(--space-2);
    min-width: 0;
    min-height: var(--control-height-md);
    padding: 0 var(--space-2);
    border: 0;
    border-radius: var(--radius-control);
    background: transparent;
    color: var(--color-text-primary);
    font: inherit;
    font-size: var(--text-sm);
    text-align: left;
    cursor: pointer;
  }

  .split-layout__toggle:hover {
    background: var(--color-bg-hover);
  }

  .split-layout__toggle:focus-visible {
    outline: none;
    box-shadow: var(--shadow-focus);
  }

  .split-layout__compact {
    flex: 1 1 auto;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    font-weight: var(--font-medium);
  }

  .split-layout__toggle-label {
    position: absolute;
    width: 1px;
    height: 1px;
    margin: -1px;
    overflow: hidden;
    clip: rect(0 0 0 0);
    white-space: nowrap;
  }

  .split-layout__chevron {
    flex-shrink: 0;
    width: 1rem;
    height: 1rem;
    color: var(--color-text-muted);
    transition: transform var(--duration-fast) var(--ease-default);
  }

  .split-layout--expanded .split-layout__chevron {
    transform: rotate(180deg);
  }

  .split-layout__actions {
    flex: 0 0 auto;
    flex-wrap: nowrap;
    padding: 0;
    border-top: 0;
  }
}
</style>
