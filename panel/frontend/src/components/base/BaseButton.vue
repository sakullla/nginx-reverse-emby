<template>
  <component
    :is="tag"
    v-bind="elementAttrs"
    :aria-busy="loading ? 'true' : undefined"
    class="btn"
    :class="[
      variantClass,
      sizeClass,
      { 'is-loading': loading, 'btn--link': isLink }
    ]"
    @click="handleClick"
  >
    <span v-if="loading" class="spinner-mini" aria-hidden="true"></span>
    <slot />
  </component>
</template>

<script setup>
import { computed, resolveComponent } from 'vue'

// Renders a <button> by default. `to` renders a RouterLink and `href` a plain
// anchor with the same button look, replacing legacy `.btn` classes on links.
// A disabled or loading link falls back to a disabled <button> so it cannot
// navigate and is announced as unavailable.
const props = defineProps({
  to: {
    type: [String, Object],
    default: null
  },
  href: {
    type: String,
    default: ''
  },
  target: {
    type: String,
    default: ''
  },
  rel: {
    type: String,
    default: ''
  },
  type: {
    type: String,
    default: 'button',
    validator: (value) => ['button', 'submit', 'reset'].includes(value)
  },
  variant: {
    type: String,
    default: 'primary',
    validator: (value) => ['primary', 'secondary', 'danger', 'danger-soft', 'ghost', 'success'].includes(value)
  },
  size: {
    type: String,
    default: 'md',
    validator: (value) => ['sm', 'md', 'lg'].includes(value)
  },
  disabled: {
    type: Boolean,
    default: false
  },
  loading: {
    type: Boolean,
    default: false
  }
})

const emit = defineEmits(['click'])

const interactive = computed(() => !props.disabled && !props.loading)
const isRouterLink = computed(() => Boolean(props.to) && interactive.value)
const isAnchor = computed(() => !props.to && Boolean(props.href) && interactive.value)
const isLink = computed(() => isRouterLink.value || isAnchor.value)

const tag = computed(() => {
  if (isRouterLink.value) return resolveComponent('RouterLink')
  if (isAnchor.value) return 'a'
  return 'button'
})

const elementAttrs = computed(() => {
  if (isRouterLink.value) return { to: props.to }
  if (isAnchor.value) {
    const external = props.target === '_blank'
    return {
      href: props.href,
      target: props.target || undefined,
      rel: props.rel || (external ? 'noopener noreferrer' : undefined)
    }
  }
  return { type: props.type, disabled: props.disabled || props.loading }
})

const variantClass = computed(() => {
  switch (props.variant) {
    case 'secondary':
      return 'btn--secondary'
    case 'danger':
      return 'btn--danger'
    case 'danger-soft':
      return 'btn--danger-soft'
    case 'ghost':
      return 'btn--ghost'
    case 'success':
      return 'btn--primary base-button--success'
    default:
      return 'btn--primary'
  }
})

const sizeClass = computed(() => {
  if (props.size === 'sm') return 'btn--sm'
  if (props.size === 'lg') return 'btn--lg'
  return null
})

const handleClick = (event) => {
  if (!interactive.value) return
  emit('click', event)
}
</script>

<style scoped>
.btn--link {
  text-decoration: none;
}

.btn.is-loading {
  color: transparent !important;
  pointer-events: none;
}

.spinner-mini {
  position: absolute;
  top: 50%;
  left: 50%;
  transform: translate(-50%, -50%);
  width: 18px;
  height: 18px;
  border: 2.5px solid color-mix(in srgb, var(--color-text-inverse, #ffffff) 32%, transparent);
  border-top-color: var(--color-text-inverse, #ffffff);
  border-radius: 50%;
  animation: button-spin 0.8s linear infinite;
}

.btn--sm .spinner-mini {
  width: 14px;
  height: 14px;
  border-width: 2px;
}

.btn--primary .spinner-mini {
  border-color: color-mix(in srgb, var(--color-button-ink, #ffffff) 32%, transparent);
  border-top-color: var(--color-button-ink, #ffffff);
}

.base-button--success .spinner-mini {
  border-color: color-mix(in srgb, var(--color-success-on-solid, #ffffff) 32%, transparent);
  border-top-color: var(--color-success-on-solid, #ffffff);
}

.btn--danger .spinner-mini {
  border-color: color-mix(in srgb, var(--color-danger-on-solid, #ffffff) 32%, transparent);
  border-top-color: var(--color-danger-on-solid, #ffffff);
}

.btn--secondary .spinner-mini,
.btn--ghost .spinner-mini {
  border-color: color-mix(in srgb, var(--color-text-primary) 16%, transparent);
  border-top-color: var(--color-primary);
}

.btn--danger-soft .spinner-mini {
  border-color: color-mix(in srgb, var(--color-danger) 24%, transparent);
  border-top-color: var(--color-danger);
}

.base-button--success {
  background: linear-gradient(135deg, var(--color-success-solid), color-mix(in srgb, var(--color-success-solid) 86%, #0d9488)) !important;
  border-color: color-mix(in srgb, var(--color-success-solid) 42%, transparent) !important;
  color: var(--color-success-on-solid) !important;
  box-shadow: inset 0 1px 0 rgb(255 255 255 / 0.22), 0 1px 2px rgb(var(--shadow-color) / 0.16), 0 4px 12px -4px var(--color-success-glow) !important;
}

.base-button--success:hover:not(:disabled) {
  background: linear-gradient(135deg, color-mix(in srgb, var(--color-success-solid) 92%, black), color-mix(in srgb, var(--color-success-solid) 82%, #0f766e)) !important;
  box-shadow: inset 0 1px 0 rgb(255 255 255 / 0.26), 0 2px 6px -1px rgb(var(--shadow-color) / 0.22), 0 8px 16px -5px var(--color-success-glow) !important;
}

@keyframes button-spin {
  to { transform: translate(-50%, -50%) rotate(360deg); }
}
</style>
