<template>
  <div class="service-create-page" data-testid="service-create-page">
    <PageHeader :title="t('serviceWizard.pageTitle')" :description="t('serviceWizard.pageDescription')">
      <template #eyebrow>
        <RouterLink class="service-create-page__back" :to="{ name: 'services' }" data-testid="wizard-back-link">
          ← {{ t('serviceWizard.backToServices') }}
        </RouterLink>
      </template>
    </PageHeader>

    <BaseCard :hover="false" padding="lg" class="service-create-page__shell">
      <BaseStepper
        :steps="stepperItems"
        :current="currentStep"
        :clickable="currentStep !== 'progress'"
        class="service-create-page__stepper"
        @select="handleStepperSelect"
      />

      <div class="service-create-page__body">
        <WizardTypeStep
          v-if="currentStep === 'type'"
          :draft="draft"
          :selected-template="selectedTemplate"
          @select-kind="handleSelectKind"
          @select-template="handleSelectTemplate"
        />

        <WizardBackendStep
          v-else-if="currentStep === 'backend'"
          :draft="draft"
          :agents="agents"
          :errors="fieldErrors"
        />

        <WizardEntryStep
          v-else-if="currentStep === 'entry'"
          :draft="draft"
          :errors="fieldErrors"
          @jump-step="handleJumpStep"
        />

        <WizardPathHttpsStep
          v-else-if="currentStep === 'pathHttps'"
          :draft="draft"
          :errors="fieldErrors"
          :relay-listeners="relayListeners"
          :egress-profiles="egressProfiles"
        />

        <WizardConfirmStep
          v-else-if="currentStep === 'confirm'"
          :input="currentInput"
          :agents="agents"
          :preview="previewData"
          :loading="previewLoading"
          :request-error="previewRequestError"
          @refresh="runPreview"
          @jump-field="handleJumpField"
          @update-redirect="handleUpdateConfirmRedirect"
        />

        <WizardProgressStep
          v-else-if="currentStep === 'progress'"
          :submitting="createLoading"
          :submit-error="createError"
          :result="createResult"
          :live-service="liveService"
          @view-service="handleViewService"
          @create-another="handleCreateAnother"
          @back-to-list="handleExit"
          @back-to-confirm="currentStep = 'confirm'"
        />
      </div>

      <div v-if="currentStep !== 'progress'" class="service-create-page__footer" data-testid="wizard-footer">
        <div class="service-create-page__footer-left">
          <BaseButton variant="ghost" data-testid="wizard-cancel-btn" @click="handleExit">
            {{ t('serviceWizard.actions.cancel') }}
          </BaseButton>
        </div>

        <div class="service-create-page__footer-right">
          <BaseButton
            v-if="stepIndex > 0"
            variant="secondary"
            :disabled="previewLoading || createLoading"
            data-testid="wizard-prev-btn"
            @click="handlePrevious"
          >
            {{ t('serviceWizard.actions.previous') }}
          </BaseButton>

          <BaseButton
            v-if="currentStep !== 'confirm'"
            variant="primary"
            :loading="currentStep === 'pathHttps' && previewLoading"
            data-testid="wizard-next-btn"
            @click="handleNext"
          >
            {{ currentStep === 'pathHttps'
              ? t('serviceWizard.actions.previewAndContinue')
              : t('serviceWizard.actions.next') }}
          </BaseButton>

          <BaseButton
            v-else
            variant="primary"
            :loading="createLoading"
            :disabled="previewLoading || !canSubmit"
            data-testid="wizard-submit-btn"
            @click="handleSubmit"
          >
            {{ createLoading
              ? t('serviceWizard.actions.creating')
              : t('serviceWizard.actions.createService') }}
          </BaseButton>
        </div>
      </div>
    </BaseCard>
  </div>
</template>

<script setup>
import { computed, reactive, ref, watch } from 'vue'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import { BaseButton, BaseCard, BaseStepper, PageHeader } from '../../components/base'
import { createEmptyDraft, draftToServiceInput, hasInvalidPolicyOverlay } from '../../components/service/fields'
import {
  WIZARD_STEPS,
  WizardBackendStep,
  WizardConfirmStep,
  WizardEntryStep,
  WizardPathHttpsStep,
  WizardProgressStep,
  WizardTypeStep,
  applyWizardTemplate,
  stepForFieldError,
  validateWizardStep
} from '../../components/service/wizard'
import { newServiceIdempotencyKey } from '../../api/serviceModel'
import { useAgents } from '../../hooks/useAgents'
import { useAllRelayListeners } from '../../hooks/useRelayListeners'
import { useEgressProfiles } from '../../hooks/useEgressProfiles'
import { useCreateService, useService, useServicePreview } from '../../hooks/useServices'
import { useI18n } from '../../i18n'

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

const initialKind = computed(() => (String(route.query?.kind || '').toLowerCase() === 'port' ? 'port' : 'web'))
const draft = reactive(createEmptyDraft(initialKind.value))
const selectedTemplate = ref('')
const currentStep = ref('type')
const fieldErrors = ref({})

const previewData = ref(null)
const previewLoading = ref(false)
const previewRequestError = ref('')
let previewSeq = 0

const createLoading = ref(false)
const createError = ref('')
const createResult = ref(null)
const idempotencyKey = ref(newServiceIdempotencyKey())

const createdServiceId = computed(() => createResult.value?.service?.id || '')
const liveServiceQuery = useService(createdServiceId, {
  enabled: computed(() => Boolean(createdServiceId.value) && currentStep.value === 'progress')
})
const liveService = computed(() => liveServiceQuery.data?.value || null)

// Apply query template once on mount if provided.
if (route.query?.template) {
  const tpl = String(route.query.template)
  applyWizardTemplate(draft, tpl)
  selectedTemplate.value = tpl
}

// Default entry node to online local agent (or first online agent) once loaded.
watch(
  agents,
  (list) => {
    if (!list.length || draft.entry_agent_id) return
    const preferred =
      list.find((agent) => agent.id === 'local' && agent.status === 'online') ||
      list.find((agent) => agent.status === 'online') ||
      list[0]
    if (preferred?.id) draft.entry_agent_id = preferred.id
  },
  { immediate: true }
)

const stepIndex = computed(() => Math.max(0, WIZARD_STEPS.indexOf(currentStep.value)))

const stepperItems = computed(() => WIZARD_STEPS.map((id) => ({
  id,
  label: t(`serviceWizard.steps.${id}`)
})))

const currentInput = computed(() => draftToServiceInput(draft))

const canSubmit = computed(() => Boolean(previewData.value?.valid && !previewRequestError.value && !hasInvalidPolicyOverlay(draft)))

function clearErrors() {
  fieldErrors.value = {}
}

function handleSelectKind(kind) {
  if (draft.kind === kind) return
  const entryAgentId = draft.entry_agent_id
  const fresh = createEmptyDraft(kind, { entryAgentId })
  Object.assign(draft, fresh)
  selectedTemplate.value = ''
  clearErrors()
  previewData.value = null
}

function handleSelectTemplate(templateId) {
  const entryAgentId = draft.entry_agent_id
  applyWizardTemplate(draft, templateId)
  if (!draft.entry_agent_id && entryAgentId) draft.entry_agent_id = entryAgentId
  selectedTemplate.value = templateId
  clearErrors()
  previewData.value = null
}

function handleStepperSelect(stepId) {
  if (currentStep.value === 'progress') return
  const targetIdx = WIZARD_STEPS.indexOf(stepId)
  if (targetIdx >= 0 && targetIdx < stepIndex.value) {
    currentStep.value = stepId
  }
}

function handlePrevious() {
  if (stepIndex.value > 0) {
    currentStep.value = WIZARD_STEPS[stepIndex.value - 1]
  }
}

async function runPreview() {
  const seq = ++previewSeq
  previewLoading.value = true
  previewRequestError.value = ''
  previewData.value = null
  try {
    const result = await previewMutation.mutateAsync({ input: currentInput.value })
    if (seq !== previewSeq) return
    previewData.value = result
    if (!result.valid && Array.isArray(result.errors)) {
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
    if (seq === previewSeq) {
      previewLoading.value = false
    }
  }
}

async function handleNext() {
  const stepErrors = validateWizardStep(currentStep.value, draft, t)
  if (Object.keys(stepErrors).length > 0) {
    fieldErrors.value = stepErrors
    return
  }
  clearErrors()
  const nextStep = WIZARD_STEPS[stepIndex.value + 1]
  if (!nextStep) return
  currentStep.value = nextStep
  if (nextStep === 'confirm') {
    await runPreview()
  }
}

function handleJumpField(field) {
  currentStep.value = stepForFieldError(field)
}

function handleJumpStep(stepId) {
  if (WIZARD_STEPS.includes(stepId)) {
    currentStep.value = stepId
  }
}

function handleUpdateConfirmRedirect({ enabled, status }) {
  draft.redirect_http_to_https = Boolean(enabled)
  if (status === 301 || status === 308) {
    draft.redirect_http_status = status
  }
  runPreview()
}

async function handleSubmit() {
  if (!canSubmit.value || createLoading.value) return
  createLoading.value = true
  createError.value = ''
  createResult.value = null
  currentStep.value = 'progress'

  try {
    const result = await createMutation.mutateAsync({
      input: currentInput.value,
      idempotencyKey: idempotencyKey.value
    })
    createResult.value = result
  } catch (error) {
    // Field errors jump back to the offending step and keep every other input intact.
    if (error?.fieldErrors && Object.keys(error.fieldErrors).length > 0) {
      fieldErrors.value = { ...error.fieldErrors }
      const firstField = error.fields?.[0]?.field || Object.keys(error.fieldErrors)[0]
      idempotencyKey.value = newServiceIdempotencyKey()
      currentStep.value = stepForFieldError(firstField)
    } else {
      createError.value = error?.message || String(error)
    }
  } finally {
    createLoading.value = false
  }
}

function handleExit() {
  router.push({ name: 'services' })
}

function handleViewService(id) {
  if (!id) return handleExit()
  router.push({ name: 'service-detail', params: { id: String(id) } })
}

function handleCreateAnother() {
  const entryAgentId = draft.entry_agent_id
  Object.assign(draft, createEmptyDraft('web', { entryAgentId }))
  selectedTemplate.value = ''
  clearErrors()
  previewData.value = null
  previewRequestError.value = ''
  createResult.value = null
  createError.value = ''
  idempotencyKey.value = newServiceIdempotencyKey()
  currentStep.value = 'type'
}
</script>

<style scoped>
.service-create-page {
  display: grid;
  gap: var(--space-5);
  max-width: 60rem;
  margin: 0 auto;
  min-width: 0;
}

.service-create-page__back {
  color: var(--color-text-tertiary);
  text-decoration: none;
  font-size: var(--text-sm);
}

.service-create-page__back:hover {
  color: var(--color-text-primary);
}

.service-create-page__shell {
  min-width: 0;
}

.service-create-page__stepper {
  margin-bottom: var(--space-6);
}

.service-create-page__body {
  min-width: 0;
}

.service-create-page__footer {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-3);
  margin-top: var(--space-6);
  padding-top: var(--space-4);
  border-top: 1px solid var(--color-border-subtle);
}

.service-create-page__footer-left,
.service-create-page__footer-right {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-2);
}

@media (max-width: 640px) {
  .service-create-page__footer {
    flex-direction: column-reverse;
    align-items: stretch;
  }

  .service-create-page__footer-left,
  .service-create-page__footer-right {
    justify-content: space-between;
  }
}
</style>
