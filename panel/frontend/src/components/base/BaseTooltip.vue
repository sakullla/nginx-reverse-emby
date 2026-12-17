<template>
  <span
    ref="anchorRef"
    class="base-tooltip-anchor"
    @mouseenter="scheduleShow"
    @mouseleave="hide"
    @focusin="show"
    @focusout="hide"
    @keydown.escape="onEscape"
  >
    <slot />
    <Teleport to="body">
      <span
        v-if="visible && content"
        :id="tooltipId"
        class="base-tooltip"
        :class="`base-tooltip--${placement}`"
        role="tooltip"
        :style="bubbleStyle"
      >{{ content }}</span>
    </Teleport>
  </span>
</template>

<script setup>
import { nextTick, onBeforeUnmount, onMounted, ref, useId, watch } from 'vue'

const props = defineProps({
  content: { type: String, default: '' },
  placement: {
    type: String,
    default: 'top',
    validator: (value) => ['top', 'bottom', 'left', 'right'].includes(value),
  },
  delay: { type: Number, default: 300 },
  disabled: { type: Boolean, default: false },
})

const anchorRef = ref(null)
const visible = ref(false)
const bubbleStyle = ref({})
const tooltipId = `base-tooltip-${useId()}`
let timer = null

const FOCUSABLE = 'a[href], button, input, select, textarea, [tabindex]:not([tabindex="-1"])'

// The tooltip describes the first focusable element inside the anchor.
function target() {
  const anchor = anchorRef.value
  if (!anchor) return null
  return anchor.querySelector(FOCUSABLE) || anchor.firstElementChild || anchor
}

function linkDescription() {
  const el = target()
  if (!el || !props.content) return
  const existing = (el.getAttribute('aria-describedby') || '').split(/\s+/).filter(Boolean)
  if (!existing.includes(tooltipId)) {
    el.setAttribute('aria-describedby', [...existing, tooltipId].join(' '))
  }
}

function position() {
  const anchor = anchorRef.value
  if (!anchor || typeof anchor.getBoundingClientRect !== 'function') return
  const rect = anchor.getBoundingClientRect()
  const gap = 6
  const style = { position: 'fixed' }
  if (props.placement === 'bottom') {
    style.top = `${Math.round(rect.bottom + gap)}px`
    style.left = `${Math.round(rect.left + rect.width / 2)}px`
  } else if (props.placement === 'left') {
    style.top = `${Math.round(rect.top + rect.height / 2)}px`
    style.left = `${Math.round(rect.left - gap)}px`
  } else if (props.placement === 'right') {
    style.top = `${Math.round(rect.top + rect.height / 2)}px`
    style.left = `${Math.round(rect.right + gap)}px`
  } else {
    style.top = `${Math.round(rect.top - gap)}px`
    style.left = `${Math.round(rect.left + rect.width / 2)}px`
  }
  bubbleStyle.value = style
}

async function show() {
  if (props.disabled || !props.content) return
  clearTimeout(timer)
  position()
  visible.value = true
  await nextTick()
}

function scheduleShow() {
  if (props.disabled || !props.content) return
  clearTimeout(timer)
  timer = setTimeout(show, props.delay)
}

function hide() {
  clearTimeout(timer)
  visible.value = false
}

function onEscape(event) {
  if (!visible.value) return
  event.stopPropagation()
  hide()
}

onMounted(linkDescription)
watch(() => props.content, () => nextTick(linkDescription))
onBeforeUnmount(() => clearTimeout(timer))

defineExpose({ show, hide })
</script>

<style scoped>
.base-tooltip-anchor {
  display: inline-flex;
  max-width: 100%;
}

.base-tooltip {
  z-index: var(--z-tooltip);
  max-width: 18rem;
  padding: var(--space-1) var(--space-2);
  border-radius: var(--radius-sm);
  background: var(--color-text-primary);
  color: var(--color-bg-surface);
  font-size: var(--text-xs);
  line-height: 1.45;
  box-shadow: var(--shadow-md);
  pointer-events: none;
  white-space: normal;
  animation: base-tooltip-in var(--duration-fast) var(--ease-default);
}

.base-tooltip--top { transform: translate(-50%, -100%); }
.base-tooltip--bottom { transform: translate(-50%, 0); }
.base-tooltip--left { transform: translate(-100%, -50%); }
.base-tooltip--right { transform: translate(0, -50%); }

@keyframes base-tooltip-in {
  from { opacity: 0; }
  to { opacity: 1; }
}
</style>
