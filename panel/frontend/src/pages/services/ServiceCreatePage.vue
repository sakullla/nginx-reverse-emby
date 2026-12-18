<template>
  <div class="service-create-page" data-testid="service-create-page">
    <PageHeader :title="t('serviceWizard.pageTitle')" :description="t('serviceWizard.pageDescription')" compact>
      <template #eyebrow>
        <RouterLink class="service-create-page__back" :to="{ name: 'services' }" data-testid="wizard-back-link">
          <span class="i-ph-arrow-left" aria-hidden="true"></span>
          {{ t('serviceWizard.backToServices') }}
        </RouterLink>
      </template>
    </PageHeader>

    <SplitLayout
      v-if="phase === 'compose'"
      v-model:expanded="summaryExpanded"
      :aside-label="t('serviceWizard.composer.summaryTitle')"
      class="service-create-page__layout"
    >
      <SectionCard
        :title="t('serviceWizard.composer.typeTitle')"
        data-composer-section="type"
        data-testid="composer-section-type"
      >
        <ComposerTypeSection
          :draft="draft"
          :selected-template="selectedTemplate"
          @select-kind="handleSelectKind"
          @select-template="handleSelectTemplate"
        />
      </SectionCard>

      <SectionCard
        :title="draft.kind === 'web' ? t('serviceWizard.composer.targetTitleWeb') : t('serviceWizard.composer.targetTitlePort')"
        data-composer-section="target"
        data-testid="composer-section-target"
      >
        <template #actions>
          <InfoTip
            :label="t('serviceWizard.backendStep.localhostNoticeTitle')"
            :content="t('serviceWizard.backendStep.localhostNoticeBody')"
            placement="bottom"
          />
        </template>
        <ComposerTargetSection :draft="draft" :errors="displayErrors" />
      </SectionCard>

      <SectionCard
        :title="t('serviceWizard.composer.nodesTitle')"
        data-composer-section="nodes"
        data-testid="composer-section-nodes"
      >
        <ComposerNodesSection
          v-model:open="nodesOpen"
          :draft="draft"
          :agents="agents"
          :errors="displayErrors"
          :relay-listeners="relayListeners"
          :egress-profiles="egressProfiles"
        />
      </SectionCard>

      <SectionCard data-composer-section="more" data-testid="composer-section-more">
        <ComposerMoreSection
          v-model:open="moreOpen"
          :draft="draft"
          :errors="displayErrors"
          :relay-listeners="relayListeners"
          :egress-profiles="egressProfiles"
          :has-error="moreHasError"
        />
      </SectionCard>

      <template #aside>
        <ComposerSummary
          :input="currentInput"
          :agents="agents"
          :preview="previewData"
          :loading="previewLoading"
          :request-error="previewRequestError"
          :missing="missing"
          :local-errors="localErrors"
          :ready="readyForPreview"
          @refresh="runPreview"
          @jump-field="jumpToField"
        />
      </template>

      <template #aside-compact>
        <span data-testid="composer-compact-summary">{{ compactSummary }}</span>
      </template>

      <template #aside-actions>
        <BaseButton
          variant="ghost"
          class="service-create-page__cancel"
          data-testid="wizard-cancel-btn"
          @click="handleExit"
        >
          {{ t('serviceWizard.actions.cancel') }}
        </BaseButton>
        <BaseButton
          variant="primary"
          :loading="createLoading"
          :disabled="!canSubmit"
          data-testid="wizard-submit-btn"
          @click="handleSubmit"
        >
          {{ createLoading ? t('serviceWizard.actions.creating') : t('serviceWizard.actions.createService') }}
        </BaseButton>
      </template>
    </SplitLayout>

    <SectionCard v-else padding="lg" class="service-create-page__result">
      <ComposerResult
        :submitting="createLoading"
        :submit-error="createError"
        :result="createResult"
        :live-service="liveService"
        :agents="agents"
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
import { computed, nextTick, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import { BaseButton, ConfirmDialog, InfoTip, PageHeader, SectionCard, SplitLayout } from '../../components/base'
import { createEmptyDraft, draftToServiceInput, hasInvalidPolicyOverlay } from '../../components/service/fields'
import {
  ComposerMoreSection,
  ComposerNodesSection,
  ComposerResult,
  ComposerSummary,
  ComposerTargetSection,
  ComposerTypeSection,
  PREVIEW_DEBOUNCE_MS,
  WIZARD_TEMPLATES,
  applyWizardTemplate,
  pickDefaultEntryAgent,
  rememberEntryAgent,
  revertWizardTemplate,
  sectionForFieldError,
  validateComposerDraft
} from '../../components/service/composer'
import { newServiceIdempotencyKey } from '../../api/serviceModel'
import { useAgents } from '../../hooks/useAgents'
import { useAllRelayListeners } from '../../hooks/useRelayListeners'
import { useEgressProfiles } from '../../hooks/useEgressProfiles'
import { useCreateService, useService, useServicePreview } from '../../hooks/useServices'
import { useI18n } from '../../i18n'

// Where a field's control lives when it has no visible error marker yet
// (e.g. a required field that is still empty).
const FIELD_FOCUS_SELECTORS = {
  entry_agent_id: '[data-testid="wizard-entry-agent-select"] button',
  service_agent_id: '[data-testid="wizard-service-agent-select"] button',
  backends: '[data-testid^="web-backend-url-"] input, [data-testid^="port-backend-host-"] input, [data-testid="plugin-provider-instance-id"] input',
  'entry.frontend_url': '[data-testid="frontend-host-input"] input',
  'entry.listen_port': '[data-testid="port-listen-port-input"] input',
  'entry.listen_port_end': '[data-testid="port-listen-port-end-input"] input',
  'entry.sni_hosts': '[data-testid="sni-hosts-textarea"]',
  'entry.listen_mode': '[data-testid^="wizard-port-mode-"][aria-checked="true"]',
  'entry.proxy_entry_auth.username': '[data-testid="proxy-auth-username"] input',
  name: '[data-testid="wizard-service-name-input"] input',
  kind: '[data-testid^="wizard-kind-"][aria-checked="true"]'
}

const { t } = useI18n()
const route = useRoute()
const router = useRouter()

const agentsQuery = useAgents()
const relayListenersQuery = useAllRelayListeners()
const egressProfilesQuery = useEgressProfiles()
const previewMutation = useServicePreview()
const createMutation = useCreateService({ notify: false })

const agents = computed(() => (Array.isArray(agentsQuery.data?.value) ? agentsQuery.data.value : []))
const relayListeners = computed(() => (Array.isArray(relayListenersQuery.data?.value) ? relayListenersQuery.data.value : []))
const egressProfiles = computed(() => (Array.isArray(egressProfilesQuery.data?.value) ? egressProfilesQuery.data.value : []))

const initialKind = String(route.query?.kind || '').toLowerCase() === 'port' ? 'port' : 'web'
const draft = reactive(createEmptyDraft(initialKind))
const selectedTemplate = ref('')
const phase = ref('compose')
const fieldErrors = ref({})
const nodesOpen = ref(false)
const moreOpen = ref(false)
const summaryExpanded = ref(false)

const previewData = ref(null)
const previewLoading = ref(false)
const previewRequestError = ref('')
let previewSeq = 0
let previewTimer = null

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

// ?template= preselects a scenario (and its kind) once.
if (route.query?.template) {
  const tpl = String(route.query.template)
  if (WIZARD_TEMPLATES.some((item) => item.id === tpl)) {
    applyWizardTemplate(draft, tpl)
    selectedTemplate.value = tpl
  }
}

// Leaving with unsaved input asks first. The baseline moves with
// programmatic defaults (template from the URL, default node).
const snapshot = () => JSON.stringify(draft)
const baseline = ref(snapshot())
const dirty = computed(() => phase.value === 'compose' && !submitted.value && snapshot() !== baseline.value)

watch(
  agents,
  (list) => {
    if (!list.length || draft.entry_agent_id) return
    const pristine = !dirty.value
    const preferred = pickDefaultEntryAgent(list)
    if (preferred) draft.entry_agent_id = preferred
    if (pristine) baseline.value = snapshot()
  },
  { immediate: true }
)

const currentInput = computed(() => draftToServiceInput(draft))
const validation = computed(() => validateComposerDraft(draft, t))
const localErrors = computed(() => validation.value.errors)
const missing = computed(() => validation.value.missing)
const readyForPreview = computed(() => !missing.value.length && Object.keys(localErrors.value).length === 0)

const displayErrors = computed(() => ({ ...localErrors.value, ...fieldErrors.value }))

const canSubmit = computed(() => Boolean(
  previewData.value?.valid &&
  !previewRequestError.value &&
  !previewLoading.value &&
  readyForPreview.value &&
  !createLoading.value &&
  !hasInvalidPolicyOverlay(draft)
))

const moreHasError = computed(() => Object.keys(displayErrors.value).some((key) => displayErrors.value[key] && sectionForFieldError(key) === 'more'))

watch(
  displayErrors,
  (errors) => {
    for (const key of Object.keys(errors)) {
      if (!errors[key]) continue
      const section = sectionForFieldError(key)
      if (section === 'more') moreOpen.value = true
      if (section === 'nodes') nodesOpen.value = true
    }
  },
  { deep: true }
)

const compactSummary = computed(() => {
  if (missing.value.length) return t('serviceWizard.composer.compactIncomplete', { count: missing.value.length })
  const localCount = Object.keys(localErrors.value).length
  if (localCount) return t('serviceWizard.composer.compactErrors', { count: localCount })
  if (previewLoading.value) return t('serviceWizard.composer.compactLoading')
  if (previewRequestError.value) return t('serviceWizard.confirmStep.networkErrorTitle')
  if (previewData.value && !previewData.value.valid) {
    return t('serviceWizard.composer.compactErrors', { count: previewData.value.errors?.length || 1 })
  }
  if (previewData.value?.valid) {
    const address = currentInput.value.kind === 'web' ? currentInput.value.entry?.frontend_url : `:${currentInput.value.entry?.listen_port || ''}`
    return t('serviceWizard.composer.compactReady', { address })
  }
  return t('serviceWizard.composer.summaryTitle')
})

// ---- Automatic preview (debounced, stale answers dropped by sequence) ----

function clearPreviewTimer() {
  if (previewTimer) {
    clearTimeout(previewTimer)
    previewTimer = null
  }
}

function schedulePreview() {
  clearPreviewTimer()
  previewSeq += 1
  previewData.value = null
  previewRequestError.value = ''
  if (!readyForPreview.value || phase.value !== 'compose') {
    previewLoading.value = false
    return
  }
  previewLoading.value = true
  previewTimer = setTimeout(() => {
    previewTimer = null
    runPreview()
  }, PREVIEW_DEBOUNCE_MS)
}

async function runPreview() {
  clearPreviewTimer()
  if (!readyForPreview.value) return
  const seq = ++previewSeq
  previewLoading.value = true
  previewRequestError.value = ''
  previewData.value = null
  try {
    const result = await previewMutation.mutateAsync({ input: currentInput.value })
    if (seq !== previewSeq) return
    previewData.value = result
    if (!result?.valid && Array.isArray(result?.errors)) {
      const map = {}
      for (const item of result.errors) {
        if (item.field && !map[item.field]) map[item.field] = item.message
      }
      fieldErrors.value = map
    } else {
      fieldErrors.value = {}
    }
  } catch (error) {
    if (seq !== previewSeq) return
    previewRequestError.value = error?.message || String(error)
    if (error?.fieldErrors && Object.keys(error.fieldErrors).length) {
      fieldErrors.value = { ...error.fieldErrors }
    }
  } finally {
    if (seq === previewSeq) previewLoading.value = false
  }
}

const inputKey = computed(() => JSON.stringify(currentInput.value))

watch([inputKey, readyForPreview], () => {
  if (phase.value !== 'compose') return
  // Server field errors describe the previous input; the next preview re-evaluates.
  fieldErrors.value = {}
  schedulePreview()
})

// ---- Type and templates ----

// Switching type or template keeps what the user typed: the draft holds the
// fields of both types, so only the type changes, and only the unchanged
// presets of the previous template are undone.
function handleSelectKind(kind) {
  if (draft.kind === kind) return
  if (selectedTemplate.value) revertWizardTemplate(draft, selectedTemplate.value)
  draft.kind = kind === 'port' ? 'port' : 'web'
  selectedTemplate.value = ''
  fieldErrors.value = {}
}

function handleSelectTemplate(templateId) {
  if (!applyWizardTemplate(draft, templateId, { previousTemplateId: selectedTemplate.value })) return
  selectedTemplate.value = templateId
  fieldErrors.value = {}
}

// ---- Jump to a field from the summary ----

async function jumpToField(field) {
  const section = sectionForFieldError(field)
  if (section === 'nodes') nodesOpen.value = true
  if (section === 'more') moreOpen.value = true
  summaryExpanded.value = false
  await nextTick()
  await nextTick()
  if (typeof document === 'undefined') return
  const sectionEl = document.querySelector(`[data-composer-section="${section}"]`)
  if (!sectionEl) return
  const selector = FIELD_FOCUS_SELECTORS[field]
  const target = (selector && sectionEl.querySelector(selector))
    || sectionEl.querySelector('[aria-invalid="true"]')
    || sectionEl.querySelector('.base-field--invalid input, .base-field--invalid textarea, .base-field--invalid button')
    || sectionEl.querySelector('.workbench-section--error .workbench-section__trigger')
    || sectionEl.querySelector('input, textarea, select, button')
  const scrollTarget = target || sectionEl
  if (typeof scrollTarget.scrollIntoView === 'function') {
    scrollTarget.scrollIntoView({ block: 'center', behavior: 'smooth' })
  }
  target?.focus?.({ preventScroll: true })
}

// ---- Submit ----

async function handleSubmit() {
  if (!canSubmit.value || createLoading.value) return
  clearPreviewTimer()
  createLoading.value = true
  createError.value = ''
  createResult.value = null
  phase.value = 'result'

  try {
    const result = await createMutation.mutateAsync({
      input: currentInput.value,
      idempotencyKey: idempotencyKey.value
    })
    createResult.value = result
    submitted.value = true
    rememberEntryAgent(draft.entry_agent_id)
  } catch (error) {
    // Field errors return to the form with every other input intact. The
    // earlier valid preview no longer holds: it is replaced by the rejection,
    // so publishing stays disabled until the input changes (which re-runs the
    // preview) or the preview is recalculated.
    if (error?.fieldErrors && Object.keys(error.fieldErrors).length > 0) {
      phase.value = 'compose'
      previewSeq += 1
      previewLoading.value = false
      previewRequestError.value = ''
      previewData.value = { valid: false, errors: rejectionErrors(error), plan: null }
      fieldErrors.value = { ...error.fieldErrors }
      idempotencyKey.value = newServiceIdempotencyKey()
      const firstField = error.fields?.[0]?.field || Object.keys(error.fieldErrors)[0]
      jumpToField(firstField)
    } else {
      createError.value = error?.message || String(error)
    }
  } finally {
    createLoading.value = false
  }
}

function rejectionErrors(error) {
  const fields = Array.isArray(error?.fields) ? error.fields.filter((item) => item?.field) : []
  if (fields.length) return fields.map((item) => ({ field: item.field, message: item.message || error.fieldErrors?.[item.field] || '' }))
  return Object.entries(error?.fieldErrors || {}).map(([field, message]) => ({ field, message }))
}

// ---- Leaving ----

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
  const entryAgentId = draft.entry_agent_id
  Object.assign(draft, createEmptyDraft('web', { entryAgentId }))
  selectedTemplate.value = ''
  fieldErrors.value = {}
  previewData.value = null
  previewRequestError.value = ''
  createResult.value = null
  createError.value = ''
  submitted.value = false
  nodesOpen.value = false
  moreOpen.value = false
  idempotencyKey.value = newServiceIdempotencyKey()
  phase.value = 'compose'
  baseline.value = snapshot()
}
</script>

<style scoped>
.service-create-page {
  display: grid;
  gap: var(--space-2);
  max-width: 76rem;
  margin: 0 auto;
  min-width: 0;
}

.service-create-page__back {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1);
  color: var(--color-text-tertiary);
  text-decoration: none;
  font-size: var(--text-sm);
}

.service-create-page__back:hover {
  color: var(--color-text-primary);
}

.service-create-page__layout,
.service-create-page__result {
  min-width: 0;
}

@media (max-width: 640px) {
  .service-create-page__cancel {
    display: none;
  }
}
</style>
