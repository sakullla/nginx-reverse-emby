<template>
  <BaseDrawer
    :model-value="modelValue"
    :title="drawerTitle"
    :subtitle="drawerSubtitle"
    :size="activeMode === 'create' ? 'lg' : 'xl'"
    :flush="phase === 'form'"
    mobile-full
    :before-close="handleBeforeClose"
    :prevent-close="saving"
    data-test="service-workbench-drawer"
    data-testid="service-workbench-drawer"
    @update:model-value="handleModelUpdate"
  >
    <ServiceWorkbenchForm
      v-if="modelValue && phase === 'form'"
      ref="formRef"
      :key="sessionKey"
      :mode="activeMode"
      :service="activeService"
      :initial-kind="activeInitialKind"
      :initial-template="activeInitialTemplate"
      :initial-entry-agent-id="activeInitialEntryAgentId"
      :agents="agents"
      :egress-profiles="resolvedEgressProfiles"
      :errors="serverErrors"
      :loading="saving"
      :submit-error="submitError"
      :preview="previewData"
      :confirm-preview="finalPreview"
      :preview-loading="previewLoading"
      :preview-failed="previewFailed"
      in-drawer
      @draft-change="handleDraftChange"
      @submit="handleCreateSubmit"
      @save="handleEditSave"
      @reset="clearErrors"
      @cancel="requestCloseDrawer"
    />

    <ComposerResult
      v-else-if="modelValue && phase === 'result'"
      :submitting="saving"
      :submit-error="submitError"
      :result="createResult"
      :live-service="liveService"
      :refreshing="liveServiceQuery.isFetching?.value"
      :refresh-failed="liveServiceQuery.isError?.value"
      :agents="resultAgents"
      in-drawer
      @refresh="liveServiceQuery.refetch?.()"
      @view-service="handleViewService"
      @create-another="handleCreateAnother"
      @done="forceClose"
      @back-to-confirm="phase = 'form'"
    />
  </BaseDrawer>

  <ConfirmDialog
    v-model="discardOpen"
    :title="t('serviceWizard.workbench.discardTitle')"
    :message="t('serviceWizard.workbench.discardBody')"
    :confirm-text="t('serviceWizard.exitLeave')"
    :cancel-text="t('serviceWizard.exitStay')"
    tone="danger"
    data-test="workbench-discard-dialog"
    @confirm="confirmLeave"
    @cancel="cancelLeave"
  />
</template>

<script setup>
import { usePageDraftGuard } from '../../../composables/usePageDraftGuard'
import { useServiceDraftPreview } from './useServiceDraftPreview'
import { isUncertainPublish } from './publishError'
import { computed, getCurrentInstance, inject, nextTick, ref, watch } from 'vue'
import * as VueRouter from 'vue-router'
import { BaseDrawer, ConfirmDialog } from '../../base'
import ServiceWorkbenchForm from './ServiceWorkbenchForm.vue'
import ComposerResult from '../composer/ComposerResult.vue'
import { rememberEntryAgent } from '../composer/serviceTemplates'
import { newServiceIdempotencyKey } from '../../../api/serviceModel'
import { serviceDisplayName, serviceEntrySummary } from '../list/servicePresenter'
import { serviceDetailLocation } from '../detail/serviceContext.js'
import { agentsFromServices, mergeAgentLists, useAgentLookup } from '../serviceAgents.js'
import { useEgressProfiles } from '../../../hooks/useEgressProfiles'
import {
  useCreateService,
  usePatchService,
  useService,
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

import { protectionError } from '../editor/serviceChanges'

const { t, isEnglish: en } = useI18n()

function resolveOptionalRouter() {
  try {
    if (VueRouter && Object.prototype.hasOwnProperty.call(VueRouter, 'routerKey') && VueRouter.routerKey) {
      const injected = inject(VueRouter.routerKey, null)
      if (injected) return injected
      return getCurrentInstance()?.appContext?.config?.globalProperties?.$router || null
    }
    if (typeof VueRouter?.useRouter === 'function') {
      const resolved = VueRouter.useRouter()
      if (resolved) return resolved
    }
  } catch {
    // Ignore outside Vue Router
  }
  return getCurrentInstance()?.appContext?.config?.globalProperties?.$router || null
}

const router = resolveOptionalRouter()

const egressProfilesQuery = useEgressProfiles()
const { previewData, previewLoading, previewFailed, schedulePreview, finalPreview, resetPreview } = useServiceDraftPreview()
const createMutation = useCreateService({ notify: false })
const updateMutation = useUpdateService({ notify: false })
const patchMutation = usePatchService({ notify: false })

const resolvedEgressProfiles = computed(() => (
  Array.isArray(props.egressProfiles)
    ? props.egressProfiles
    : (Array.isArray(egressProfilesQuery.data?.value) ? egressProfilesQuery.data.value : [])
))

const formRef = ref(null)
const phase = ref('form')
const sessionCounter = ref(0)
const overrideCreateAgain = ref(false)

const activeMode = computed(() => (overrideCreateAgain.value ? 'create' : props.mode))
const activeService = computed(() => (overrideCreateAgain.value ? null : props.service))
const activeInitialKind = computed(() => (overrideCreateAgain.value ? 'web' : props.initialKind))
const activeInitialTemplate = computed(() => (overrideCreateAgain.value ? '' : props.initialTemplate))
const activeInitialEntryAgentId = computed(() => String(props.initialEntryAgentId || '').trim())

const sessionKey = computed(() => (
  `${sessionCounter.value}:${activeMode.value}:${activeService.value?.id || ''}:${activeInitialKind.value}:${activeInitialTemplate.value}:${activeInitialEntryAgentId.value}`
))

const serverErrors = ref({})
const submitError = ref('')
const saving = ref(false)
const createResult = ref(null)
const idempotencyKey = ref(newServiceIdempotencyKey())
const formDirty = ref(false)
const bypassDiscardGuard = ref(false)
let lastDraftChangeSig = ''

const createdServiceId = computed(() => createResult.value?.service?.id || '')
const liveServiceQuery = useService(createdServiceId, {
  enabled: computed(() => props.modelValue && Boolean(createdServiceId.value) && phase.value === 'result')
})
const liveService = computed(() => liveServiceQuery.data?.value || null)
// Node names for the result phase come from the created service's nodes.
const resultEntryLookup = useAgentLookup(
  computed(() => [createResult.value?.service?.entry_agent_id]),
  { enabled: computed(() => phase.value === 'result' && !Array.isArray(props.agents)) }
)
const resultAgents = computed(() => mergeAgentLists(
  props.agents || [],
  resultEntryLookup.agents.value,
  agentsFromServices(liveService.value || createResult.value?.service)
))

const drawerTitle = computed(() => {
  if (phase.value === 'result') return t('serviceWizard.guide.resultTitle')
  if (activeMode.value === 'edit') return t('serviceWizard.workbench.editTitle')
  if (activeMode.value === 'clone') return t('serviceWizard.workbench.cloneTitle')
  return t('serviceWizard.workbench.createTitle')
})

const drawerSubtitle = computed(() => {
  if (phase.value === 'result') return ''
  if ((activeMode.value === 'edit' || activeMode.value === 'clone') && activeService.value) {
    const name = serviceDisplayName(activeService.value, t)
    const entry = serviceEntrySummary(activeService.value)
    return entry && entry !== name ? `${name} · ${entry}` : name
  }
  return ''
})

function clearErrors() {
  serverErrors.value = {}
  submitError.value = ''
}

function resetSession() {
  resetPreview()
  clearErrors()
  saving.value = false
  createResult.value = null
  formDirty.value = false
  phase.value = 'form'
  overrideCreateAgain.value = false
  bypassDiscardGuard.value = false
  lastDraftChangeSig = ''
  idempotencyKey.value = newServiceIdempotencyKey()
  sessionCounter.value += 1
}

watch(
  () => props.modelValue,
  (open) => {
    if (open) {
      resetSession()
    } else {
      resetPreview()
      cancelLeave()
    }
  }
)

let appliedFocusKey = ''
watch(
  [() => props.modelValue, () => props.focusField, formRef, sessionCounter],
  async ([open, field, form, session]) => {
    if (!open || phase.value !== 'form') {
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
  if (phase.value !== 'form') return
  const sig = JSON.stringify([
    payload?.input ?? null,
    payload?.missing?.length ?? 0,
    Object.keys(payload?.localErrors || {}).length,
    Boolean(payload?.dirty)
  ])
  if (lastDraftChangeSig && sig !== lastDraftChangeSig && Object.keys(serverErrors.value).length > 0) {
    serverErrors.value = {}
  }
  lastDraftChangeSig = sig
  if (activeMode.value !== 'edit') {
    schedulePreview(payload?.input, Boolean(payload?.ready))
  }
}

async function handleCreateSubmit({ input, planToken }) {
  if (saving.value) return
  saving.value = true
  clearErrors()
  try {
    const result = await createMutation.mutateAsync({
      input,
      ...(planToken && { planToken }),
      idempotencyKey: idempotencyKey.value
    })
    resetPreview()
    createResult.value = result
    formDirty.value = false
    rememberEntryAgent(input.entry_agent_id)
    phase.value = 'result'
    emit('created', { service: result?.service || null, result })
  } catch (error) {
    if (error?.fieldErrors && Object.keys(error.fieldErrors).length > 0) {
      serverErrors.value = { ...error.fieldErrors }
      idempotencyKey.value = newServiceIdempotencyKey()
      const firstField = error.fields?.[0]?.field || Object.keys(error.fieldErrors)[0]
      if (firstField) formRef.value?.jumpToField?.(firstField)
    } else {
      if (error?.conflict) {
        resetPreview()
        idempotencyKey.value = newServiceIdempotencyKey()
        submitError.value = protectionError(error, en.value)
        return
      }
      submitError.value = isUncertainPublish(error)
        ? t('serviceWizard.guide.timeout')
        : error?.message || String(error)
    }
  } finally {
    saving.value = false
  }
}

async function handleEditSave(payload) {
  if (saving.value || !activeService.value?.id) return
  saving.value = true
  clearErrors()
  try {
    let result
    if (payload.isMetaOnly && payload.patch) {
      result = await patchMutation.mutateAsync({
        id: activeService.value.id,
        ...(payload.version && { version: payload.version, planToken: payload.planToken }),
        patch: payload.patch,
        idempotencyKey: idempotencyKey.value
      })
      messageStore.success(t('serviceCenter.detail.metaSaved'))
    } else {
      result = await updateMutation.mutateAsync({
        id: activeService.value.id,
        ...(payload.version && { version: payload.version, planToken: payload.planToken }),
        input: payload.input,
        idempotencyKey: idempotencyKey.value
      })
      messageStore.success(t('serviceCenter.detail.settingsSaved'))
    }
    formDirty.value = false
    emit('saved', { service: result?.service || activeService.value, isMetaOnly: Boolean(payload.isMetaOnly) })
    forceClose()
  } catch (error) {
    if (error?.fieldErrors && Object.keys(error.fieldErrors).length > 0) {
      serverErrors.value = { ...error.fieldErrors }
      idempotencyKey.value = newServiceIdempotencyKey()
      const firstField = error.fields?.[0]?.field || Object.keys(error.fieldErrors)[0]
      if (firstField) formRef.value?.jumpToField?.(firstField)
    } else {
      submitError.value = error?.conflict
        ? protectionError(error, en.value) + (en.value ? ' Reopen Save to compare.' : ' 再次点击保存可比较草稿。')
        : error?.message || String(error)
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
  isDirty: () => props.modelValue && !bypassDiscardGuard.value && phase.value === 'form' &&
    Boolean(formRef.value?.isDirty ?? formDirty.value),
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
  forceClose()
  emit('view-service', id)
  if (id && router?.push) {
    router.push(serviceDetailLocation(id, tab, check)).catch(() => {})
  }
}

function handleCreateAnother() {
  resetPreview()
  clearErrors()
  createResult.value = null
  formDirty.value = false
  lastDraftChangeSig = ''
  idempotencyKey.value = newServiceIdempotencyKey()
  overrideCreateAgain.value = true
  phase.value = 'form'
  sessionCounter.value += 1
}
</script>
