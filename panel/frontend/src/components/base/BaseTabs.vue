<template>
  <div ref="barRef" class="base-tabs" :class="{ 'base-tabs--page': pageNavigation }" role="tablist" :aria-label="ariaLabel || undefined">
    <button
      v-for="(tab, index) in tabs"
      :key="tab.id"
      :ref="(el) => setTabRef(el, index)"
      type="button"
      class="base-tabs__tab"
      :class="{
        'base-tabs__tab--active': modelValue === tab.id,
        'base-tabs__tab--disabled': Boolean(tab.disabled),
      }"
      :aria-selected="modelValue === tab.id"
      :aria-controls="modelValue === tab.id ? tab.panelId || `tab-panel-${tab.id}` : undefined"
      :tabindex="tab.disabled ? -1 : (tab.id === focusableTabId ? 0 : -1)"
      :disabled="Boolean(tab.disabled)"
      :data-test="tab.dataTest || undefined"
      :data-value="tab.id"
      :data-testid="tab.testId || undefined"
      role="tab"
      @click="selectTab(tab)"
      @keydown="handleKeydown($event, index)"
    >
      <span v-if="tab.iconClass" class="base-tabs__icon" :class="tab.iconClass" aria-hidden="true"></span>
      <span class="base-tabs__label" :class="{ 'base-tabs__label--long': tab.shortLabel }">{{ tab.label }}</span>
      <span v-if="tab.shortLabel" class="base-tabs__short" aria-hidden="true">{{ tab.shortLabel }}</span>
      <span
        v-if="hasBadge(tab)"
        class="base-tabs__badge"
        :class="`base-tabs__badge--${resolveBadgeTone(tab.badgeTone)}`"
      >
        {{ tab.badge }}
      </span>
    </button>
  </div>
</template>

<script setup>
import { computed, nextTick, onBeforeUnmount, onBeforeUpdate, onMounted, ref, watch } from 'vue'

const BADGE_TONES = new Set(['neutral', 'primary', 'success', 'warning', 'danger'])

const props = defineProps({
  tabs: {
    type: Array,
    required: true,
    validator: (value) =>
      Array.isArray(value) &&
      value.every((tab) => tab && typeof tab.id === 'string' && typeof tab.label === 'string'),
  },
  modelValue: {
    type: String,
    default: '',
  },
  ariaLabel: {
    type: String,
    default: '',
  },
  pageNavigation: Boolean,
})

const emit = defineEmits(['update:modelValue'])

const tabRefs = ref([])
const barRef = ref(null)

onBeforeUpdate(() => {
  tabRefs.value = []
})

function setTabRef(el, index) {
  if (el) {
    tabRefs.value[index] = el
  }
}

const focusableTabId = computed(() => {
  const active = props.tabs.find((tab) => tab.id === props.modelValue && !tab.disabled)
  if (active) return active.id
  const firstEnabled = props.tabs.find((tab) => !tab.disabled)
  return firstEnabled ? firstEnabled.id : ''
})

// Deep links and keyboard shortcuts can activate a tab outside the visible
// strip. Move the strip only, leaving the document's scroll position intact.
function revealActiveTab() {
  const bar = barRef.value
  if (!bar || bar.scrollWidth <= bar.clientWidth) return
  const tab = tabRefs.value[props.tabs.findIndex(tab => tab.id === focusableTabId.value)]
  if (!tab) return
  const bounds = bar.getBoundingClientRect()
  const rect = tab.getBoundingClientRect()
  if (rect.right > bounds.right) bar.scrollLeft += rect.right - bounds.right
  else if (rect.left < bounds.left) bar.scrollLeft -= bounds.left - rect.left
}

let resizeObserver
onMounted(() => {
  revealActiveTab()
  if (typeof ResizeObserver === 'function') {
    resizeObserver = new ResizeObserver(revealActiveTab)
    resizeObserver.observe(barRef.value)
  }
})
onBeforeUnmount(() => resizeObserver?.disconnect())
watch([focusableTabId, () => props.tabs.map(tab => [tab.label, tab.badge].join(' ')).join('|')], revealActiveTab, { flush: 'post' })

// A shortcut deep in a long panel can change the active tab. Keep the
// heading in place on short pages and reveal the start of a new panel
// when the tab bar was pinned. The shell scrolls independently of window.
watch(() => props.modelValue, async (id, previous) => {
  if (!props.pageNavigation) return
  const hadFocus = document.getElementById(`tab-panel-${previous}`)?.contains(document.activeElement)
  await nextTick()
  if (id !== props.modelValue) return
  const selected = tabRefs.value[props.tabs.findIndex(tab => tab.id === id)]
  const bar = selected?.parentElement
  const content = bar?.closest('.content')
  const panel = document.getElementById(`tab-panel-${id}`)
  if (hadFocus && document.activeElement === document.body) selected?.focus({ preventScroll: true })
  if (!content || !panel || !content.contains(panel)) return
  const bounds = content.getBoundingClientRect()
  const offset = panel.getBoundingClientRect().top - bounds.top
  const height = bar.offsetHeight
  if (offset < height || offset > bounds.height - 80) {
    content.scrollBy?.({ top: offset - height - 12, behavior: 'instant' })
  } else if (content.scrollTop > 0 && bar.getBoundingClientRect().top > bounds.top + 1) {
    // When a shorter page clamps the old scroll offset, avoid leaving the
    // title row or its actions cut in half above the tab bar.
    const heading = bar.previousElementSibling
    if (heading?.matches('.page-header') && heading.getBoundingClientRect().top < bounds.top) {
      content.scrollBy?.({ top: heading.getBoundingClientRect().top - bounds.top - 12, behavior: 'instant' })
    }
  }
})

function hasBadge(tab) {
  return tab.badge !== undefined && tab.badge !== null && tab.badge !== '' && tab.badge !== false
}

function resolveBadgeTone(tone) {
  return BADGE_TONES.has(tone) ? tone : 'neutral'
}

function selectTab(tab) {
  if (!tab || tab.disabled) return
  if (tab.id !== props.modelValue) {
    emit('update:modelValue', tab.id)
  }
}

function handleKeydown(event, currentIndex) {
  const enabledIndices = []
  for (let i = 0; i < props.tabs.length; i += 1) {
    if (!props.tabs[i]?.disabled) enabledIndices.push(i)
  }
  if (!enabledIndices.length) return

  const currentPos = enabledIndices.indexOf(currentIndex)
  let targetIndex = -1

  if (event.key === 'ArrowRight') {
    const nextPos = currentPos === -1 ? 0 : (currentPos + 1) % enabledIndices.length
    targetIndex = enabledIndices[nextPos]
  } else if (event.key === 'ArrowLeft') {
    const prevPos = currentPos === -1
      ? enabledIndices.length - 1
      : (currentPos - 1 + enabledIndices.length) % enabledIndices.length
    targetIndex = enabledIndices[prevPos]
  } else if (event.key === 'Home') {
    targetIndex = enabledIndices[0]
  } else if (event.key === 'End') {
    targetIndex = enabledIndices[enabledIndices.length - 1]
  } else {
    return
  }

  event.preventDefault()
  const targetTab = props.tabs[targetIndex]
  if (!targetTab) return
  tabRefs.value[targetIndex]?.focus?.()
  selectTab(targetTab)
}
</script>

<style scoped>
.base-tabs {
  display: flex;
  align-items: center;
  gap: var(--space-1);
  border-bottom: 1px solid var(--color-border-default);
  padding: 0;
  overflow-x: auto;
  scrollbar-width: none;
}

.base-tabs::-webkit-scrollbar {
  display: none;
}

.base-tabs__tab {
  position: relative;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: var(--space-1-5);
  padding: var(--space-2-5) var(--space-3);
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
  color: var(--color-text-tertiary);
  background: transparent;
  border: none;
  border-radius: var(--radius-md) var(--radius-md) 0 0;
  cursor: pointer;
  flex-shrink: 0;
  transition: color var(--duration-fast) var(--ease-default),
    background-color var(--duration-fast) var(--ease-default);
  white-space: nowrap;
}

.base-tabs__tab:hover:not(.base-tabs__tab--active):not(:disabled) {
  color: var(--color-text-primary);
  background: color-mix(in srgb, var(--color-bg-hover) 65%, transparent);
}

.base-tabs__tab--active {
  color: var(--color-text-primary);
  font-weight: var(--font-semibold);
}

.base-tabs__tab--active::after {
  content: '';
  position: absolute;
  bottom: 0;
  left: var(--space-2);
  right: var(--space-2);
  height: 2px;
  background: var(--color-primary);
  border-radius: var(--radius-full) var(--radius-full) 0 0;
}

.base-tabs__tab--disabled,
.base-tabs__tab:disabled {
  opacity: 0.5;
  cursor: not-allowed;
}

.base-tabs__tab:focus-visible {
  outline: 2px solid var(--color-focus-ring);
  outline-offset: -3px;
}

.base-tabs__icon {
  flex-shrink: 0;
  font-size: var(--text-base);
}

@media (max-width: 640px) {
  .base-tabs .base-tabs__icon { display: none; }
}

.base-tabs__label {
  display: inline-flex;
  align-items: center;
}

.base-tabs__badge {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  min-width: 1.125rem;
  height: 1.125rem;
  padding: 0 0.375rem;
  border-radius: var(--radius-full);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  line-height: 1;
  font-variant-numeric: tabular-nums;
  box-sizing: border-box;
}

.base-tabs__badge--neutral {
  background: var(--color-bg-subtle);
  color: var(--color-text-secondary);
}

.base-tabs__badge--primary {
  background: var(--color-primary-subtle);
  color: var(--color-primary);
  font-weight: var(--font-semibold);
}

.base-tabs__badge--success {
  background: var(--color-success-soft);
  color: var(--color-success-text);
  font-weight: var(--font-semibold);
}

.base-tabs__badge--warning {
  background: var(--color-warning-soft);
  color: var(--color-warning-text);
  font-weight: var(--font-semibold);
}

.base-tabs__badge--danger {
  background: var(--color-danger-soft);
  color: var(--color-danger-text);
  font-weight: var(--font-semibold);
}

.base-tabs__short { display: none; }

.base-tabs--page {
  gap: var(--space-5);
  min-width: 0;
  background: var(--color-bg-canvas);
  border-color: var(--color-border-default);
}

.base-tabs--page .base-tabs__tab {
  padding-inline: var(--space-1);
  min-height: 2.75rem;
  font-size: var(--text-base);
  color: var(--color-text-secondary);
}

.base-tabs--page .base-tabs__tab--active {
  color: var(--color-primary);
  font-weight: var(--font-semibold);
}

.base-tabs--page .base-tabs__tab--active::after {
  inset-inline: 0;
}

@media (min-height: 34rem) {
  .base-tabs--page {
    position: sticky;
    top: calc(-1 * var(--content-inset-top, 0px));
    z-index: 6;
    /* Cover the row fills that bleed past the content edge while scrolling. */
    box-shadow: -0.5rem 0 0 var(--color-bg-canvas), 0.5rem 0 0 var(--color-bg-canvas);
  }
}

@media (max-width: 540px) {
  .base-tabs--page { gap: 0; }
  .base-tabs--page .base-tabs__tab {
    flex: 1 0 auto;
    padding-inline: var(--space-1);
    gap: var(--space-1);
    font-size: var(--text-sm);
  }

  .base-tabs--page .base-tabs__short { display: inline; }
  .base-tabs--page .base-tabs__label--long {
    position: absolute;
    width: 1px;
    height: 1px;
    overflow: hidden;
    clip-path: inset(50%);
  }
}

@media (max-width: 365px) {
  .base-tabs--page .base-tabs__tab {
    padding-inline: 2px;
    gap: 2px;
    font-size: var(--text-xs);
  }
}
</style>
