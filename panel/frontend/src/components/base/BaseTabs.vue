<template>
  <div class="base-tabs" role="tablist" :aria-label="ariaLabel || undefined">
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
      :aria-controls="`tab-panel-${tab.id}`"
      :tabindex="tab.disabled ? -1 : (tab.id === focusableTabId ? 0 : -1)"
      :disabled="Boolean(tab.disabled)"
      :data-test="tab.dataTest || undefined"
      role="tab"
      @click="selectTab(tab)"
      @keydown="handleKeydown($event, index)"
    >
      <span class="base-tabs__label">{{ tab.label }}</span>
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
import { computed, onBeforeUpdate, ref } from 'vue'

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
})

const emit = defineEmits(['update:modelValue'])

const tabRefs = ref([])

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
  padding: var(--space-2) var(--space-3);
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
  color: var(--color-text-tertiary);
  background: transparent;
  border: none;
  border-radius: var(--radius-sm) var(--radius-sm) 0 0;
  cursor: pointer;
  flex-shrink: 0;
  transition: color var(--duration-fast) var(--ease-default),
    background-color var(--duration-fast) var(--ease-default);
  white-space: nowrap;
}

.base-tabs__tab:hover:not(.base-tabs__tab--active):not(:disabled) {
  color: var(--color-text-primary);
}

.base-tabs__tab--active {
  color: var(--color-text-primary);
}

.base-tabs__tab--active::after {
  content: '';
  position: absolute;
  bottom: 0;
  left: 0;
  right: 0;
  height: 2px;
  background: var(--color-text-primary);
  border-radius: var(--radius-full) var(--radius-full) 0 0;
}

.base-tabs__tab--disabled,
.base-tabs__tab:disabled {
  opacity: 0.5;
  cursor: not-allowed;
}

.base-tabs__tab:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus, 0 0 0 2px var(--color-primary-subtle));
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
  padding: 0 0.35rem;
  border-radius: var(--radius-full);
  font-size: var(--text-2xs);
  font-weight: var(--font-semibold);
  line-height: 1;
  font-variant-numeric: tabular-nums;
}

.base-tabs__badge--neutral {
  background: var(--color-bg-subtle);
  color: var(--color-text-secondary);
  border: 1px solid var(--color-border-subtle);
}

.base-tabs__badge--primary {
  background: var(--color-primary-50);
  color: var(--color-primary);
}

.base-tabs__badge--success {
  background: var(--color-success-50);
  color: var(--color-success);
}

.base-tabs__badge--warning {
  background: var(--color-warning-50);
  color: var(--color-warning);
}

.base-tabs__badge--danger {
  background: var(--color-danger-50);
  color: var(--color-danger);
}
</style>
