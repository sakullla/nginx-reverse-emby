<template>
  <span
    ref="rootRef"
    class="info-tip"
    @mouseenter="onPointerEnter"
    @mouseleave="onPointerLeave"
    @focusout="onFocusOut"
    @keydown.escape="onEscape"
  >
    <button
      ref="triggerRef"
      type="button"
      class="info-tip__trigger"
      :class="{ 'info-tip__trigger--open': open }"
      :aria-label="label || t('ui.infoTip.label')"
      :aria-expanded="open ? 'true' : 'false'"
      :aria-controls="open ? bubbleId : undefined"
      :aria-describedby="open ? bubbleId : undefined"
      data-testid="info-tip-trigger"
      @click="toggle"
      @focus="onTriggerFocus"
    >
      <span class="info-tip__icon i-ph-info" aria-hidden="true"></span>
    </button>
    <span
      v-if="open && hasContent"
      :id="bubbleId"
      ref="bubbleRef"
      class="info-tip__bubble"
      :class="`info-tip__bubble--${resolvedPlacement}`"
      :role="learnMoreHref || $slots.default ? 'dialog' : 'tooltip'"
      :aria-label="learnMoreHref || $slots.default ? (label || t('ui.infoTip.label')) : undefined"
      :style="bubbleStyle"
      data-testid="info-tip-bubble"
    >
      <span class="info-tip__text"><slot>{{ content }}</slot></span>
      <a
        v-if="learnMoreHref"
        class="info-tip__link"
        :href="learnMoreHref"
        target="_blank"
        rel="noopener noreferrer"
      >{{ learnMoreLabel || t('ui.field.learnMore') }}</a>
    </span>
  </span>
</template>

<script setup>
import { computed, nextTick, onBeforeUnmount, ref, useId, useSlots } from 'vue'
import { useI18n } from '../../i18n'

// On-demand explanation behind a small "i" button. Hover or keyboard focus
// shows it, click/tap pins it (touch), Escape or an outside click closes it.
// The bubble stays in the DOM after the trigger, so an optional "learn more"
// link is the next tab stop; fixed positioning keeps it clear of clipping
// containers and inside the viewport.
const props = defineProps({
  content: { type: String, default: '' },
  label: { type: String, default: '' },
  learnMoreHref: { type: String, default: '' },
  learnMoreLabel: { type: String, default: '' },
  placement: {
    type: String,
    default: 'top',
    validator: (value) => ['top', 'bottom'].includes(value),
  },
  delay: { type: Number, default: 200 },
})

const { t } = useI18n()
const slots = useSlots()
const rootRef = ref(null)
const triggerRef = ref(null)
const bubbleRef = ref(null)
const open = ref(false)
const pinned = ref(false)
const bubbleStyle = ref({})
const resolvedPlacement = ref(props.placement)
const bubbleId = `info-tip-${useId()}`
let hoverTimer = null
// Focus returned to the trigger after Escape must not reopen the bubble.
let suppressFocusOpen = false

const hasContent = computed(() => Boolean(props.content || slots.default || props.learnMoreHref))

const BUBBLE_MAX_WIDTH = 288
const VIEWPORT_MARGIN = 8
const GAP = 8

function resolveBounds(trigger) {
  const viewportWidth = window.innerWidth || 0
  const viewportHeight = window.innerHeight || 0
  let left = 0
  let top = 0
  let right = viewportWidth
  let bottom = viewportHeight

  // Clamp inside the enclosing layout surface (<main>, drawer, modal) so the
  // fixed bubble stays clear of higher-z-index chrome (sidebar, top bar) and
  // modal backdrops when that surface establishes its own stacking context.
  const container = trigger.closest?.('main, [role="dialog"], [role="alertdialog"]')
  if (container && typeof container.getBoundingClientRect === 'function') {
    const cr = container.getBoundingClientRect()
    if (cr.width > 0 && cr.height > 0) {
      left = Math.max(left, cr.left)
      top = Math.max(top, cr.top)
      right = viewportWidth ? Math.min(right, cr.right) : cr.right
      bottom = viewportHeight ? Math.min(bottom, cr.bottom) : cr.bottom
    }
  }

  return { left, top, right, bottom }
}

// Fixed coordinates are applied first, then corrected by the measured
// offset: an ancestor with a transform (dialogs, drawers) becomes the
// containing block of a fixed element, which would otherwise shift it.
async function position() {
  const trigger = triggerRef.value
  if (!trigger || typeof trigger.getBoundingClientRect !== 'function') return
  const rect = trigger.getBoundingClientRect()
  const bounds = resolveBounds(trigger)
  const hasHorizontalBounds = bounds.right > bounds.left
  const hasVerticalBounds = bounds.bottom > bounds.top
  const minLeft = bounds.left + VIEWPORT_MARGIN
  const maxRight = bounds.right - VIEWPORT_MARGIN
  const availableWidth = hasHorizontalBounds ? Math.max(0, maxRight - minLeft) : BUBBLE_MAX_WIDTH
  const width = availableWidth > 0 ? Math.min(BUBBLE_MAX_WIDTH, availableWidth) : BUBBLE_MAX_WIDTH
  let left = rect.left + rect.width / 2 - width / 2
  if (hasHorizontalBounds) {
    left = Math.min(Math.max(minLeft, left), Math.max(minLeft, maxRight - width))
  }
  const initialLeft = Math.round(left)
  const initialTop = Math.round(rect.bottom + GAP)
  bubbleStyle.value = {
    position: 'fixed',
    left: `${initialLeft}px`,
    top: `${initialTop}px`,
    width: `${Math.round(width)}px`,
  }
  resolvedPlacement.value = props.placement
  await nextTick()
  const bubble = bubbleRef.value
  if (!bubble || typeof bubble.getBoundingClientRect !== 'function') return
  const box = bubble.getBoundingClientRect()
  const minTop = bounds.top + VIEWPORT_MARGIN
  const maxBottom = bounds.bottom - VIEWPORT_MARGIN
  const roomAbove = rect.top - GAP - minTop
  const roomBelow = hasVerticalBounds ? maxBottom - rect.bottom - GAP : Infinity
  let placement = props.placement
  if (placement === 'top' && box.height > roomAbove && roomBelow > roomAbove) placement = 'bottom'
  if (placement === 'bottom' && hasVerticalBounds && box.height > roomBelow && roomAbove > roomBelow) placement = 'top'
  resolvedPlacement.value = placement
  let intendedTop = placement === 'top' ? rect.top - GAP - box.height : rect.bottom + GAP
  if (hasVerticalBounds) {
    intendedTop = Math.min(Math.max(minTop, intendedTop), Math.max(minTop, maxBottom - box.height))
  }
  const dx = left - box.left
  const dy = intendedTop - box.top
  bubbleStyle.value = {
    ...bubbleStyle.value,
    left: `${Math.round(initialLeft + dx)}px`,
    top: `${Math.round(initialTop + dy)}px`,
  }
}

function show() {
  if (!hasContent.value) return
  clearTimeout(hoverTimer)
  if (!open.value) {
    open.value = true
    document.addEventListener('pointerdown', onDocumentPointerDown, true)
    window.addEventListener('resize', position)
  }
  position()
}

function hide() {
  clearTimeout(hoverTimer)
  pinned.value = false
  if (!open.value) return
  open.value = false
  document.removeEventListener('pointerdown', onDocumentPointerDown, true)
  window.removeEventListener('resize', position)
}

function toggle() {
  if (open.value && pinned.value) {
    hide()
    return
  }
  pinned.value = true
  show()
}

function onTriggerFocus() {
  if (suppressFocusOpen) {
    suppressFocusOpen = false
    return
  }
  show()
}

function onPointerEnter() {
  clearTimeout(hoverTimer)
  hoverTimer = setTimeout(show, props.delay)
}

function onPointerLeave() {
  clearTimeout(hoverTimer)
  if (pinned.value) return
  if (rootRef.value?.contains(document.activeElement)) return
  hide()
}

function onFocusOut(event) {
  const next = event.relatedTarget
  if (next && rootRef.value?.contains(next)) return
  hide()
}

async function onEscape(event) {
  if (!open.value) return
  event.stopPropagation()
  hide()
  await nextTick()
  if (document.activeElement !== triggerRef.value) {
    suppressFocusOpen = true
    triggerRef.value?.focus()
    suppressFocusOpen = false
  }
}

function onDocumentPointerDown(event) {
  if (rootRef.value?.contains(event.target)) return
  hide()
}

onBeforeUnmount(() => {
  clearTimeout(hoverTimer)
  document.removeEventListener('pointerdown', onDocumentPointerDown, true)
  window.removeEventListener('resize', position)
})

defineExpose({ show, hide, open })
</script>

<style scoped>
.info-tip {
  position: relative;
  display: inline-flex;
  align-items: center;
  vertical-align: middle;
}

.info-tip__trigger {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 1.25rem;
  height: 1.25rem;
  padding: 0;
  border: 0;
  border-radius: var(--radius-full);
  background: transparent;
  color: var(--color-text-muted);
  opacity: 0.56;
  cursor: help;
  transition: opacity var(--duration-fast) var(--ease-default), color var(--duration-fast) var(--ease-default), background-color var(--duration-fast) var(--ease-default);
}

.info-tip__trigger:hover,
.info-tip__trigger--open {
  opacity: 1;
  color: var(--color-primary);
  background: var(--color-primary-50);
}

.info-tip__trigger:focus-visible {
  outline: none;
  opacity: 1;
  box-shadow: var(--shadow-focus);
  color: var(--color-primary);
}

.info-tip__icon {
  width: 0.9375rem;
  height: 0.9375rem;
}

.info-tip__bubble {
  z-index: var(--z-tooltip);
  display: grid;
  gap: var(--space-1-5);
  box-sizing: border-box;
  padding: var(--space-2-5) var(--space-3);
  border-radius: var(--radius-lg);
  background: var(--color-bg-surface-raised);
  box-shadow: var(--shadow-popover);
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
  font-weight: var(--font-normal);
  line-height: 1.55;
  text-align: left;
  white-space: normal;
  animation: info-tip-in var(--duration-fast) var(--ease-default);
}

.info-tip__text {
  overflow-wrap: anywhere;
}

.info-tip__link {
  justify-self: start;
  color: var(--color-primary);
  font-weight: var(--font-medium);
  text-decoration: none;
}

.info-tip__link:hover {
  text-decoration: underline;
}

@keyframes info-tip-in {
  from { opacity: 0; transform: translateY(2px); }
  to { opacity: 1; transform: translateY(0); }
}
</style>
