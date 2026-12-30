<template>
  <component
    :is="as"
    class="base-list-card"
    :class="{
      'base-list-card--clickable': clickable,
      'base-list-card--disabled': disabled,
    }"
    :data-status="status"
    :tabindex="clickable ? 0 : null"
    @click="onClick"
    @keydown.enter.self="onKey"
    @keydown.space.self.prevent="onKey"
  >
    <header v-if="$slots['header-left'] || $slots['header-right']" class="base-list-card__header">
      <div v-if="$slots['header-left']" class="base-list-card__header-left">
        <slot name="header-left" />
      </div>
      <div
        v-if="$slots['header-right']"
        class="base-list-card__header-right"
        @click.stop
        @keydown.enter.stop
        @keydown.space.stop
      >
        <slot name="header-right" />
      </div>
    </header>

    <div v-if="title" class="base-list-card__title" :title="title">
      <template v-for="(part, index) in titleParts" :key="index">{{ part }}<wbr v-if="index < titleParts.length - 1" /></template>
    </div>

    <div v-if="$slots.default" class="base-list-card__body">
      <slot />
    </div>

    <footer
      v-if="$slots.footer"
      class="base-list-card__footer"
      @click.stop
      @keydown.enter.stop
      @keydown.space.stop
    >
      <slot name="footer" />
    </footer>
  </component>
</template>

<script setup>
import { computed } from 'vue'
import { breakableUrl } from '../../utils/breakableUrl.js'

const props = defineProps({
  status: {
    type: String,
    default: null,
    validator: (v) => v === null || ['success', 'warning', 'danger', 'info', 'neutral'].includes(v),
  },
  disabled: { type: Boolean, default: false },
  clickable: { type: Boolean, default: true },
  title: { type: String, default: '' },
  as: { type: String, default: 'article' },
})

const emit = defineEmits(['click'])

const titleParts = computed(() => breakableUrl(props.title))

function onClick(e) {
  if (!props.clickable) return
  if (e.target.closest?.('a, input, button, textarea, select, label, summary, [role="switch"]')) return
  // Dragging to copy a hostname should not also open the editor.
  const selection = window.getSelection?.()
  if (selection && !selection.isCollapsed && e.currentTarget.contains(selection.anchorNode)) return
  emit('click', e)
}

function onKey(e) {
  if (!props.clickable) return
  emit('click', e)
}
</script>

<style scoped>
/* Selectable layered tile card. Flattens inside modal/drawer overlays. */
.base-list-card {
  position: relative;
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-card);
  padding: var(--space-4-5);
  display: flex;
  flex-direction: column;
  gap: var(--space-2-5);
  overflow: hidden;
  box-shadow: var(--shadow-surface);
  transition: border-color var(--duration-fast) var(--ease-default),
              box-shadow var(--duration-fast) var(--ease-default),
              transform var(--duration-fast) var(--ease-default);
}

.base-list-card--clickable {
  cursor: pointer;
}

.base-list-card--clickable:hover {
  border-color: var(--color-border-strong);
  box-shadow: var(--shadow-surface-hover);
}

.base-list-card--clickable:focus-visible {
  outline: none;
  border-color: var(--color-primary);
  box-shadow: var(--shadow-focus);
}

.base-list-card--disabled {
  background: var(--color-bg-subtle);
  border-color: var(--color-border-subtle);
  box-shadow: none;
}

.base-list-card--disabled .base-list-card__title {
  color: var(--color-text-tertiary);
}

.base-list-card__header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2-5);
  min-width: 0;
  min-height: 26px;
}

.base-list-card__header-left {
  display: flex;
  align-items: center;
  gap: var(--space-1-5);
  flex-wrap: wrap;
  min-width: 0;
}

.base-list-card__header-right {
  display: flex;
  align-items: center;
  gap: 1px;
  flex-shrink: 0;
  transition: opacity var(--duration-fast) var(--ease-default);
}

/*
 * Actions stay fully visible on every device for discoverability (no hover-reveal);
 * the card's hover border/shadow remains the intent emphasis.
 */

.base-list-card__title {
  font-family: var(--font-sans);
  font-size: var(--text-base);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
  line-height: 1.4;
  letter-spacing: -0.015em;
  display: -webkit-box;
  -webkit-box-orient: vertical;
  -webkit-line-clamp: 2;
  overflow: hidden;
  /* Prefer the <wbr> points after . / :, fall back to any point for unbroken tokens. */
  overflow-wrap: anywhere;
  word-break: normal;
}

.base-list-card__body {
  display: flex;
  flex-direction: column;
  gap: var(--space-2);
  min-width: 0;
}

.base-list-card__footer {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-1);
  min-width: 0;
  margin-top: auto;
  padding-top: var(--space-1);
}

/*
 * Mobile: badges may wrap inside the left column, actions stay on the same row, right-aligned.
 * Center both columns on the cross axis: touch devices grow icon buttons to 44px, so top-aligning
 * would leave the ~20px badge row floating above the button centers.
 */
@media (max-width: 640px) {
  .base-list-card {
    padding: var(--space-3-5, 0.875rem);
  }

  .base-list-card__header {
    flex-wrap: nowrap;
    align-items: center;
    gap: var(--space-1-5);
  }

  .base-list-card__header-left {
    flex: 1 1 auto;
    gap: var(--space-1);
    row-gap: var(--space-1);
  }

  .base-list-card__header-right {
    margin-left: auto;
    gap: 0;
  }
}
</style>

<style>
:is([role="dialog"], [role="alertdialog"], .modal, .drawer) .base-list-card.base-list-card {
  background: transparent;
  border: 0;
  border-bottom: 1px solid var(--color-border-subtle);
  border-radius: 0;
  box-shadow: none;
  padding-inline: 0;
}
</style>
