<template>
  <BaseField
    :id="id"
    :label="label"
    :error="error"
    :required="required"
    :optional="optional"
    :inline="inline"
    :learn-more-href="description ? '' : learnMoreHref"
  >
    <template v-if="description || $slots['label-extra']" #label-extra>
      <InfoTip
        v-if="description"
        :content="description"
        :label="label ? t('serviceFields.common.aboutField', { field: label }) : ''"
        :learn-more-href="learnMoreHref"
        placement="bottom"
      />
      <slot name="label-extra" />
    </template>
    <template #default="scope">
      <slot v-bind="scope" />
    </template>
  </BaseField>
</template>

<script setup>
// BaseField for the service form: the explanation moves behind an InfoTip
// next to the label instead of a permanent line under the control.
import { BaseField, InfoTip } from '../../base'
import { useI18n } from '../../../i18n'

defineProps({
  label: { type: String, default: '' },
  description: { type: String, default: '' },
  error: { type: String, default: '' },
  required: { type: Boolean, default: false },
  optional: { type: Boolean, default: false },
  learnMoreHref: { type: String, default: '' },
  inline: { type: Boolean, default: false },
  id: { type: String, default: '' }
})

const { t } = useI18n()
</script>
