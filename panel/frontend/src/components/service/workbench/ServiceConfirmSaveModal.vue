<template>
  <BaseModal
    :model-value="modelValue"
    :title="modalTitle"
    :subtitle="t('serviceFields.editor.confirm.subtitle')"
    size="md"
    show-footer
    data-test="service-confirm-save-modal"
    @update:model-value="$emit('update:modelValue', $event)"
  >
    <div class="svc-confirm" data-testid="service-confirm-save-content">
      <BaseCallout
        v-if="diff.hasNodeMove"
        tone="warning"
        compact
        data-testid="confirm-entry-move-notice"
      >
        {{ t('serviceFields.editor.diff.entryChangeNotice') }}
      </BaseCallout>

      <BaseCallout
        v-else
        tone="info"
        compact
        data-testid="confirm-entry-change-notice"
      >
        {{ t('serviceFields.editor.diff.sameNodeEntryNotice') }}
      </BaseCallout>

      <div v-if="diff.hasNodeMove" class="svc-confirm__cutover" data-testid="confirm-cutover-picker">
        <BaseField
          :label="t('serviceFields.editor.cutover.title')"
          :description="t('serviceFields.editor.cutover.desc')"
        >
          <div
            class="svc-cutover-options"
            role="radiogroup"
            :aria-label="t('serviceFields.editor.cutover.title')"
          >
            <button
              type="button"
              role="radio"
              class="svc-cutover-card"
              :class="{ 'svc-cutover-card--active': cutoverMode === 'replace' }"
              :aria-checked="cutoverMode === 'replace' ? 'true' : 'false'"
              data-testid="cutover-replace-radio"
              @click="$emit('update:cutoverMode', 'replace')"
            >
              <span class="svc-cutover-card__dot" aria-hidden="true" />
              <span class="svc-cutover-card__body">
                <span class="svc-cutover-card__title">{{ t('serviceFields.editor.cutover.replace') }}</span>
                <span class="svc-cutover-card__desc">{{ t('serviceFields.editor.cutover.replaceDesc') }}</span>
              </span>
            </button>

            <button
              type="button"
              role="radio"
              class="svc-cutover-card"
              :class="{ 'svc-cutover-card--active': cutoverMode === 'parallel' }"
              :aria-checked="cutoverMode === 'parallel' ? 'true' : 'false'"
              data-testid="cutover-parallel-radio"
              @click="$emit('update:cutoverMode', 'parallel')"
            >
              <span class="svc-cutover-card__dot" aria-hidden="true" />
              <span class="svc-cutover-card__body">
                <span class="svc-cutover-card__title">{{ t('serviceFields.editor.cutover.parallel') }}</span>
                <span class="svc-cutover-card__desc">{{ t('serviceFields.editor.cutover.parallelDesc') }}</span>
              </span>
            </button>
          </div>
        </BaseField>
      </div>

      <ul v-if="humanChanges.length" class="svc-confirm__list" data-testid="confirm-human-changes">
        <li
          v-for="item in humanChanges"
          :key="item.key"
          class="svc-confirm__row"
          :class="{ 'svc-confirm__row--high-risk': item.highRisk }"
          :data-change-key="item.key"
        >
          <span class="svc-confirm__label">{{ item.label }}</span>
          <div class="svc-confirm__values">
            <span class="svc-confirm__before">{{ item.beforeText }}</span>
            <span class="svc-confirm__arrow i-ph-arrow-right" aria-hidden="true" />
            <span class="svc-confirm__after">{{ item.afterText }}</span>
          </div>
        </li>
      </ul>
    </div>

    <template #footer>
      <BaseButton variant="secondary" :disabled="loading" @click="$emit('update:modelValue', false)">
        {{ t('common.cancel') }}
      </BaseButton>
      <BaseButton
        variant="primary"
        :loading="loading"
        :disabled="!diff.hasChanges"
        data-testid="confirm-save-btn"
        @click="$emit('confirm')"
      >
        {{ t('serviceFields.common.confirmSave') }}
      </BaseButton>
    </template>
  </BaseModal>
</template>

<script setup>
import { computed } from 'vue'
import { BaseButton, BaseCallout, BaseField, BaseModal } from '../../base'
import { buildHumanReadableChanges } from '../editor/serviceDiff'
import { useI18n } from '../../../i18n'

const props = defineProps({
  modelValue: { type: Boolean, required: true },
  diff: {
    type: Object,
    default: () => ({ changes: [], hasChanges: false, hasEntryChange: false, hasNodeMove: false, requiresConfirm: false, isMetaOnly: false })
  },
  agents: { type: Array, default: () => [] },
  egressProfiles: { type: Array, default: () => [] },
  cutoverMode: { type: String, default: 'replace' },
  loading: { type: Boolean, default: false }
})

defineEmits(['update:modelValue', 'update:cutoverMode', 'confirm'])

const { t } = useI18n()

const modalTitle = computed(() => (
  props.diff?.hasNodeMove
    ? t('serviceFields.editor.confirm.nodeMoveTitle')
    : t('serviceFields.editor.confirm.title')
))

const humanChanges = computed(() => (
  buildHumanReadableChanges(props.diff, {
    t,
    agents: props.agents,
    egressProfiles: props.egressProfiles
  })
))
</script>

<style scoped>
.svc-confirm {
  display: grid;
  gap: var(--space-4);
  min-width: 0;
}

.svc-cutover-options {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: var(--space-2-5);
}

.svc-cutover-card {
  display: flex;
  align-items: flex-start;
  gap: var(--space-2-5);
  padding: var(--space-3);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-md);
  background: var(--color-bg-surface);
  color: inherit;
  font: inherit;
  text-align: left;
  cursor: pointer;
  transition: border-color var(--duration-fast) var(--ease-default), background var(--duration-fast) var(--ease-default);
}

.svc-cutover-card:hover {
  border-color: var(--color-primary-300);
}

.svc-cutover-card--active {
  border-color: var(--color-primary);
  background: var(--color-primary-50);
}

.svc-cutover-card:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.svc-cutover-card__dot {
  flex-shrink: 0;
  width: 1rem;
  height: 1rem;
  margin-top: 2px;
  border: 2px solid var(--color-border-strong);
  border-radius: var(--radius-full);
  background: var(--color-bg-surface);
  box-sizing: border-box;
}

.svc-cutover-card--active .svc-cutover-card__dot {
  border-color: var(--color-primary);
  border-width: 5px;
}

.svc-cutover-card__body {
  display: grid;
  gap: 2px;
  min-width: 0;
}

.svc-cutover-card__title {
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
}

.svc-cutover-card__desc {
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
  line-height: 1.45;
}

.svc-confirm__list {
  display: grid;
  gap: var(--space-2);
  margin: 0;
  padding: 0;
  list-style: none;
}

.svc-confirm__row {
  display: grid;
  gap: var(--space-1);
  padding: var(--space-2-5) var(--space-3);
  border-radius: var(--radius-md);
  background: var(--color-bg-subtle);
  min-width: 0;
}

.svc-confirm__row--high-risk {
  background: color-mix(in srgb, var(--color-warning-50) 65%, var(--color-bg-subtle));
}

.svc-confirm__label {
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
  color: var(--color-text-secondary);
}

.svc-confirm__values {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-1-5);
  font-size: var(--text-xs);
  line-height: 1.45;
  word-break: break-word;
}

.svc-confirm__before {
  color: var(--color-text-tertiary);
  text-decoration: line-through;
}

.svc-confirm__arrow {
  flex-shrink: 0;
  width: 0.85rem;
  height: 0.85rem;
  color: var(--color-text-muted);
}

.svc-confirm__after {
  color: var(--color-text-primary);
  font-weight: var(--font-medium);
}

@media (max-width: 640px) {
  .svc-cutover-options {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
