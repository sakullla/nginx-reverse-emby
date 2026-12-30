<template>
  <div
    class="bulk-action-bar"
    :class="{ 'bulk-action-bar--busy': busy }"
    role="toolbar"
    :aria-label="t('common.bulkActions')"
    @keydown.esc="!busy && $emit('cancel')"
  >
    <div class="bulk-action-bar__summary">
      <div class="bulk-action-bar__meta" aria-live="polite">
        <span class="bulk-action-bar__count">{{ t('common.selectedCount', { count }) }}</span>
        <span v-if="busy && progressText" class="bulk-action-bar__progress">{{ progressText }}</span>
      </div>
      <BaseButton
        v-if="showSelectAll"
        variant="ghost"
        size="sm"
        class="bulk-action-bar__select-all"
        :disabled="busy"
        :aria-pressed="selectAllAriaPressed"
        data-bulk-action="select-all"
        @click="$emit('toggle-all')"
      >{{ allSelected ? t('common.deselectAll') : t('common.selectAllPage') }}</BaseButton>
      <slot name="hint" />
    </div>
    <div class="bulk-action-bar__actions">
      <template v-if="hasDeclarativeActions">
        <BaseButton
          v-for="item in actions"
          :key="item.id"
          :variant="item.variant || 'secondary'"
          size="sm"
          :disabled="actionsDisabled || Boolean(item.disabled)"
          :data-bulk-action="item.id"
          @click="$emit('action', item.id)"
        >{{ locale === 'en-US' ? translateZhText(item.label) : item.label }}</BaseButton>
      </template>
      <template v-else>
        <BaseButton
          v-if="showEnable"
          variant="secondary"
          size="sm"
          :disabled="actionsDisabled"
          data-bulk-action="enable"
          @click="$emit('enable')"
        >{{ t('common.enable') }}</BaseButton>
        <BaseButton
          v-if="showDisable"
          variant="secondary"
          size="sm"
          :disabled="actionsDisabled"
          data-bulk-action="disable"
          @click="$emit('disable')"
        >{{ t('common.disable') }}</BaseButton>
        <BaseButton
          v-if="showDelete"
          variant="danger-soft"
          size="sm"
          :disabled="actionsDisabled"
          data-bulk-action="delete"
          @click="$emit('delete')"
        >{{ t('common.delete') }}</BaseButton>
      </template>
      <BaseButton
        variant="ghost"
        size="sm"
        :disabled="busy"
        data-bulk-action="cancel"
        @click="$emit('cancel')"
      >{{ t('common.cancel') }}</BaseButton>
    </div>
  </div>
</template>

<script setup>
import { computed } from 'vue'
import BaseButton from '../base/BaseButton.vue'
import { useI18n } from '../../i18n'
import { translateZhText } from '../../i18n/domTranslator'

const { locale, t } = useI18n()

const props = defineProps({
  count: { type: Number, default: 0 },
  busy: { type: Boolean, default: false },
  /** Optional progress while busy: { done, total } */
  progress: { type: Object, default: null },
  allSelected: { type: Boolean, default: false },
  indeterminate: { type: Boolean, default: false },
  showSelectAll: { type: Boolean, default: false },
  showEnable: { type: Boolean, default: true },
  showDisable: { type: Boolean, default: true },
  showDelete: { type: Boolean, default: true },
  /** Optional declarative actions: [{ id, label, variant?, disabled? }] */
  actions: { type: Array, default: null }
})

defineEmits(['enable', 'disable', 'delete', 'cancel', 'toggle-all', 'action'])

const hasDeclarativeActions = computed(() => Array.isArray(props.actions))
const actionsDisabled = computed(() => props.busy || props.count === 0)

const selectAllAriaPressed = computed(() => {
  if (props.allSelected) return 'true'
  if (props.indeterminate) return 'mixed'
  return 'false'
})

const progressText = computed(() => {
  const total = props.progress?.total ?? 0
  if (!total) return t('common.processing')
  return t('common.processingProgress', { done: props.progress?.done ?? 0, total })
})
</script>

<style scoped>
.bulk-action-bar {
  position: sticky;
  bottom: var(--space-4);
  z-index: var(--z-sticky, 200);
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2) var(--space-3);
  margin: var(--space-4) 0 var(--space-2);
  padding: var(--space-2-5) var(--space-3) var(--space-2-5) var(--space-3-5);
  border-radius: var(--radius-2xl);
  border: 1px solid color-mix(in srgb, var(--color-primary) 24%, var(--color-glass-border));
  background: var(--color-glass-bg);
  backdrop-filter: blur(var(--chrome-blur, 14px));
  -webkit-backdrop-filter: blur(var(--chrome-blur, 14px));
  box-shadow: var(--surface-highlight), var(--shadow-xl);
}

.bulk-action-bar__summary {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  min-width: 0;
}

.bulk-action-bar__meta {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  min-width: 0;
}

.bulk-action-bar__count {
  display: inline-flex;
  align-items: center;
  min-height: 1.625rem;
  padding: 0 var(--space-2-5);
  border-radius: var(--radius-full);
  border: 1px solid var(--color-primary-200);
  background: var(--color-primary-subtle);
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
  color: var(--color-primary);
  font-variant-numeric: tabular-nums;
  white-space: nowrap;
}

.bulk-action-bar__progress {
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
  font-variant-numeric: tabular-nums;
}

.bulk-action-bar__select-all {
  flex-shrink: 0;
  white-space: nowrap;
}

.bulk-action-bar__actions {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-1-5);
}

@media (max-width: 1023px) {
  /* Fixed directly above BottomNav, clear of the device safe area. */
  .bulk-action-bar {
    position: fixed;
    left: var(--space-3);
    right: var(--space-3);
    bottom: calc(var(--bottom-nav-height) + env(safe-area-inset-bottom, 0px) + var(--space-2));
    z-index: calc(var(--z-sticky, 200) + 10);
    margin: 0;
  }
}

@media (max-width: 640px) {
  .bulk-action-bar {
    padding: var(--space-2) var(--space-2-5);
    gap: var(--space-1-5) var(--space-2);
    border-radius: var(--radius-lg);
  }

  .bulk-action-bar__summary {
    width: 100%;
    justify-content: space-between;
  }

  .bulk-action-bar__actions {
    width: 100%;
    justify-content: flex-end;
    gap: var(--space-1);
  }
}
</style>
