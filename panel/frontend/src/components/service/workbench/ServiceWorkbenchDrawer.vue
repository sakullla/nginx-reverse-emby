<template>
  <BaseDrawer
    :model-value="modelValue"
    :title="drawerTitle"
    :subtitle="drawerSubtitle"
    size="xl"
    :flush="phase === 'form'"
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
      :agents="resultAgents"
      in-drawer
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
    @confirm="resolveDiscard(true)"
    @cancel="resolveDiscard(false)"
  />
</template>

<script setup>
import { isUncertainPublish } from './publishError'
import { computed, getCurrentInstance, inject, nextTick, onBeforeUnmount, ref, watch } from 'vue'
import * as VueRouter from 'vue-router'
import { BaseDrawer, ConfirmDialog } from '../../base'
import ServiceWorkbenchForm from './ServiceWorkbenchForm.vue'
import ComposerResult from '../composer/ComposerResult.vue'
import { PREVIEW_DEBOUNCE_MS, rememberEntryAgent } from '../composer/serviceTemplates'
import { newServiceIdempotencyKey } from '../../../api/serviceModel'
import { serviceDisplayName, serviceEntrySummary } from '../list/servicePresenter'
import { agentsFromServices, mergeAgentLists, useAgentLookup } from '../serviceAgents.js'
import { useEgressProfiles } from '../../../hooks/useEgressProfiles'
import {
  useCreateService,
  usePatchService,
  useService,
  useServicePreview,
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
const previewMutation = useServicePreview()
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
let bypassDiscardGuard = false
let lastDraftChangeSig = ''

// Non-blocking preview state
const previewData = ref(null)
const previewLoading = ref(false)
let previewSeq = 0
let previewTimer = null
let lastPreviewInputKey = ''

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
  if (activeMode.value === 'edit') return t('serviceWizard.workbench.editTitle')
  if (activeMode.value === 'clone') return t('serviceWizard.workbench.cloneTitle')
  return t('serviceWizard.workbench.createTitle')
})

const drawerSubtitle = computed(() => {
  if ((activeMode.value === 'edit' || activeMode.value === 'clone') && activeService.value) {
    const name = serviceDisplayName(activeService.value, t)
    const entry = serviceEntrySummary(activeService.value)
    return entry && entry !== name ? `${name} · ${entry}` : name
  }
  return ''
})

function clearPreviewTimer() {
  if (previewTimer) {
    clearTimeout(previewTimer)
    previewTimer = null
  }
}

function clearErrors() {
  serverErrors.value = {}
  submitError.value = ''
}

function resetSession() {
  clearPreviewTimer()
  previewSeq += 1
  previewData.value = null
  previewLoading.value = false
  lastPreviewInputKey = ''
  clearErrors()
  saving.value = false
  createResult.value = null
  formDirty.value = false
  phase.value = 'form'
  overrideCreateAgain.value = false
  bypassDiscardGuard = false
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
      clearPreviewTimer()
      resolveDiscard(false)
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

function scheduleNonBlockingPreview(input, ready) {
  if (activeMode.value === 'edit' || phase.value !== 'form') return
  const key = JSON.stringify(input)
  if (key === lastPreviewInputKey && ready) return
  lastPreviewInputKey = ready ? key : ''
  clearPreviewTimer()
  previewSeq += 1
  previewData.value = null
  if (!ready) {
    previewLoading.value = false
    return
  }
  const seq = ++previewSeq
  previewLoading.value = true
  previewTimer = setTimeout(async () => {
    previewTimer = null
    try {
      const result = await previewMutation.mutateAsync({ input })
      if (seq !== previewSeq) return
      previewData.value = result
    } catch {
      if (seq !== previewSeq) return
      previewData.value = null
    } finally {
      if (seq === previewSeq) previewLoading.value = false
    }
  }, PREVIEW_DEBOUNCE_MS)
}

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
    scheduleNonBlockingPreview(payload?.input, Boolean(payload?.ready))
  }
}

function finalPreview(input) {
  clearPreviewTimer()
  return previewMutation.mutateAsync({ input })
}

async function handleCreateSubmit({ input, planToken }) {
  if (saving.value) return
  clearPreviewTimer()
  saving.value = true
  clearErrors()
  try {
    const result = await createMutation.mutateAsync({
      input,
      ...(planToken && { planToken }),
      idempotencyKey: idempotencyKey.value
    })
    createResult.value = result
    formDirty.value = false
    rememberEntryAgent(input.entry_agent_id)
    phase.value = 'result'
    emit('created', { service: result?.service || null, result })
  } catch (error) {
    if (error?.fieldErrors && Object.keys(error.fieldErrors).length > 0) {
      serverErrors.value = { ...error.fieldErrors }
      idempotencyKey.value = newServiceIdempotencyKey()
    } else {
      if (error?.conflict) {
        previewSeq += 1
        previewData.value = null
        previewLoading.value = false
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

const discardOpen = ref(false)
let discardResolver = null

function askDiscard() {
  discardOpen.value = true
  return new Promise((resolve) => {
    discardResolver = resolve
  })
}

function resolveDiscard(allow) {
  discardOpen.value = false
  const resolve = discardResolver
  discardResolver = null
  resolve?.(allow)
}

async function handleBeforeClose() {
  if (bypassDiscardGuard || phase.value !== 'form') return true
  const dirty = Boolean(formRef.value?.isDirty ?? formDirty.value)
  if (!dirty) return true
  return askDiscard()
}

function forceClose() {
  bypassDiscardGuard = true
  emit('update:modelValue', false)
}

async function requestCloseDrawer() {
  const allowed = await handleBeforeClose()
  if (allowed) {
    bypassDiscardGuard = true
    emit('update:modelValue', false)
  }
}

function handleModelUpdate(next) {
  emit('update:modelValue', next)
}

function handleViewService(id) {
  forceClose()
  emit('view-service', id)
  if (id && router?.push) {
    router.push({ name: 'service-detail', params: { id: String(id) } }).catch(() => {})
  }
}

function handleCreateAnother() {
  clearPreviewTimer()
  previewSeq += 1
  previewData.value = null
  previewLoading.value = false
  lastPreviewInputKey = ''
  clearErrors()
  createResult.value = null
  formDirty.value = false
  lastDraftChangeSig = ''
  idempotencyKey.value = newServiceIdempotencyKey()
  overrideCreateAgain.value = true
  phase.value = 'form'
  sessionCounter.value += 1
}

onBeforeUnmount(() => {
  clearPreviewTimer()
  resolveDiscard(false)
})
</script>
