<template>
  <div class="cert-problem" data-testid="cert-problem">
    <span v-if="row.reason" class="cert-problem__reason" :title="row.reason">{{ row.reason }}</span>
    <span v-else-if="row.needsReplacement" class="cert-problem__replacement">{{ t('infra.certs.replacementHint') }}</span>
    <span v-if="row.retry" class="cert-problem__retry">{{ row.retry }}</span>
    <span class="cert-problem__actions">
      <button
        v-if="row.canRetry && !readonly"
        type="button"
        class="cert-problem__action"
        :aria-label="`${t('infra.common.retry')} · ${row.cert.domain || row.cert.id}`"
        data-testid="cert-retry"
        @click.stop="$emit('retry')"
      >{{ t('infra.common.retry') }}</button>
      <button
        v-if="row.needsReplacement && !readonly"
        type="button"
        class="cert-problem__action"
        :aria-label="`${t('infra.certs.actionReplace')} · ${row.cert.domain || row.cert.id}`"
        data-testid="cert-replace"
        @click.stop="$emit('replace')"
      >{{ t('infra.certs.actionReplace') }}</button>
      <button
        v-if="row.checkValidation && !readonly"
        type="button"
        class="cert-problem__action"
        data-testid="cert-check-validation"
        @click.stop="$emit('replace')"
      >{{ t('infra.impact.config') }}</button>
      <CopyButton
        v-if="row.reason"
        class="cert-problem__copy"
        :value="row.reason"
        :label="t('infra.certs.copyErrorLabel')"
        data-testid="cert-copy-error"
      />
    </span>
  </div>
</template>

<script setup>
import CopyButton from '../common/CopyButton.vue'
import { useI18n } from '../../i18n'

// What is wrong with a certificate, with the next step beside it: retry the
// issuance, or replace an uploaded certificate.
defineProps({
  row: { type: Object, required: true },
  // Bulk selection: the reason stays, the row action does not.
  readonly: { type: Boolean, default: false }
})
defineEmits(['retry', 'replace'])
const { t } = useI18n()
</script>

<style scoped>
.cert-problem {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0 var(--space-2);
  min-width: 0;
  font-size: var(--text-xs);
  line-height: 1.5;
}

.cert-problem__reason {
  min-width: 0;
  max-width: 100%;
  color: var(--color-danger-text);
  white-space: pre-wrap;
  overflow-wrap: break-word;
  word-break: normal;
}

.cert-problem__replacement { min-width: 0; max-width: 100%; color: var(--color-text-secondary); }
.cert-problem__retry { min-width: 0; max-width: 100%; color: var(--color-text-tertiary); }

.cert-problem__actions {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1);
}

.cert-problem__action {
  min-height: 1.5rem;
  padding: 0;
  border: 0;
  background: none;
  color: var(--color-primary);
  font: inherit;
  font-weight: var(--font-medium);
  cursor: pointer;
}

.cert-problem__action:hover { text-decoration: underline; text-underline-offset: 3px; }
.cert-problem__action:focus-visible { outline: none; border-radius: var(--radius-xs); box-shadow: var(--shadow-focus); }

@media (pointer: coarse) {
  .cert-problem__action { min-height: 2.25rem; padding-inline: var(--space-1); margin-inline: calc(var(--space-1) * -1); }
}
</style>
