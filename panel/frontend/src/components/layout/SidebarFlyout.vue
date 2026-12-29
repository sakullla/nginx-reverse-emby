<template>
  <Teleport to="body">
    <Transition name="flyout">
      <div
        v-if="open && section"
        :id="`sidebar-popup-${section.key}`"
        ref="panelRef"
        class="sidebar-flyout"
        :class="{ 'sidebar-flyout--pinned': pinned }"
        :style="panelStyle"
        role="menu"
        :aria-label="section.label"
        :data-nav-flyout="section.key"
        @mouseenter="$emit('mouseenter')"
        @mouseleave="$emit('mouseleave')"
        @keydown="onKeydown"
      >
        <div class="sidebar-flyout__header">
          <span class="sidebar-flyout__title">{{ section.label }}</span>
          <span
            v-if="section.externalList && section.items?.length"
            class="sidebar-flyout__count"
            aria-hidden="true"
          >{{ section.items.length }}</span>
        </div>

        <div class="sidebar-flyout__list" :class="{ 'sidebar-flyout__list--apps': section.externalList }">
          <template v-for="item in section.items" :key="item.key">
            <a
              v-if="item.external || item.href"
              :href="item.href"
              class="sidebar-flyout__item sidebar-flyout__item--app"
              role="menuitem"
              :title="item.title || item.label"
              @click="$emit('close', false)"
            >
              <NavIcon :name="item.icon || 'pluginApps'" class="sidebar-flyout__item-icon" />
              <span class="sidebar-flyout__item-label">{{ item.label }}</span>
              <span class="sidebar-flyout__ext i-ph-arrow-up-right" aria-hidden="true"></span>
            </a>
            <RouterLink
              v-else
              :to="item.to"
              class="sidebar-flyout__item"
              :class="{ 'sidebar-flyout__item--active': isItemActive(item) }"
              role="menuitem"
              :title="item.title || undefined"
              :aria-current="isItemActive(item) ? 'page' : undefined"
              @click="$emit('close', false)"
            >
              <NavIcon :name="item.icon" class="sidebar-flyout__item-icon" />
              <span class="sidebar-flyout__item-label">{{ item.label }}</span>
            </RouterLink>
          </template>
        </div>
      </div>
    </Transition>
  </Teleport>
</template>

<script setup>
import { computed, nextTick, onMounted, onUnmounted, ref, watch } from 'vue'
import { RouterLink } from 'vue-router'
import { useI18n } from '../../i18n'
import NavIcon from './NavIcon.vue'

const VIEWPORT_MARGIN = 8
const OFFSET_X = 10

const props = defineProps({
  open: { type: Boolean, default: false },
  pinned: { type: Boolean, default: false },
  section: { type: Object, default: null },
  anchorEl: { type: Object, default: null },
  isItemActive: { type: Function, required: true }
})

const emit = defineEmits(['mouseenter', 'mouseleave', 'close'])

const { t } = useI18n()
const panelRef = ref(null)
const coords = ref({ top: VIEWPORT_MARGIN, left: 70 })

const panelStyle = computed(() => ({
  top: `${coords.value.top}px`,
  left: `${coords.value.left}px`
}))

function menuItems() {
  return [...(panelRef.value?.querySelectorAll('[role="menuitem"]') || [])]
}

function updatePosition() {
  const anchor = props.anchorEl
  if (!anchor?.getBoundingClientRect) return
  const rect = anchor.getBoundingClientRect()
  const vw = window.innerWidth || 1024
  const vh = window.innerHeight || 768
  const panelRect = panelRef.value?.getBoundingClientRect?.()
  const panelHeight = panelRect?.height || 0
  const panelWidth = panelRect?.width || 224

  let left = Math.round(rect.right + OFFSET_X)
  if (left + panelWidth > vw - VIEWPORT_MARGIN) {
    left = Math.max(VIEWPORT_MARGIN, vw - panelWidth - VIEWPORT_MARGIN)
  }

  let top = Math.round(rect.top - 4)
  if (panelHeight > 0 && top + panelHeight > vh - VIEWPORT_MARGIN) {
    top = Math.max(VIEWPORT_MARGIN, vh - panelHeight - VIEWPORT_MARGIN)
  } else {
    top = Math.max(VIEWPORT_MARGIN, top)
  }

  coords.value = { top, left }
}

function focusItem(mode = 'first') {
  const items = menuItems()
  if (!items.length) return
  if (mode === 'last') {
    items[items.length - 1]?.focus()
    return
  }
  const active = items.find((item) => item.getAttribute('aria-current') === 'page')
  ;(active || items[0])?.focus()
}

defineExpose({ focusItem, updatePosition })

function onKeydown(event) {
  if (event.key === 'Escape') {
    event.preventDefault()
    event.stopPropagation()
    emit('close', true)
    return
  }
  if (event.key === 'Tab') {
    emit('close', false)
    return
  }
  if (!['ArrowDown', 'ArrowUp', 'Home', 'End'].includes(event.key)) return
  const items = menuItems()
  if (!items.length) return
  event.preventDefault()
  const current = items.indexOf(document.activeElement)
  let nextIndex = 0
  if (event.key === 'Home') nextIndex = 0
  else if (event.key === 'End') nextIndex = items.length - 1
  else {
    const step = event.key === 'ArrowDown' ? 1 : -1
    nextIndex = current < 0 ? 0 : (current + step + items.length) % items.length
  }
  items[nextIndex]?.focus()
}

function onDocumentPointerDown(event) {
  if (!props.open) return
  const target = event.target
  if (panelRef.value?.contains(target)) return
  if (props.anchorEl?.contains?.(target)) return
  emit('close', false)
}

function onDocumentKeydown(event) {
  if (event.key === 'Escape' && props.open) {
    event.preventDefault()
    emit('close', true)
  }
}

watch(
  () => [props.open, props.anchorEl, props.section?.key, props.section?.pluginApps?.length],
  async ([isOpen]) => {
    if (!isOpen) return
    updatePosition()
    await nextTick()
    updatePosition()
  },
  { immediate: true }
)

onMounted(() => {
  document.addEventListener('pointerdown', onDocumentPointerDown)
  document.addEventListener('keydown', onDocumentKeydown)
  window.addEventListener('resize', updatePosition)
  window.addEventListener('scroll', updatePosition, true)
})

onUnmounted(() => {
  document.removeEventListener('pointerdown', onDocumentPointerDown)
  document.removeEventListener('keydown', onDocumentKeydown)
  window.removeEventListener('resize', updatePosition)
  window.removeEventListener('scroll', updatePosition, true)
})
</script>

<style scoped>
.sidebar-flyout {
  position: fixed;
  z-index: var(--z-popover);
  min-width: 13.5rem;
  max-width: min(17rem, calc(100vw - 4.75rem));
  max-height: calc(100dvh - 16px);
  overflow-y: auto;
  overscroll-behavior: contain;
  padding: var(--space-1-5);
  border: 1px solid var(--color-glass-border);
  border-radius: var(--radius-xl);
  background: var(--color-glass-bg);
  backdrop-filter: blur(var(--chrome-blur));
  -webkit-backdrop-filter: blur(var(--chrome-blur));
  box-shadow: var(--shadow-popover);
  box-sizing: border-box;
}

/* Hover-intent bridge across the horizontal gap from the rail icon */
.sidebar-flyout::before {
  content: '';
  position: absolute;
  top: 0;
  bottom: 0;
  left: -12px;
  width: 12px;
}

.sidebar-flyout__header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2);
  padding: var(--space-1-5) var(--space-2-5) var(--space-1);
}

.sidebar-flyout__title {
  color: var(--color-text-primary);
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
  letter-spacing: -0.01em;
}

.sidebar-flyout__count,
.sidebar-flyout__subcount {
  padding: 0.0625rem 0.4rem;
  border-radius: var(--radius-full);
  background: var(--color-bg-subtle);
  font-size: 0.6875rem;
  font-weight: var(--font-semibold);
  font-variant-numeric: tabular-nums;
  color: var(--color-text-muted);
}

.sidebar-flyout__list {
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.sidebar-flyout__sep {
  height: 1px;
  margin: var(--space-1-5) var(--space-1);
  background: var(--color-border-subtle);
}

.sidebar-flyout__subhead {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: var(--space-1) var(--space-2-5) var(--space-0-5);
  color: var(--color-text-muted);
  font-size: 0.6875rem;
  font-weight: var(--font-medium);
}

.sidebar-flyout__item {
  position: relative;
  display: flex;
  align-items: center;
  gap: var(--space-2);
  min-height: 2rem;
  padding: 0 var(--space-2-5);
  border-radius: var(--radius-sm);
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
  text-decoration: none;
  transition:
    background var(--duration-fast) var(--ease-default),
    color var(--duration-fast) var(--ease-default);
}

.sidebar-flyout__item--app {
  min-height: 1.875rem;
  font-weight: var(--font-normal);
}

.sidebar-flyout__item-icon {
  width: 0.9375rem;
  height: 0.9375rem;
  color: var(--color-text-tertiary);
  transition: color var(--duration-fast) var(--ease-default);
}

.sidebar-flyout__item-label {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.sidebar-flyout__ext {
  width: 0.75rem;
  height: 0.75rem;
  flex-shrink: 0;
  color: var(--color-text-muted);
  opacity: 0.55;
  transition:
    opacity var(--duration-fast) var(--ease-default),
    color var(--duration-fast) var(--ease-default),
    transform var(--duration-fast) var(--ease-default);
}

.sidebar-flyout__item:hover,
.sidebar-flyout__item:focus-visible {
  background: var(--color-bg-hover);
  color: var(--color-text-primary);
}

.sidebar-flyout__item:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.sidebar-flyout__item:hover .sidebar-flyout__item-icon,
.sidebar-flyout__item:focus-visible .sidebar-flyout__item-icon {
  color: var(--color-text-secondary);
}

.sidebar-flyout__item:hover .sidebar-flyout__ext,
.sidebar-flyout__item:focus-visible .sidebar-flyout__ext {
  opacity: 1;
  color: var(--color-text-secondary);
  transform: translate(1px, -1px);
}

.sidebar-flyout__item--active,
.sidebar-flyout__item--active:hover {
  background: color-mix(in srgb, var(--color-nav-selected) 88%, var(--color-primary-subtle));
  color: var(--color-sidebar-active-text, var(--color-text-primary));
  font-weight: var(--font-semibold);
}

.sidebar-flyout__item--active::before {
  content: '';
  position: absolute;
  left: 0;
  top: 0.375rem;
  bottom: 0.375rem;
  width: 3px;
  border-radius: 0 var(--radius-full) var(--radius-full) 0;
  background: var(--gradient-brand);
}

.sidebar-flyout__item--active .sidebar-flyout__item-icon,
.sidebar-flyout__item--active:hover .sidebar-flyout__item-icon {
  color: var(--color-primary);
}

.flyout-enter-active,
.flyout-leave-active {
  transition:
    opacity var(--duration-fast) var(--ease-default),
    transform var(--duration-fast) var(--ease-default);
}

.flyout-enter-from,
.flyout-leave-to {
  opacity: 0;
  transform: translateX(-4px);
}
</style>
