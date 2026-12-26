<script setup>
import BaseButton from '../base/BaseButton.vue'
import { useI18n } from '../../i18n'

const { t } = useI18n()
defineProps({
  source: { type: Object, required: true },
  refreshing: { type: Boolean, default: false },
  disabled: { type: Boolean, default: false },
  inModal: { type: Boolean, default: false }
})
defineEmits(['close', 'edit', 'delete', 'refresh'])
</script>

<template>
  <div class="source-actions">
    <BaseButton
      v-if="source.kind !== 'official'"
      class="source-actions__delete"
      :aria-label="t('plugins.repositories.deleteSource')"
      variant="ghost"
      size="sm"
      :disabled="refreshing || disabled"
      @click="$emit('delete')"
    >
      <span class="i-ph-trash" aria-hidden="true"></span>
      <span class="source-actions__delete-label">{{ t('plugins.repositories.deleteSource') }}</span>
    </BaseButton>
    <BaseButton variant="ghost" size="sm" @click="$emit('close')">
      {{ inModal ? t('plugins.common.back') : t('plugins.common.close') }}
    </BaseButton>
    <BaseButton v-if="source.kind !== 'official'" variant="secondary" size="sm" :disabled="refreshing || disabled" @click="$emit('edit')">
      {{ t('plugins.common.edit') }}
    </BaseButton>
    <BaseButton variant="primary" size="sm" :loading="refreshing" :disabled="refreshing || disabled" @click="$emit('refresh')">
      {{ refreshing ? t('plugins.common.refreshing') : t('plugins.repositories.refreshNow') }}
    </BaseButton>
  </div>
</template>

<style scoped>
.source-actions {
  width: 100%;
  display: flex;
  align-items: center;
  justify-content: flex-end;
  flex-wrap: wrap;
  gap: var(--space-2);
}

.source-actions .source-actions__delete { margin-inline-end: auto; color: var(--color-danger); }

.source-actions__delete .i-ph-trash { display: none; }

@media (max-width: 420px) {
  .source-actions:lang(en) .source-actions__delete-label { display: none; }
  .source-actions:lang(en) .i-ph-trash { display: inline-block; font-size: 1.125rem; }
}

@media (max-width: 365px) {
  .source-actions__delete-label { display: none; }
  .source-actions__delete .i-ph-trash { display: inline-block; font-size: 1.125rem; }
}

@media (max-width: 480px) {
  .source-actions { gap: var(--space-1); }
  .source-actions .btn { padding-inline: var(--space-2); }
}
</style>
