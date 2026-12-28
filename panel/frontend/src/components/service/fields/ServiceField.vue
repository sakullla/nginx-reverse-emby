<template>
  <BaseField
    :id="id"
    :label="label"
    :hint="description"
    :error="error"
    :required="required"
    :optional="optional"
    :inline="inline"
    :learn-more-href="description ? learnMoreHref : ''"
  >
    <template #default="scope">
      <slot v-bind="scope" />
    </template>
  </BaseField>
</template>

<script setup>
// BaseField for the service form: the explanation shows under the control
// while the field has focus or an error. Bind the `describedBy` slot prop to
// the control so screen readers always get it.
import { BaseField } from '../../base'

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
</script>
