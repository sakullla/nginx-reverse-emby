<template>
  <BaseModal
    :model-value="modelValue"
    :title="t('serviceFields.editor.diff.modalTitle')"
    :subtitle="t('serviceFields.editor.diff.modalSubtitle')"
    size="lg"
    show-footer
    data-test="service-diff-modal"
    @update:model-value="$emit('update:modelValue', $event)"
  >
    <div class="svc-diff" data-testid="service-diff-content">
      <BaseCallout
        v-if="diff.isMetaOnly"
        tone="info"
        compact
        data-testid="diff-meta-only-notice"
      >
        {{ t('serviceFields.editor.diff.metaOnlyNotice') }}
      </BaseCallout>

      <BaseCallout
        v-else-if="diff.hasNodeMove"
        tone="warning"
        compact
        data-testid="diff-entry-change-notice"
      >
        {{ t('serviceFields.editor.diff.entryChangeNotice') }}
      </BaseCallout>

      <BaseCallout
        v-else-if="diff.hasEntryChange"
        tone="info"
        compact
        data-testid="diff-same-node-entry-notice"
      >
        {{ t('serviceFields.editor.diff.sameNodeEntryNotice') }}
      </BaseCallout>

      <div v-if="diff.hasNodeMove" class="svc-diff__cutover" data-testid="diff-cutover-picker">
        <BaseField
          :label="t('serviceFields.editor.cutover.title')"
          :description="t('serviceFields.editor.cutover.desc')"
        >
          <div class="svc-cutover-options">
            <label
              class="svc-cutover-card"
              :class="{ 'svc-cutover-card--active': cutoverMode === 'replace' }"
            >
              <input
                type="radio"
                name="cutover_mode"
                value="replace"
                :checked="cutoverMode === 'replace'"
                data-testid="cutover-replace-radio"
                @change="$emit('update:cutoverMode', 'replace')"
              >
              <span class="svc-cutover-card__body">
                <span class="svc-cutover-card__title">{{ t('serviceFields.editor.cutover.replace') }}</span>
                <span class="svc-cutover-card__desc">{{ t('serviceFields.editor.cutover.replaceDesc') }}</span>
              </span>
            </label>

            <label
              class="svc-cutover-card"
              :class="{ 'svc-cutover-card--active': cutoverMode === 'parallel' }"
            >
              <input
                type="radio"
                name="cutover_mode"
                value="parallel"
                :checked="cutoverMode === 'parallel'"
                data-testid="cutover-parallel-radio"
                @change="$emit('update:cutoverMode', 'parallel')"
              >
              <span class="svc-cutover-card__body">
                <span class="svc-cutover-card__title">{{ t('serviceFields.editor.cutover.parallel') }}</span>
                <span class="svc-cutover-card__desc">{{ t('serviceFields.editor.cutover.parallelDesc') }}</span>
              </span>
            </label>
          </div>
        </BaseField>
      </div>

      <div v-if="diff.changes.length" class="svc-diff__table-wrap">
        <table class="svc-diff__table" data-testid="service-diff-table">
          <thead>
            <tr>
              <th>{{ t('serviceFields.editor.diff.fieldCol') }}</th>
              <th>{{ t('serviceFields.editor.diff.beforeCol') }}</th>
              <th>{{ t('serviceFields.editor.diff.afterCol') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="item in diff.changes" :key="item.key" :data-diff-key="item.key">
              <td class="svc-diff__key">{{ item.key }}</td>
              <td class="svc-diff__before">{{ formatDiffValue(item.before, t('serviceFields.common.none')) }}</td>
              <td class="svc-diff__after">{{ formatDiffValue(item.after, t('serviceFields.common.none')) }}</td>
            </tr>
          </tbody>
        </table>
      </div>

      <p v-else class="svc-diff__empty">{{ t('serviceFields.editor.diff.empty') }}</p>
    </div>

    <template #footer>
      <BaseButton variant="secondary" :disabled="loading" @click="$emit('update:modelValue', false)">
        {{ t('common.cancel') }}
      </BaseButton>
      <BaseButton
        variant="primary"
        :loading="loading"
        :disabled="!diff.hasChanges"
        data-testid="confirm-diff-save"
        @click="$emit('confirm')"
      >
        {{ t('serviceFields.common.confirmSave') }}
      </BaseButton>
    </template>
  </BaseModal>
</template>

<script setup>
import { BaseButton, BaseCallout, BaseField, BaseModal } from '../../base'
import { formatDiffValue } from './serviceDiff'
import { useI18n } from '../../../i18n'

defineProps({
  modelValue: { type: Boolean, required: true },
  diff: {
    type: Object,
    default: () => ({ changes: [], hasChanges: false, hasEntryChange: false, hasNodeMove: false, isMetaOnly: false })
  },
  cutoverMode: { type: String, default: 'replace' },
  loading: { type: Boolean, default: false }
})

defineEmits(['update:modelValue', 'update:cutoverMode', 'confirm'])

const { t } = useI18n()
</script>

<style scoped>
.svc-diff {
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
  gap: var(--space-2);
  padding: var(--space-3);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-md);
  background: var(--color-bg-surface);
  cursor: pointer;
}

.svc-cutover-card--active {
  border-color: var(--color-primary);
  background: var(--color-primary-50);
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

.svc-diff__table-wrap {
  overflow-x: auto;
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-md);
}

.svc-diff__table {
  width: 100%;
  border-collapse: collapse;
  font-size: var(--text-xs);
}

.svc-diff__table th,
.svc-diff__table td {
  padding: var(--space-2) var(--space-3);
  border-bottom: 1px solid var(--color-border-subtle);
  text-align: left;
  vertical-align: top;
  word-break: break-word;
}

.svc-diff__table th {
  background: var(--color-bg-subtle);
  color: var(--color-text-secondary);
  font-weight: var(--font-semibold);
}

.svc-diff__key {
  font-family: var(--font-mono);
  color: var(--color-text-primary);
  white-space: nowrap;
}

.svc-diff__before {
  font-family: var(--font-mono);
  color: var(--color-text-tertiary);
}

.svc-diff__after {
  font-family: var(--font-mono);
  color: var(--color-primary);
}

.svc-diff__empty {
  margin: 0;
  color: var(--color-text-tertiary);
  font-size: var(--text-sm);
}

@media (max-width: 640px) {
  .svc-cutover-options {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
