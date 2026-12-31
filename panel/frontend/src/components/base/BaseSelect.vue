<template>
  <div
    ref="rootRef"
    class="base-select"
    :aria-owns="open && teleport ? listId : undefined"
    :class="{
      'base-select--open': open,
      'base-select--disabled': disabled,
      'base-select--invalid': invalid,
      'base-select--sm': size === 'sm',
      'base-select--embedded': variant === 'embedded',
    }"
  >
    <button
      :id="id || undefined"
      ref="triggerRef"
      type="button"
      class="base-select__trigger"
      :disabled="disabled"
      :data-name="name || undefined"
      :data-value="normalizedModelValue"
      :aria-label="triggerLabel"
      :aria-invalid="invalid ? 'true' : undefined"
      :aria-describedby="ariaDescribedby || undefined"
      aria-haspopup="listbox"
      :aria-expanded="open ? 'true' : 'false'"
      :aria-controls="open ? listId : undefined"
      @click="toggle"
      @keydown="onTriggerKeydown"
    >
      <span
        class="base-select__value"
        :class="{ 'base-select__value--placeholder': selectedIndex < 0 }"
        :title="selectedLabel"
      >{{ selectedLabel }}</span>
      <svg class="base-select__chevron" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true">
        <polyline points="6 9 12 15 18 9" />
      </svg>
    </button>

    <Teleport to="body" :disabled="!teleport">
      <Transition name="base-select">
        <ul
          v-if="open"
          :id="listId"
          ref="listRef"
          class="base-select__list"
          :class="[
            `base-select__list--${align}`,
            {
              'base-select__list--teleported': teleport,
              'base-select__list--above': placedAbove,
              'base-select__list--sm': size === 'sm',
            },
          ]"
          :style="teleport ? listStyle : undefined"
          role="listbox"
          tabindex="-1"
          :aria-label="ariaLabel || undefined"
          :aria-activedescendant="activeIndex >= 0 ? optionId(activeIndex) : undefined"
          @keydown="onListKeydown"
        >
          <li
            v-for="(option, index) in options"
            :id="optionId(index)"
            :key="String(option.value)"
            class="base-select__option"
            :class="{
              'base-select__option--active': index === activeIndex,
              'base-select__option--selected': isSelected(option),
              'base-select__option--disabled': Boolean(option.disabled),
            }"
            role="option"
            :data-value="String(option.value)"
            :aria-selected="isSelected(option) ? 'true' : 'false'"
            :aria-disabled="option.disabled ? 'true' : undefined"
            @mousemove="!option.disabled && (activeIndex = index)"
            @click="choose(option)"
          >
            <span class="base-select__option-label">{{ formatLabel(option.label) }}</span>
            <svg
              v-if="isSelected(option)"
              class="base-select__check"
              width="14"
              height="14"
              viewBox="0 0 24 24"
              fill="none"
              stroke="currentColor"
              stroke-width="2.5"
              aria-hidden="true"
            >
              <polyline points="20 6 9 17 4 12" />
            </svg>
          </li>
        </ul>
      </Transition>
    </Teleport>
  </div>
</template>

<script setup>
import { computed, nextTick, ref, useId, watch } from 'vue'
import { useAnchorTracking } from '../../composables/useAnchorTracking'
import { getViewportBounds } from '../../composables/useOverlayViewport'
import { locale } from '../../i18n'
import { translateZhText } from '../../i18n/domTranslator'

function formatLabel(raw) {
  return locale.value === 'en-US' ? translateZhText(String(raw ?? '')) : String(raw ?? '')
}

const props = defineProps({
  modelValue: { type: [String, Number, Boolean], default: '' },
  /** [{ value, label, disabled? }] */
  options: { type: Array, default: () => [] },
  ariaLabel: { type: String, default: '' },
  placeholder: { type: String, default: '请选择' },
  /** Which trigger edge the option list lines up with. */
  align: { type: String, default: 'start', validator: (value) => ['start', 'end'].includes(value) },
  disabled: { type: Boolean, default: false },
  invalid: { type: Boolean, default: false },
  id: { type: String, default: '' },
  name: { type: String, default: '' },
  ariaDescribedby: { type: String, default: '' },
  size: { type: String, default: 'md', validator: (value) => ['sm', 'md'].includes(value) },
  teleport: { type: Boolean, default: true },
  variant: { type: String, default: 'default', validator: (value) => ['default', 'embedded'].includes(value) },
})

const emit = defineEmits(['update:modelValue'])

const open = ref(false)
const activeIndex = ref(-1)
const placedAbove = ref(false)
const listStyle = ref({})
const rootRef = ref(null)
const triggerRef = ref(null)
const listRef = ref(null)

const listId = `base-select-${useId()}`
let typed = ''
let typedAt = 0

const normalizedModelValue = computed(() => (
  props.modelValue === undefined || props.modelValue === null ? '' : String(props.modelValue)
))

function optionId(index) {
  return `${listId}-option-${index}`
}

function isSelected(option) {
  return String(option.value) === normalizedModelValue.value
}

const selectedIndex = computed(() => props.options.findIndex(isSelected))

const selectedLabel = computed(() => {
  const hit = props.options[selectedIndex.value]
  return formatLabel(hit ? hit.label : props.placeholder)
})

// An explicit label must also announce the current choice when the list is closed.
const triggerLabel = computed(() => {
  if (!props.ariaLabel) return undefined
  const label = formatLabel(props.ariaLabel)
  const value = selectedLabel.value
  return value && !label.includes(value) ? [label, value].join(' · ') : label
})

function findFirstEnabledIndex() {
  return props.options.findIndex((option) => !option?.disabled)
}

function findLastEnabledIndex() {
  for (let i = props.options.length - 1; i >= 0; i -= 1) {
    if (!props.options[i]?.disabled) return i
  }
  return -1
}

function findNextEnabledIndex(fromIndex, step) {
  const count = props.options.length
  if (!count) return -1
  let cursor = fromIndex + step
  while (cursor >= 0 && cursor < count) {
    if (!props.options[cursor]?.disabled) return cursor
    cursor += step
  }
  return fromIndex >= 0 && !props.options[fromIndex]?.disabled ? fromIndex : findFirstEnabledIndex()
}

function clamp(value, min, max) {
  return Math.min(Math.max(value, min), max)
}

function updatePosition() {
  if (!props.teleport || !open.value || !triggerRef.value) return
  const rect = triggerRef.value.getBoundingClientRect()
  const viewportWidth = window.innerWidth || 1024
  const { top: viewportTop, bottom: viewportBottom } = getViewportBounds()
  const margin = 8
  const gap = 6

  const maxAllowedWidth = Math.max(160, viewportWidth - margin * 2)
  const triggerWidth = rect.width > 0 ? Math.min(rect.width, maxAllowedWidth) : 0
  const listEl = listRef.value
  const measuredWidth = listEl?.getBoundingClientRect?.().width || listEl?.offsetWidth || 0
  const effectiveWidth = Math.min(Math.max(triggerWidth, measuredWidth, 120), maxAllowedWidth)

  const maxLeft = Math.max(margin, viewportWidth - margin - effectiveWidth)
  const rawLeft = props.align === 'end' ? rect.right - effectiveWidth : rect.left
  const left = clamp(rawLeft, margin, maxLeft)

  const measuredHeight = listEl?.getBoundingClientRect?.().height || listEl?.offsetHeight || 0
  const estimatedHeight = measuredHeight > 0 ? measuredHeight : Math.min(props.options.length * 36 + 12, 256)
  const spaceBelow = viewportBottom - rect.bottom - gap - margin
  const spaceAbove = rect.top - viewportTop - gap - margin
  const placeAbove = spaceBelow < Math.min(estimatedHeight, 200) && spaceAbove > spaceBelow

  placedAbove.value = placeAbove

  const baseStyle = {
    position: 'fixed',
    left: `${Math.round(left)}px`,
    right: 'auto',
    maxWidth: `${Math.round(maxAllowedWidth)}px`,
    zIndex: 'calc(var(--z-popover, 600) + 10)',
  }
  if (triggerWidth > 0) {
    baseStyle.minWidth = `${Math.round(triggerWidth)}px`
  }

  if (placeAbove) {
    const maxHeight = Math.max(120, Math.min(256, spaceAbove))
    const bottom = Math.max(window.innerHeight - viewportBottom + margin, window.innerHeight - rect.top + gap)
    listStyle.value = {
      ...baseStyle,
      top: 'auto',
      bottom: `${Math.round(bottom)}px`,
      maxHeight: `${Math.round(maxHeight)}px`,
    }
    return
  }

  const maxHeight = Math.max(120, Math.min(256, spaceBelow))
  const effectiveHeight = Math.min(estimatedHeight, maxHeight)
  const top = clamp(rect.bottom + gap, viewportTop + margin, Math.max(viewportTop + margin, viewportBottom - margin - effectiveHeight))
  listStyle.value = {
    ...baseStyle,
    top: `${Math.round(top)}px`,
    bottom: 'auto',
    maxHeight: `${Math.round(maxHeight)}px`,
  }
}

async function openList(initialIndex = -1) {
  if (props.disabled || !props.options.length) return
  open.value = true
  const currentSelected = selectedIndex.value
  if (initialIndex >= 0) {
    activeIndex.value = initialIndex
  } else if (currentSelected >= 0 && !props.options[currentSelected]?.disabled) {
    activeIndex.value = currentSelected
  } else {
    activeIndex.value = findFirstEnabledIndex()
  }
  await nextTick()
  updatePosition()
  listRef.value?.focus({ preventScroll: true })
  scrollActiveIntoView()
  if (props.teleport && typeof requestAnimationFrame === 'function') {
    requestAnimationFrame(() => updatePosition())
  }
}

function closeList({ focusTrigger = false } = {}) {
  if (!open.value) return
  typed = ''
  open.value = false
  activeIndex.value = -1
  placedAbove.value = false
  if (focusTrigger) triggerRef.value?.focus({ preventScroll: true })
}

function toggle() {
  if (props.disabled) return
  if (open.value) closeList()
  else openList()
}

function choose(option) {
  if (!option || option.disabled) return
  if (!isSelected(option)) emit('update:modelValue', option.value)
  closeList({ focusTrigger: true })
}

function scrollActiveIntoView() {
  if (activeIndex.value < 0) return
  const node = listRef.value?.querySelector?.(`#${optionId(activeIndex.value)}`)
  node?.scrollIntoView?.({ block: 'nearest' })
}

function setActive(index) {
  if (index < 0 || index >= props.options.length) return
  activeIndex.value = index
  nextTick(scrollActiveIntoView)
}

function typeAhead(event) {
  if (event.altKey || event.ctrlKey || event.metaKey || event.key.length !== 1 || [' ', '/', '?'].includes(event.key)) return
  const now = Date.now()
  const key = event.key.toLocaleLowerCase()
  // Repeating a single letter cycles through matches like a native select.
  const append = typed && now - typedAt < 650 && typed !== key
  typed = append ? typed + key : key
  typedAt = now
  const start = open.value ? activeIndex.value : selectedIndex.value
  const count = props.options.length
  for (let step = 0; step < count; step++) {
    const index = (Math.max(0, start + (append ? 0 : 1)) + step) % count
    const option = props.options[index]
    if (option.disabled || !formatLabel(option.label).trim().toLocaleLowerCase().startsWith(typed)) continue
    event.preventDefault()
    if (open.value) setActive(index)
    else openList(index)
    return
  }
}

function onTriggerKeydown(event) {
  if (props.disabled || event.isComposing || event.keyCode === 229 || event.defaultPrevented) return
  if (event.key === 'Escape' && open.value) {
    event.preventDefault()
    event.stopPropagation()
    closeList({ focusTrigger: true })
    return
  }
  if (['ArrowDown', 'ArrowUp', 'Enter', ' '].includes(event.key)) {
    event.preventDefault()
    if (!open.value) openList()
  } else {
    typeAhead(event)
  }
}

function onListKeydown(event) {
  if (event.isComposing || event.keyCode === 229 || event.defaultPrevented) return
  switch (event.key) {
    case 'ArrowDown':
      event.preventDefault()
      setActive(findNextEnabledIndex(activeIndex.value, 1))
      break
    case 'ArrowUp':
      event.preventDefault()
      setActive(findNextEnabledIndex(activeIndex.value, -1))
      break
    case 'Home':
      event.preventDefault()
      setActive(findFirstEnabledIndex())
      break
    case 'End':
      event.preventDefault()
      setActive(findLastEnabledIndex())
      break
    case 'Enter':
    case ' ': {
      event.preventDefault()
      const option = props.options[activeIndex.value]
      if (option && !option.disabled) choose(option)
      break
    }
    case 'Escape':
      event.preventDefault()
      event.stopPropagation()
      closeList({ focusTrigger: true })
      break
    case 'Tab':
      // The popup is teleported to the end of body. Resume native tab order
      // from the trigger inside the form.
      closeList({ focusTrigger: true })
      break
    default:
      typeAhead(event)
      break
  }
}

function handleClickOutside(event) {
  if (!open.value) return
  const target = event.target
  if (rootRef.value?.contains(target) || listRef.value?.contains(target)) return
  closeList()
}

useAnchorTracking(open, () => (props.teleport ? triggerRef.value : null), updatePosition)

function handleResize() {
  if (open.value && props.teleport) updatePosition()
}

function handleScroll(event) {
  if (!open.value || !props.teleport) return
  if (listRef.value && (event.target === listRef.value || listRef.value.contains(event.target))) return
  updatePosition()
}

watch(
  () => props.disabled,
  (isDisabled) => {
    if (isDisabled) closeList()
  },
)

watch(open, (visible, _, onCleanup) => {
  if (!visible) return
  document.addEventListener('mousedown', handleClickOutside)
  document.addEventListener('focusin', handleClickOutside)
  document.addEventListener('touchstart', handleClickOutside, { passive: true })
  window.addEventListener('resize', handleResize)
  window.addEventListener('scroll', handleScroll, true)
  window.visualViewport?.addEventListener('resize', handleResize)
  onCleanup(() => {
    document.removeEventListener('mousedown', handleClickOutside)
    document.removeEventListener('focusin', handleClickOutside)
    document.removeEventListener('touchstart', handleClickOutside)
    window.removeEventListener('resize', handleResize)
    window.removeEventListener('scroll', handleScroll, true)
    window.visualViewport?.removeEventListener('resize', handleResize)
  })
})
</script>

<style scoped>
.base-select {
  position: relative;
  display: inline-flex;
  min-width: 0;
}

.base-select__trigger {
  display: inline-flex;
  align-items: center;
  gap: var(--space-2);
  width: 100%;
  min-height: var(--control-height-md, 36px);
  padding: var(--space-1-5) var(--space-2-5) var(--space-1-5) var(--space-3);
  border-radius: var(--radius-control);
  border: var(--border-width-thick) solid var(--color-border-control);
  background: var(--color-bg-surface);
  box-shadow: none;
  color: var(--color-text-primary);
  font-size: var(--text-sm);
  font-family: inherit;
  cursor: pointer;
  box-sizing: border-box;
  transition: border-color var(--duration-fast) var(--ease-default),
              box-shadow var(--duration-fast) var(--ease-default),
              background var(--duration-fast) var(--ease-default);
}

.base-select--sm .base-select__trigger {
  min-height: var(--control-height-sm, 30px);
  padding: var(--space-1) var(--space-2) var(--space-1) var(--space-2-5);
  font-size: var(--text-xs);
  border-radius: var(--radius-md);
}

.base-select__trigger:hover:not(:disabled) {
  border-color: var(--color-border-control-hover);
}

.base-select__trigger:focus-visible,
.base-select--open .base-select__trigger {
  outline: none;
  border-color: var(--color-primary);
  box-shadow: var(--shadow-focus);
}

.base-select--invalid .base-select__trigger {
  border-color: var(--color-danger);
}

.base-select--invalid .base-select__trigger:focus-visible,
.base-select--invalid.base-select--open .base-select__trigger {
  border-color: var(--color-danger);
  box-shadow: var(--shadow-focus-danger);
}

.base-select--disabled .base-select__trigger,
.base-select__trigger:disabled {
  opacity: 0.55;
  cursor: not-allowed;
  background: var(--color-bg-subtle);
}

.base-select--embedded .base-select__trigger {
  min-height: 100%;
  border: 0;
  border-right: 1px solid var(--color-border-default);
  border-radius: 0;
  background: transparent;
  box-shadow: none;
}

.base-select--embedded .base-select__trigger:hover:not(:disabled) {
  background: var(--color-bg-hover);
  border-right-color: var(--color-border-default);
}

.base-select--embedded .base-select__trigger:focus-visible,
.base-select--embedded.base-select--open .base-select__trigger {
  box-shadow: inset 0 0 0 2px var(--color-primary);
}

.base-select__value {
  flex: 1;
  min-width: 0;
  text-align: left;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.base-select__value--placeholder {
  color: var(--color-text-muted);
}

.base-select__chevron {
  flex-shrink: 0;
  color: var(--color-text-muted);
  transition: transform var(--duration-fast) var(--ease-default);
}

.base-select--open .base-select__chevron {
  transform: rotate(180deg);
}

@media (max-width: 768px) {
  .base-select:not(.base-select--sm):not(.base-select--embedded) .base-select__trigger {
    min-height: 44px;
  }
}
</style>

<!-- Option list may teleport to body; keep unscoped popover styles under a stable class prefix -->
<style>
.base-select__list {
  position: absolute;
  top: calc(100% + var(--space-1-5));
  z-index: calc(var(--z-popover, 600) + 10);
  min-width: 100%;
  max-height: 16rem;
  margin: 0;
  padding: var(--space-1);
  list-style: none;
  overflow-y: auto;
  overscroll-behavior: contain;
  background: var(--color-bg-surface-raised);
  border: 0;
  border-radius: var(--radius-lg);
  box-shadow: var(--shadow-popover);
  box-sizing: border-box;
  outline: none;
}

.base-select__list--teleported {
  position: fixed;
  min-width: 0;
}

.base-select__list--start {
  left: 0;
}

.base-select__list--end {
  right: 0;
}

.base-select__option {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  min-height: 34px;
  padding: var(--space-1-5) var(--space-2-5);
  border-radius: var(--radius-sm);
  color: var(--color-text-primary);
  font-size: var(--text-sm);
  white-space: nowrap;
  cursor: pointer;
  box-sizing: border-box;
}

.base-select__list--sm .base-select__option {
  min-height: 30px;
  padding: var(--space-1) var(--space-2);
  font-size: var(--text-xs);
}

.base-select__option--active {
  background: var(--color-bg-hover);
}

.base-select__option--selected {
  background: var(--color-primary-50);
  color: var(--color-primary);
  font-weight: var(--font-semibold);
}

.base-select__option--disabled {
  opacity: 0.45;
  cursor: not-allowed;
}

.base-select__option-label {
  flex: 1;
  min-width: 0;
  white-space: normal;
  overflow-wrap: break-word;
  word-break: normal;
}

.base-select__check {
  flex-shrink: 0;
}

.base-select-enter-active,
.base-select-leave-active {
  transition: opacity var(--duration-fast) var(--ease-default),
              transform var(--duration-fast) var(--ease-default);
}

.base-select-enter-from,
.base-select-leave-to {
  opacity: 0;
  transform: translateY(-4px);
}

.base-select__list--above.base-select-enter-from,
.base-select__list--above.base-select-leave-to {
  transform: translateY(4px);
}

@media (prefers-reduced-motion: reduce) {
  .base-select-enter-active,
  .base-select-leave-active {
    transition: none;
  }
}

@media (max-width: 768px), (pointer: coarse) {
  .base-select__option, .base-select__list--sm .base-select__option {
    min-height: 44px;
  }
}
</style>
