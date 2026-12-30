<template>
  <div ref="root" class="drawer-nav" role="group" :aria-label="label" :data-testid="testPrefix + '-nav'">
    <button
      type="button"
      class="drawer-nav__btn"
      :disabled="!canPrev"
      :aria-label="t('ui.detailPrev')"
      :title="t('ui.detailPrevShortcut')"
      :data-testid="testPrefix + '-prev'"
      @click="emit('prev')"
    >
      <span class="i-ph-caret-up" aria-hidden="true" />
    </button>
    <span
      class="drawer-nav__pos"
      aria-live="polite"
      :aria-label="t('ui.detailPosition', { current: index + 1, total })"
      :data-testid="testPrefix + '-position'"
    >{{ index + 1 }} / {{ total }}</span>
    <button
      type="button"
      class="drawer-nav__btn"
      :disabled="!canNext"
      :aria-label="t('ui.detailNext')"
      :title="t('ui.detailNextShortcut')"
      :data-testid="testPrefix + '-next'"
      @click="emit('next')"
    >
      <span class="i-ph-caret-down" aria-hidden="true" />
    </button>
  </div>
</template>

<script setup>
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { useI18n } from '../../i18n'

const props = defineProps({
  index: { type: Number, required: true },
  total: { type: Number, required: true },
  label: { type: String, required: true },
  testPrefix: { type: String, required: true },
  disabled: Boolean
})

const emit = defineEmits(['prev', 'next'])
const { t } = useI18n()
const root = ref(null)
const canPrev = computed(() => !props.disabled && props.index > 0)
const canNext = computed(() => !props.disabled && props.index < props.total - 1)

function isEditableTarget(el) {
  if (!el || typeof el !== 'object') return false
  if (el.isContentEditable) return true
  const tag = String(el.tagName || '').toUpperCase()
  return tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT'
}

function handleNavKeydown(event) {
  if (props.disabled) return
  if (event.defaultPrevented || event.metaKey || event.ctrlKey || event.altKey || event.shiftKey || event.isComposing) return
  if (isEditableTarget(event.target) || isEditableTarget(document.activeElement)) return
  const modals = document.querySelectorAll('[aria-modal="true"]')
  const topModal = modals[modals.length - 1]
  const ownModal = root.value?.closest('[aria-modal="true"]')
  if (topModal && ownModal && topModal !== ownModal) return

  const key = event.key
  if (key === 'ArrowUp' || key === 'k' || key === 'K') {
    event.preventDefault()
    if (canPrev.value) emit('prev')
  } else if (key === 'ArrowDown' || key === 'j' || key === 'J') {
    event.preventDefault()
    if (canNext.value) emit('next')
  }
}

onMounted(() => {
  if (typeof window !== 'undefined') window.addEventListener('keydown', handleNavKeydown)
})

onBeforeUnmount(() => {
  if (typeof window !== 'undefined') window.removeEventListener('keydown', handleNavKeydown)
})
</script>

<style scoped>
.drawer-nav {
  display: inline-flex;
  align-items: center;
  gap: 2px;
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  font-variant-numeric: tabular-nums;
  white-space: nowrap;
}

.drawer-nav__pos {
  min-width: 2.5rem;
  text-align: center;
  color: var(--color-text-tertiary);
}

.drawer-nav__btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 1.75rem;
  height: 1.75rem;
  padding: 0;
  border: 0;
  border-radius: var(--radius-md);
  background: transparent;
  color: var(--color-text-secondary);
  cursor: pointer;
  transition: background-color var(--duration-fast) var(--ease-default), color var(--duration-fast) var(--ease-default);
}

.drawer-nav__btn:hover:not(:disabled) {
  background: var(--color-bg-hover);
  color: var(--color-text-primary);
}

.drawer-nav__btn:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
  color: var(--color-primary);
}

.drawer-nav__btn:disabled {
  opacity: 0.35;
  cursor: not-allowed;
}

@media (pointer: coarse) {
  .drawer-nav__btn { width: 2.125rem; height: 2.125rem; }
}
@media (max-width: 365px) {
  .drawer-nav__pos { min-width: auto; }
}
</style>
