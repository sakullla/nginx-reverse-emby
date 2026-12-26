<template>
  <BaseTagsInput
    :model-value="modelValue"
    :aria-label="t('serviceFields.policyLogging.tagsLabel')"
    data-testid="service-tags-input"
    @update:model-value="emit('update:modelValue', $event)"
  />
</template>

<script setup>
import BaseTagsInput from '../../base/BaseTagsInput.vue'
import { useI18n } from '../../../i18n'

defineProps({ modelValue: { type: String, default: '' } })
const emit = defineEmits(['update:modelValue'])
const { t } = useI18n()
</script>
