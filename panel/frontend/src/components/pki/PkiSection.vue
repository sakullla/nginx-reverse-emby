<template>
  <SectionCard
    class="pki-section"
    :class="[
      `pki-section--${tone}`,
      {
        'pki-section--split': split,
        'pki-section--collapsed': collapsible && collapsed,
      },
    ]"
    :title="title"
    :description="showDescription ? description : ''"
    :quiet="tone === 'quiet'"
    :aria-label="ariaLabel"
  >
    <template v-if="collapsible" #title>
      <button
        type="button"
        class="pki-section__toggle"
        :aria-expanded="(!collapsed).toString()"
        @click="toggle"
      >
        <span class="pki-section__chevron i-ph-caret-down-bold" aria-hidden="true"></span>
        <span class="pki-section__title-text">{{ title }}</span>
      </button>
    </template>
    <template v-if="showDescription && $slots.description" #description>
      <slot name="description" />
    </template>
    <template v-if="$slots.actions" #actions>
      <slot name="actions" />
    </template>

    <div
      v-show="!collapsible || !collapsed"
      class="pki-section__body"
      :class="{ 'pki-section__body--split': split }"
    >
      <slot />
    </div>
  </SectionCard>
</template>

<script setup>
import { computed, ref, watch } from 'vue'
import SectionCard from '../base/SectionCard.vue'

// PKI panel container built on SectionCard (one soft surface, no border).
// Optional collapse state is remembered per panel in localStorage.
const props = defineProps({
  title: { type: String, default: '' },
  description: { type: String, default: '' },
  // Kept for API compatibility; the compact design no longer shows eyebrows.
  eyebrow: { type: String, default: '' },
  ariaLabel: { type: String, default: undefined },
  tone: {
    type: String,
    default: 'default',
    validator: (v) => ['default', 'attention', 'danger', 'quiet'].includes(v),
  },
  split: { type: Boolean, default: false },
  collapsible: { type: Boolean, default: false },
  defaultCollapsed: { type: Boolean, default: false },
  storageKey: { type: String, default: '' },
})

const collapsed = ref(false)
const showDescription = computed(() => !props.collapsible || !collapsed.value)

function storage() {
  try {
    return typeof window !== 'undefined' ? window.localStorage : null
  } catch {
    return null
  }
}

function readStored() {
  if (!props.storageKey) return null
  try {
    const raw = storage()?.getItem(props.storageKey)
    if (raw === '1') return true
    if (raw === '0') return false
  } catch {
    // ignore
  }
  return null
}

function writeStored(value) {
  if (!props.storageKey) return
  try {
    storage()?.setItem(props.storageKey, value ? '1' : '0')
  } catch {
    // ignore
  }
}

function toggle() {
  if (!props.collapsible) return
  collapsed.value = !collapsed.value
  writeStored(collapsed.value)
}

watch(
  () => [props.collapsible, props.defaultCollapsed, props.storageKey],
  () => {
    if (!props.collapsible) {
      collapsed.value = false
      return
    }
    const stored = readStored()
    collapsed.value = stored == null ? props.defaultCollapsed : stored
  },
  { immediate: true }
)
</script>

<style scoped>
.pki-section {
  min-width: 0;
}

.pki-section--collapsed :deep(.section-block__body),
.pki-section :deep(.section-block__body:has(> .pki-section__body:empty)) {
  display: none;
}

.pki-section--collapsed {
  gap: 0;
}

.pki-section__toggle {
  display: inline-flex;
  align-items: center;
  gap: var(--space-2);
  max-width: 100%;
  margin: calc(-1 * var(--space-1)) calc(-1 * var(--space-1-5));
  padding: var(--space-1) var(--space-1-5);
  border: 0;
  border-radius: var(--radius-md);
  background: transparent;
  color: inherit;
  font: inherit;
  text-align: left;
  cursor: pointer;
  transition: background var(--duration-fast) var(--ease-default);
}

.pki-section__toggle:hover {
  background: var(--color-bg-hover);
}

.pki-section__toggle:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.pki-section__chevron {
  flex-shrink: 0;
  width: 0.875rem;
  height: 0.875rem;
  color: var(--color-text-tertiary);
  transition: transform var(--duration-fast) var(--ease-default);
}

.pki-section--collapsed .pki-section__chevron {
  transform: rotate(-90deg);
}

.pki-section__title-text {
  min-width: 0;
}

.pki-section__body {
  display: grid;
  gap: var(--space-4);
  min-width: 0;
}

.pki-section__body--split {
  grid-template-columns: minmax(0, 1fr) minmax(0, 1fr);
  gap: var(--space-6);
}

@media (max-width: 960px) {
  .pki-section__body--split {
    grid-template-columns: 1fr;
  }
}

@media (max-width: 640px) {
  .pki-section :deep(.section-block__actions) {
    width: 100%;
    justify-content: flex-start;
  }
}

@media (prefers-reduced-motion: reduce) {
  .pki-section__chevron {
    transition: none;
  }
}
</style>
