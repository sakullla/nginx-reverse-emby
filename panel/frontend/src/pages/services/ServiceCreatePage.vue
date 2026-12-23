<template>
  <div class="service-create-page" data-testid="service-create-page">
    <PageHeader
      :title="phase === 'compose' ? t('serviceWizard.pageTitle') : t('serviceWizard.guide.resultTitle')"
      :description="phase === 'compose' ? t('serviceWizard.pageDescription') : ''"
      compact
    >
      <template #eyebrow>
        <RouterLink class="service-create-page__back" :to="{ name: 'services' }" data-testid="wizard-back-link">
          <span class="i-ph-arrow-left" aria-hidden="true"></span>
          {{ t('serviceWizard.backToServices') }}
        </RouterLink>
      </template>
    </PageHeader>

    <BeginnerTip
      v-if="phase === 'compose'"
      tone="accent"
      compact
      badge
      dismissible
      storage-key="nre_tip_service_create_basics"
      :title="t('serviceWizard.workbench.createTipTitle')"
      :description="t('serviceWizard.workbench.createTipBody')"
    />

    <SectionCard v-if="phase === 'compose'" padding="lg" class="service-create-page__card">
      <ServiceWorkbenchForm
        ref="formRef"
        :key="sessionKey"
        mode="create"
        :initial-kind="initialKind"
        :initial-template="initialTemplate"
        :initial-entry-agent-id="initialEntryAgentId"
        :egress-profiles="egressProfiles"
        :errors="serverErrors"
        :loading="createLoading"
        :submit-error="createError"
        :preview="previewData"
        :confirm-preview="finalPreview"
        :preview-loading="previewLoading"
        @draft-change="handleDraftChange"
        @submit="handleSubmit"
        @cancel="handleExit"
      />
    </SectionCard>

    <SectionCard v-else padding="lg" class="service-create-page__card">
      <ComposerResult
        :submitting="createLoading"
        :submit-error="createError"
        :result="createResult"
        :live-service="liveService"
        :agents="resultAgents"
        @view-service="handleViewService"
        @create-another="handleCreateAnother"
        @back-to-list="handleBackToList"
        @back-to-confirm="phase = 'compose'"
      />
    </SectionCard>

    <ConfirmDialog
      v-model="leaveOpen"
      :title="t('serviceWizard.exitConfirmTitle')"
      :message="t('serviceWizard.exitConfirmBody')"
      :confirm-text="t('serviceWizard.exitLeave')"
      :cancel-text="t('serviceWizard.exitStay')"
      tone="danger"
      data-test="composer-leave-dialog"
      @confirm="resolveLeave(true)"
      @cancel="resolveLeave(false)"
    />
  </div>
</template>

<script setup>
import { isUncertainPublish } from '../../components/service/workbench/publishError'
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import { BeginnerTip, ConfirmDialog, PageHeader, SectionCard } from '../../components/base'
import { ServiceWorkbenchForm } from '../../components/service/workbench'
import { ComposerResult, PREVIEW_DEBOUNCE_MS, rememberEntryAgent } from '../../components/service/composer'
import { newServiceIdempotencyKey } from '../../api/serviceModel'
import { agentsFromServices, mergeAgentLists, useAgentLookup } from '../../components/service/serviceAgents.js'
import { useEgressProfiles } from '../../hooks/useEgressProfiles'
import { useCreateService, useService, useServicePreview } from '../../hooks/useServices'
import { useI18n } from '../../i18n'

import { protectionError } from '../../components/service/editor/serviceChanges'

const { t, isEnglish: en } = useI18n()
const route = useRoute()
const router = useRouter()

const egressProfilesQuery = useEgressProfiles()
const previewMutation = useServicePreview()
const createMutation = useCreateService({ notify: false })

const egressProfiles = computed(() => (Array.isArray(egressProfilesQuery.data?.value) ? egressProfilesQuery.data.value : []))

const initialKind = ref(String(route.query?.kind || '').toLowerCase() === 'port' ? 'port' : 'web')
const initialTemplate = ref(String(route.query?.template || ''))
const initialEntryAgentId = ref(String(route.query?.entry_agent_id || route.query?.agent_id || '').trim())
const sessionKey = ref(0)

const formRef = ref(null)
const phase = ref('compose')
const serverErrors = ref({})
const formDirty = ref(false)

const previewData = ref(null)
const previewLoading = ref(false)
let previewSeq = 0
let previewTimer = null
let lastPreviewKey = ''

const createLoading = ref(false)
const createError = ref('')
const createResult = ref(null)
const submitted = ref(false)
const idempotencyKey = ref(newServiceIdempotencyKey())

const createdServiceId = computed(() => createResult.value?.service?.id || '')
const liveServiceQuery = useService(createdServiceId, {
  enabled: computed(() => Boolean(createdServiceId.value) && phase.value === 'result')
})
const liveService = computed(() => liveServiceQuery.data?.value || null)
// Result phase: the entry node (public host for the port check command)
// and the node names carried by the created service.
const resultEntryLookup = useAgentLookup(
  computed(() => [createResult.value?.service?.entry_agent_id]),
  { enabled: computed(() => phase.value === 'result') }
)
const resultAgents = computed(() => mergeAgentLists(
  resultEntryLookup.agents.value,
  agentsFromServices(liveService.value || createResult.value?.service)
))

const dirty = computed(() => phase.value === 'compose' && !submitted.value && formDirty.value)

function clearPreviewTimer() {
  if (previewTimer) {
    clearTimeout(previewTimer)
    previewTimer = null
  }
}

function scheduleNonBlockingPreview(input, ready) {
  if (phase.value !== 'compose') return
  const key = JSON.stringify(input)
  if (key === lastPreviewKey && ready) return
  lastPreviewKey = ready ? key : ''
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
  serverErrors.value = {}
  scheduleNonBlockingPreview(payload?.input, Boolean(payload?.ready))
}

function finalPreview(input) {
  clearPreviewTimer()
  return previewMutation.mutateAsync({ input })
}

async function handleSubmit({ input, planToken }) {
  if (createLoading.value) return
  clearPreviewTimer()
  createLoading.value = true
  createError.value = ''
  createResult.value = null
  serverErrors.value = {}

  try {
    const result = await createMutation.mutateAsync({
      input,
      ...(planToken && { planToken }),
      idempotencyKey: idempotencyKey.value
    })
    createResult.value = result
    submitted.value = true
    formDirty.value = false
    rememberEntryAgent(input.entry_agent_id)
    phase.value = 'result'
  } catch (error) {
    if (error?.fieldErrors && Object.keys(error.fieldErrors).length > 0) {
      serverErrors.value = { ...error.fieldErrors }
      idempotencyKey.value = newServiceIdempotencyKey()
      const firstField = error.fields?.[0]?.field || Object.keys(error.fieldErrors)[0]
      if (firstField) formRef.value?.jumpToField?.(firstField)
    } else {
      if (error?.conflict) {
        previewSeq += 1
        previewData.value = null
        previewLoading.value = false
        idempotencyKey.value = newServiceIdempotencyKey()
        createError.value = protectionError(error, en.value)
        return
      }
      createError.value = isUncertainPublish(error)
        ? t('serviceWizard.guide.timeout')
        : error?.message || String(error)
    }
  } finally {
    createLoading.value = false
  }
}

// ---- Leaving guard ----

const leaveOpen = ref(false)
let leaveResolver = null
let removeGuard = null

function askLeave() {
  leaveOpen.value = true
  return new Promise((resolve) => {
    leaveResolver = resolve
  })
}

function resolveLeave(leave) {
  leaveOpen.value = false
  const resolve = leaveResolver
  leaveResolver = null
  resolve?.(leave)
}

function onBeforeUnload(event) {
  if (!dirty.value) return
  event.preventDefault()
  event.returnValue = ''
}

onMounted(() => {
  if (typeof router?.beforeEach === 'function') {
    removeGuard = router.beforeEach((to, from) => {
      if (!dirty.value) return true
      if (to.name && to.name === from.name) return true
      return askLeave()
    })
  }
  if (typeof window !== 'undefined') window.addEventListener('beforeunload', onBeforeUnload)
})

onBeforeUnmount(() => {
  clearPreviewTimer()
  removeGuard?.()
  resolveLeave(false)
  if (typeof window !== 'undefined') window.removeEventListener('beforeunload', onBeforeUnload)
})

function handleExit() {
  router.push({ name: 'services' })
}

function handleBackToList() {
  router.push({ name: 'services' })
}

function handleViewService(id) {
  if (!id) return handleBackToList()
  router.push({ name: 'service-detail', params: { id: String(id) } })
}

function handleCreateAnother() {
  clearPreviewTimer()
  previewSeq += 1
  previewData.value = null
  previewLoading.value = false
  lastPreviewKey = ''
  serverErrors.value = {}
  createResult.value = null
  createError.value = ''
  submitted.value = false
  formDirty.value = false
  initialKind.value = 'web'
  initialTemplate.value = ''
  idempotencyKey.value = newServiceIdempotencyKey()
  sessionKey.value += 1
  phase.value = 'compose'
}
</script>

<style scoped>
.service-create-page {
  display: grid;
  gap: var(--space-3);
  max-width: 66rem;
  width: 100%;
  margin: 0 auto;
  min-width: 0;
}

.service-create-page__back {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1);
  padding: 2px var(--space-2);
  margin-left: calc(var(--space-2) * -1);
  border-radius: var(--radius-control);
  color: var(--color-text-tertiary);
  text-decoration: none;
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
  transition: background-color var(--duration-fast) var(--ease-default), color var(--duration-fast) var(--ease-default);
}

.service-create-page__back:hover {
  background: var(--color-bg-hover);
  color: var(--color-text-primary);
}

.service-create-page__card {
  min-width: 0;
}
</style>
