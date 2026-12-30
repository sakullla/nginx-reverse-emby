<template>
  <BaseField
    :label="label"
    :required="required"
    :error="error"
    :description="clearing ? t('settings.alerts.secretWillBeClearedHint') : ''"
  >
    <template v-if="stored && clearable" #label-extra>
      <button
        type="button"
        class="secret-action"
        :data-secret-field="field"
        data-testid="alert-clear-secret-btn"
        :aria-label="actionLabel + ' ' + label"
        @click="$emit('toggle-clear', field)"
      >
        {{ actionLabel }}
      </button>
    </template>
    <template #default="{ id, invalid, describedBy }">
      <SensitiveInput
        :id="id"
        :model-value="modelValue"
        :field="label"
        :invalid="invalid"
        :aria-describedby="describedBy"
        :required="required"
        :placeholder="stored && !clearing ? t('settings.alerts.secretKeep') : placeholder"
        :data-testid="testId"
        @update:model-value="$emit('update:modelValue', $event)"
      />
    </template>
  </BaseField>
</template>

<script setup>
import { computed } from 'vue'
import { useI18n } from '../../i18n'
import { BaseField } from '../base'
import SensitiveInput from '../common/SensitiveInput.vue'

const props = defineProps({
  field: { type: String, required: true },
  label: { type: String, required: true },
  modelValue: { type: String, default: '' },
  testId: { type: String, default: '' },
  placeholder: { type: String, default: '' },
  error: { type: String, default: '' },
  stored: Boolean,
  clearing: Boolean,
  clearable: Boolean,
  required: Boolean
})
defineEmits(['update:modelValue', 'toggle-clear'])
const { t } = useI18n()
const actionLabel = computed(() => t(props.clearing
  ? 'settings.alerts.secretUndoClearBtn'
  : 'settings.alerts.secretClearBtn'))
</script>

<style scoped>
.secret-action {
  margin: -4px 0 -4px auto;
  padding: 4px;
  border: 0;
  background: transparent;
  color: var(--color-primary);
  font-size: var(--text-xs);
  cursor: pointer;
}

.secret-action:hover { text-decoration: underline; }
</style>
