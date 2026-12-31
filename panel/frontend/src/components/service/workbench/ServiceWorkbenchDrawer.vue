<template>
  <BaseDrawer
    :model-value="modelValue"
    :title="drawerTitle"
    :subtitle="drawerSubtitle"
    :size="mode === 'create' ? 'lg' : 'xl'"
    flush
    mobile-full
    :before-close="handleBeforeClose"
    :prevent-close="saving"
    data-test="service-workbench-drawer"
    data-testid="service-workbench-drawer"
    @update:model-value="handleModelUpdate"
  >
    <ServiceWorkbenchForm
      v-if="modelValue"
      ref="formRef"
      :key="sessionKey"
      :mode="mode"
      :service="service"
      :initial-kind="initialKind"
      :initial-template="initialTemplate"
      :initial-entry-agent-id="resolvedInitialEntryAgentId"
      :agents="agents"
      :egress-profiles="resolvedEgressProfiles"
      :errors="serverErrors"
      :loading="saving"
      :submit-error="submitError"
      :uncertain="uncertain"
      in-drawer
      @draft-change="handleDraftChange"
      @submit="publish"
      @save="handleEditSave"
      @reset="clearErrors"
      @cancel="requestCloseDrawer"
    />
  </BaseDrawer>

  <ConfirmDialog
    v-model="discardOpen"
    :title="t('serviceWizard.workbench.discardTitle')"
    :message="t(uncertain ? 'serviceWizard.publication.leaveUnknown' : 'serviceWizard.workbench.discardBody')"
    :confirm-text="t('serviceWizard.exitLeave')"
    :cancel-text="t('serviceWizard.exitStay')"
    tone="danger"
    data-test="workbench-discard-dialog"
    @confirm="confirmLeave"
    @cancel="cancelLeave"
  />
</template>

<script setup>
import { computed, nextTick, ref, watch } from 'vue'
import { usePageDraftGuard } from '../../../composables/usePageDraftGuard'
import { useOptionalRouter } from '../../../composables/useOptionalRouter'
import { BaseDrawer, ConfirmDialog } from '../../base'
import ServiceWorkbenchForm from './ServiceWorkbenchForm.vue'
import { useServicePublication } from './useServicePublication'
import { newServiceIdempotencyKey } from '../../../api/serviceModel'
import { serviceDisplayName, serviceEntrySummary } from '../list/servicePresenter'
import { serviceDetailLocation } from '../detail/serviceContext.js'
import { useEgressProfiles } from '../../../hooks/useEgressProfiles'
import {
  usePatchService,
  useUpdateService
} from '../../../hooks/useServices'
import { messageStore } from '../../../stores/messages'
import { useI18n } from '../../../i18n'

const props = defineProps({
  modelValue: { type: Boolean, required: true },
  mode: {
    type: String,
    default: 'create',
    validator: (v) => ['create', 'clone', 'edit'].includes(v)
  },
  service: { type: Object, default: null },
  initialKind: { type: String, default: 'web' },
  initialTemplate: { type: String, default: '' },
  initialEntryAgentId: { type: String, default: '' },
  focusField: { type: String, default: '' },
  agents: { type: Array, default: null },
  egressProfiles: { type: Array, default: null }
})

const emit = defineEmits(['update:modelValue', 'created', 'saved', 'view-service'])

const { t } = useI18n()
const router = useOptionalRouter()

const egressProfilesQuery = useEgressProfiles()
const updateMutation = useUpdateService({ notify: false })
const patchMutation = usePatchService({ notify: false })

const resolvedEgressProfiles = computed(() => (
  Array.isArray(props.egressProfiles)
    ? props.egressProfiles
    : (Array.isArray(egressProfilesQuery.data?.value) ? egressProfilesQuery.data.value : [])
))

const resolvedInitialEntryAgentId = computed(() => String(props.initialEntryAgentId || '').trim())

const formRef = ref(null)
const sessionCounter = ref(0)

const sessionKey = computed(() => (
  `${sessionCounter.value}:${props.mode}:${props.service?.id || ''}:${props.initialKind}:${props.initialTemplate}:${resolvedInitialEntryAgentId.value}`
))

const {
  serverErrors, submitError, saving, idempotencyKey, uncertain, publish, clearErrors, resetPublication
} = useServicePublication({
  onViewService: handleViewService,
  onCreated: (payload) => {
    formDirty.value = false
    emit('created', payload)
    forceClose()
  }
})
const formDirty = ref(false)
const bypassDiscardGuard = ref(false)

const drawerTitle = computed(() => {
  if (props.mode === 'edit') return t('serviceWizard.workbench.editTitle')
  if (props.mode === 'clone') return t('serviceWizard.workbench.cloneTitle')
  return t('serviceWizard.workbench.createTitle')
})

const drawerSubtitle = computed(() => {
  if ((props.mode === 'edit' || props.mode === 'clone') && props.service) {
    const name = serviceDisplayName(props.service, t)
    const entry = serviceEntrySummary(props.service)
    return entry && entry !== name ? `${name} · ${entry}` : name
  }
  return ''
})

function resetSession() {
  resetPublication()
  formDirty.value = false
  bypassDiscardGuard.value = false
  sessionCounter.value += 1
}

watch(
  () => props.modelValue,
  (open) => {
    if (open) {
      resetSession()
    } else {
      cancelLeave()
    }
  }
)

let appliedFocusKey = ''
watch(
  [() => props.modelValue, () => props.focusField, formRef, sessionCounter],
  async ([open, field, form, session]) => {
    if (!open) {
      appliedFocusKey = ''
      return
    }
    const target = String(field || '').trim()
    if (!target || !form || typeof form.jumpToField !== 'function') return
    const key = `${session}:${target}`
    if (appliedFocusKey === key) return
    appliedFocusKey = key
    await nextTick()
    formRef.value?.jumpToField?.(target)
  },
  { immediate: true, flush: 'post' }
)

function handleDraftChange(payload) {
  formDirty.value = Boolean(payload?.dirty)
}

async function handleEditSave(payload) {
  if (saving.value || !props.service?.id) return
  saving.value = true
  clearErrors()
  try {
    let result
    if (payload.isMetaOnly && payload.patch) {
      result = await patchMutation.mutateAsync({
        id: props.service.id,
        ...(payload.version && { version: payload.version }),
        ...(payload.planToken && { planToken: payload.planToken }),
        patch: payload.patch,
        idempotencyKey: idempotencyKey.value
      })
      messageStore.success(t('serviceCenter.detail.metaSaved'))
    } else {
      result = await updateMutation.mutateAsync({
        id: props.service.id,
        ...(payload.version && { version: payload.version }),
        ...(payload.planToken && { planToken: payload.planToken }),
        input: payload.input,
        idempotencyKey: idempotencyKey.value
      })
      messageStore.success(t('serviceCenter.detail.settingsSaved'))
    }
    formDirty.value = false
    emit('saved', { service: result?.service || props.service, isMetaOnly: Boolean(payload.isMetaOnly) })
    forceClose()
  } catch (error) {
    if (error?.fieldErrors && Object.keys(error.fieldErrors).length > 0) {
      serverErrors.value = { ...error.fieldErrors }
      idempotencyKey.value = newServiceIdempotencyKey()
      const firstField = error.fields?.[0]?.field || Object.keys(error.fieldErrors)[0]
      if (firstField) formRef.value?.jumpToField?.(firstField)
    } else if (error?.status === 409 || error?.conflict) {
      idempotencyKey.value = newServiceIdempotencyKey()
      formRef.value?.openConflictReview?.()
    } else {
      submitError.value = error?.message || String(error)
    }
  } finally {
    saving.value = false
  }
}

// ---- Discard guard ----

const {
  confirmOpen: discardOpen,
  confirmLeave,
  cancelLeave,
  requestClose: handleBeforeClose
} = usePageDraftGuard({
  router,
  isDirty: () => props.modelValue && !bypassDiscardGuard.value &&
    (uncertain.value || Boolean(formRef.value?.isDirty ?? formDirty.value)),
  saving,
  keepsDraft: (to, from) => to.path === from.path
})

function forceClose() {
  bypassDiscardGuard.value = true
  emit('update:modelValue', false)
}

async function requestCloseDrawer() {
  const allowed = await handleBeforeClose()
  if (allowed) {
    bypassDiscardGuard.value = true
    emit('update:modelValue', false)
  }
}

function handleModelUpdate(next) {
  emit('update:modelValue', next)
}

function handleViewService(id, tab, check) {
  emit('view-service', id)
  if (id && router?.push) {
    router.push(serviceDetailLocation(id, tab, check)).catch(() => {})
  }
}
</script>
