<template>
  <section
    ref="rootRef"
    class="workbench-section"
    :class="{
      'workbench-section--open': isOpen,
      'workbench-section--configured': hasConfiguredBadge,
      'workbench-section--error': isError,
      'workbench-section--disabled': disabled,
    }"
    :data-section-id="sectionId || undefined"
    :data-test="dataTest || undefined"
  >
    <button
      :id="triggerId"
      type="button"
      class="workbench-section__trigger"
      :aria-expanded="isOpen ? 'true' : 'false'"
      :aria-controls="panelId"
      :disabled="disabled"
      @click="toggle"
    >
      <span v-if="$slots.icon" class="workbench-section__icon" aria-hidden="true">
        <slot name="icon" />
      </span>

      <span class="workbench-section__heading">
        <span class="workbench-section__title-row">
          <span class="workbench-section__title">{{ title }}</span>
          <span
            v-if="isError"
            class="workbench-section__error-dot"
            data-test="workbench-section-error-dot"
            aria-hidden="true"
          />
        </span>
        <span v-if="summary || $slots.summary" class="workbench-section__summary">
          <slot name="summary">{{ summary }}</slot>
        </span>
      </span>

      <span class="workbench-section__meta">
        <slot name="badges" />
        <BaseBadge
          v-if="hasConfiguredBadge"
          tone="primary"
          size="sm"
          class="workbench-section__configured-badge"
          data-test="workbench-section-configured"
        >
          {{ resolvedConfiguredText }}
        </BaseBadge>
        <BaseBadge
          v-if="isError"
          tone="danger"
          size="sm"
          class="workbench-section__error-badge"
          data-test="workbench-section-error"
        >
          {{ resolvedErrorText }}
        </BaseBadge>
        <span class="workbench-section__chevron" aria-hidden="true">
          <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
            <polyline points="6 9 12 15 18 9" />
          </svg>
        </span>
      </span>
    </button>

    <div
      v-if="keepMounted || isOpen"
      v-show="isOpen"
      :id="panelId"
      class="workbench-section__body"
      role="region"
      :aria-labelledby="triggerId"
      :aria-hidden="!isOpen ? 'true' : undefined"
      :hidden="!isOpen"
    >
      <div class="workbench-section__content">
        <slot />
      </div>
    </div>
  </section>
</template>

<script setup>
import { computed, ref, useId, watch } from 'vue'
import BaseBadge from './BaseBadge.vue'
import { useI18n } from '../../i18n'

const { t } = useI18n()

const props = defineProps({
  modelValue: { type: Boolean, default: undefined },
  defaultOpen: { type: Boolean, default: false },
  title: { type: String, required: true },
  summary: { type: String, default: '' },
  configured: { type: Boolean, default: false },
  configuredCount: { type: Number, default: 0 },
  configuredText: { type: String, default: '' },
  hasError: { type: Boolean, default: false },
  errorCount: { type: Number, default: 0 },
  errorText: { type: String, default: '' },
  sectionId: { type: String, default: '' },
  keepMounted: { type: Boolean, default: true },
  disabled: { type: Boolean, default: false },
  dataTest: { type: String, default: '' },
})

const emit = defineEmits(['update:modelValue', 'toggle'])

const rootRef = ref(null)
const internalOpen = ref(Boolean(props.defaultOpen))
const uid = useId()
const triggerId = `workbench-section-trigger-${uid}`
const panelId = `workbench-section-panel-${uid}`

watch(
  () => props.modelValue,
  (val) => {
    if (val !== undefined) {
      internalOpen.value = Boolean(val)
    }
  },
  { immediate: true },
)

const isOpen = computed(() => (
  props.modelValue !== undefined ? Boolean(props.modelValue) : internalOpen.value
))

const hasConfiguredBadge = computed(() => (
  Boolean(props.configuredText) || props.configuredCount > 0 || Boolean(props.configured)
))

const resolvedConfiguredText = computed(() => {
  if (props.configuredText) return props.configuredText
  if (props.configuredCount > 0) {
    return t('workbench.configuredCount', { count: props.configuredCount })
  }
  return t('workbench.configured')
})

const isError = computed(() => (
  Boolean(props.hasError) || props.errorCount > 0 || Boolean(props.errorText)
))

const resolvedErrorText = computed(() => {
  if (props.errorText) return props.errorText
  if (props.errorCount > 0) {
    return t('workbench.errorCount', { count: props.errorCount })
  }
  return t('workbench.hasErrors')
})

function setOpen(nextOpen) {
  if (props.disabled) return
  const normalized = Boolean(nextOpen)
  if (normalized === isOpen.value) return
  internalOpen.value = normalized
  emit('update:modelValue', normalized)
  emit('toggle', normalized)
}

function toggle() {
  setOpen(!isOpen.value)
}

function expand() {
  setOpen(true)
}

function collapse() {
  setOpen(false)
}

function scrollIntoView(options = { behavior: 'smooth', block: 'nearest' }) {
  const el = rootRef.value
  if (el && typeof el.scrollIntoView === 'function') {
    el.scrollIntoView(options)
  }
}

defineExpose({
  expand,
  collapse,
  toggle,
  scrollIntoView,
  isOpen,
  rootRef,
})
</script>

<style scoped>
.workbench-section {
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-xl);
  background: var(--color-bg-surface);
  overflow: hidden;
  transition:
    border-color var(--duration-fast) var(--ease-default),
    box-shadow var(--duration-fast) var(--ease-default);
}

.workbench-section--open {
  border-color: var(--color-border-strong);
  box-shadow: var(--shadow-xs);
}

.workbench-section--configured:not(.workbench-section--error) {
  border-color: color-mix(in srgb, var(--color-primary) 26%, var(--color-border-default));
}

.workbench-section--error {
  border-color: color-mix(in srgb, var(--color-danger) 50%, var(--color-border-default));
}

.workbench-section--disabled {
  opacity: 0.65;
}

.workbench-section__trigger {
  width: 100%;
  display: flex;
  align-items: center;
  gap: var(--space-3);
  padding: var(--space-3-5, 0.875rem) var(--space-4);
  border: none;
  background: transparent;
  color: inherit;
  font: inherit;
  text-align: left;
  cursor: pointer;
  box-sizing: border-box;
  transition: background-color var(--duration-fast) var(--ease-default);
}

.workbench-section__trigger:hover:not(:disabled) {
  background: var(--color-bg-hover);
}

.workbench-section__trigger:focus-visible {
  outline: none;
  box-shadow: inset 0 0 0 2px var(--color-primary);
}

.workbench-section__trigger:disabled {
  cursor: not-allowed;
}

.workbench-section__icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 2rem;
  height: 2rem;
  border-radius: var(--radius-md);
  background: var(--color-bg-subtle);
  border: 1px solid var(--color-border-subtle);
  color: var(--color-text-secondary);
  flex-shrink: 0;
}

.workbench-section--configured:not(.workbench-section--error) .workbench-section__icon {
  background: var(--color-primary-50);
  border-color: color-mix(in srgb, var(--color-primary) 20%, transparent);
  color: var(--color-primary);
}

.workbench-section--error .workbench-section__icon {
  background: var(--color-danger-50);
  border-color: color-mix(in srgb, var(--color-danger) 24%, transparent);
  color: var(--color-danger);
}

.workbench-section__heading {
  display: flex;
  flex-direction: column;
  gap: 0.15rem;
  min-width: 0;
  flex: 1 1 auto;
}

.workbench-section__title-row {
  display: inline-flex;
  align-items: center;
  gap: var(--space-2);
  min-width: 0;
}

.workbench-section__title {
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
  line-height: 1.35;
}

.workbench-section__error-dot {
  display: inline-block;
  width: 7px;
  height: 7px;
  border-radius: 50%;
  background: var(--color-danger);
  box-shadow: 0 0 0 3px var(--color-danger-subtle);
  flex-shrink: 0;
}

.workbench-section__summary {
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
  line-height: 1.4;
  word-break: break-word;
}

.workbench-section__meta {
  display: inline-flex;
  align-items: center;
  justify-content: flex-end;
  gap: var(--space-2);
  flex-shrink: 0;
  flex-wrap: wrap;
}

.workbench-section__chevron {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 1.5rem;
  height: 1.5rem;
  color: var(--color-text-muted);
  transition: transform var(--duration-fast) var(--ease-default), color var(--duration-fast) var(--ease-default);
}

.workbench-section--open .workbench-section__chevron {
  transform: rotate(180deg);
  color: var(--color-text-primary);
}

.workbench-section__body {
  border-top: 1px solid var(--color-border-subtle);
  background: var(--color-bg-subtle);
}

.workbench-section__content {
  padding: var(--space-4);
  display: flex;
  flex-direction: column;
  gap: var(--space-3-5, 0.875rem);
}

@media (max-width: 640px) {
  .workbench-section__trigger {
    flex-wrap: wrap;
    align-items: flex-start;
    padding: var(--space-3) var(--space-3-5, 0.875rem);
  }

  .workbench-section__meta {
    width: 100%;
    justify-content: space-between;
    padding-top: var(--space-1);
  }

  .workbench-section__content {
    padding: var(--space-3-5, 0.875rem);
  }
}

@media (prefers-reduced-motion: reduce) {
  .workbench-section,
  .workbench-section__trigger,
  .workbench-section__chevron {
    transition: none;
  }
}
</style>
