<template>
  <SectionCard class="svc-editor" data-testid="service-settings-editor">
    <ServiceWorkbenchForm
      ref="formRef"
      mode="edit"
      :service="service"
      :agents="agents"
      :egress-profiles="egressProfiles"
      :errors="errors"
      :loading="loading"
      :submit-error="submitError"
      @save="$emit('save', $event)"
      @reset="$emit('reset')"
    />
  </SectionCard>
</template>

<script setup>
import { computed, ref } from 'vue'
import { SectionCard } from '../../base'
import ServiceWorkbenchForm from '../workbench/ServiceWorkbenchForm.vue'

defineProps({
  /** Kept for compatibility with ServiceDetailPage (?tab=settings) and tests. */
  mode: {
    type: String,
    default: 'edit'
  },
  service: { type: Object, default: null },
  // Optional known nodes; without them the form looks nodes up itself.
  agents: { type: Array, default: null },
  egressProfiles: { type: Array, default: () => [] },
  errors: { type: Object, default: () => ({}) },
  loading: { type: Boolean, default: false },
  submitError: { type: String, default: '' }
})

defineEmits(['save', 'reset'])

const formRef = ref(null)

defineExpose({
  draft: computed(() => formRef.value?.draft),
  diff: computed(() => formRef.value?.diff),
  customizations: computed(() => formRef.value?.customizations),
  hasLocalValidationErrors: computed(() => formRef.value?.hasLocalValidationErrors),
  getInput: () => formRef.value?.getInput?.(),
  submit: () => formRef.value?.submit?.(),
  confirm: () => formRef.value?.confirm?.(),
  acceptSaved: (view) => formRef.value?.acceptSaved?.(view),
  openConflictReview: () => formRef.value?.openConflictReview?.(),
  resetDraft: () => formRef.value?.resetDraft?.(),
  jumpToField: (field) => formRef.value?.jumpToField?.(field)
})
</script>
