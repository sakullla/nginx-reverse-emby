<template>
  <div class="svc-switch">
    <BaseSwitch
      v-bind="$attrs"
      :model-value="modelValue"
      :label="label"
      :disabled="disabled"
      @update:model-value="$emit('update:modelValue', $event)"
    />
    <InfoTip
      v-if="description"
      class="svc-switch__tip"
      :content="description"
      :label="label ? t('serviceFields.common.aboutField', { field: label }) : ''"
      placement="bottom"
    />
  </div>
</template>

<script setup>
// BaseSwitch for the service form: one line (switch + label) with the
// explanation behind an InfoTip instead of a permanent description line.
import { BaseSwitch, InfoTip } from '../../base'
import { useI18n } from '../../../i18n'

defineOptions({ inheritAttrs: false })

defineProps({
  modelValue: { type: Boolean, default: false },
  label: { type: String, default: '' },
  description: { type: String, default: '' },
  disabled: { type: Boolean, default: false }
})

defineEmits(['update:modelValue'])

const { t } = useI18n()
</script>

<style scoped>
.svc-switch {
  display: flex;
  align-items: center;
  gap: var(--space-1);
  min-width: 0;
}

.svc-switch :deep(.base-switch) {
  align-items: center;
  min-width: 0;
}

.svc-switch__tip {
  flex-shrink: 0;
}

.svc-switch :deep(.svc-switch__tip .info-tip__trigger) {
  opacity: 0.32;
}

@media (pointer: coarse) {
  .svc-switch :deep(.svc-switch__tip .info-tip__trigger) {
    opacity: 0.56;
  }
}

.svc-switch:hover :deep(.svc-switch__tip .info-tip__trigger),
.svc-switch:focus-within :deep(.svc-switch__tip .info-tip__trigger) {
  opacity: 0.72;
}

.svc-switch :deep(.svc-switch__tip .info-tip__trigger:hover),
.svc-switch :deep(.svc-switch__tip .info-tip__trigger:focus-visible),
.svc-switch :deep(.svc-switch__tip .info-tip__trigger.info-tip__trigger--open) {
  opacity: 1;
}
</style>
