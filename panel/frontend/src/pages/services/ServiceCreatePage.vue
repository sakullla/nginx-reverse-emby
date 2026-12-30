<template>
  <div class="service-create-page" :class="{ 'service-create-page--result': phase === 'result' }" data-testid="service-create-page">
    <PageHeader
      :title="phase === 'compose' ? t('serviceWizard.pageTitle') : t('serviceWizard.guide.resultTitle')"
      class="service-create-page__header"
      compact
    >
      <template #leading>
        <RouterLink
          class="service-create-page__back"
          :to="{ name: 'services' }"
          :aria-label="t('serviceWizard.backToServices')"
          :title="t('serviceWizard.backToServices')"
          data-testid="wizard-back-link"
        >
          <span class="i-ph-arrow-left" aria-hidden="true"></span>
        </RouterLink>
      </template>
    </PageHeader>

    <SectionCard v-if="phase === 'compose'" padding="md" class="service-create-page__card">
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
        :preview-failed="previewFailed"
        @draft-change="handleDraftChange"
        @submit="handleSubmit"
        @cancel="handleBackToList"
      />
    </SectionCard>

    <SectionCard v-else padding="md" class="service-create-page__card">
      <ComposerResult
        :submitting="createLoading"
        :submit-error="createError"
        :result="createResult"
        :live-service="liveService"
        :refreshing="liveServiceQuery.isFetching?.value"
        :refresh-failed="liveServiceQuery.isError?.value"
        :agents="resultAgents"
        @refresh="liveServiceQuery.refetch?.()"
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
      @confirm="confirmLeave"
      @cancel="cancelLeave"
    />
  </div>
</template>

<script setup>
import { usePageDraftGuard } from '../../composables/usePageDraftGuard'
import { useServiceDraftPreview } from '../../components/service/workbench/useServiceDraftPreview'
import { isUncertainPublish } from '../../components/service/workbench/publishError'
import { computed, nextTick, ref, watch } from 'vue'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import { ConfirmDialog, PageHeader, SectionCard } from '../../components/base'
import { ServiceWorkbenchForm } from '../../components/service/workbench'
import { ComposerResult, rememberEntryAgent } from '../../components/service/composer'
import { newServiceIdempotencyKey } from '../../api/serviceModel'
import { serviceDetailLocation } from '../../components/service/detail/serviceContext.js'
import { agentsFromServices, mergeAgentLists, useAgentLookup } from '../../components/service/serviceAgents.js'
import { useEgressProfiles } from '../../hooks/useEgressProfiles'
import { useCreateService, useService } from '../../hooks/useServices'
import { useI18n } from '../../i18n'

import { protectionError } from '../../components/service/editor/serviceChanges'

const { t, isEnglish: en } = useI18n()
const route = useRoute()
const router = useRouter()

const egressProfilesQuery = useEgressProfiles()
const { previewData, previewLoading, previewFailed, schedulePreview, finalPreview, resetPreview } = useServiceDraftPreview()
const createMutation = useCreateService({ notify: false })

const egressProfiles = computed(() => (Array.isArray(egressProfilesQuery.data?.value) ? egressProfilesQuery.data.value : []))

const [kind, template, entryAgentId] = initialOptions(route.query)
const initialKind = ref(kind)
const initialTemplate = ref(template)
const initialEntryAgentId = ref(entryAgentId)
const sessionKey = ref(0)

const formRef = ref(null)
const phase = ref('compose')
const serverErrors = ref({})
const formDirty = ref(false)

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

const dirty = computed(() => phase.value === 'compose' && !submitted.value && Boolean(formRef.value?.isDirty ?? formDirty.value))

function handleDraftChange(payload) {
  formDirty.value = Boolean(payload?.dirty)
  serverErrors.value = {}
  schedulePreview(payload?.input, Boolean(payload?.ready))
}

async function handleSubmit({ input, planToken }) {
  if (createLoading.value) return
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
    resetPreview()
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
        resetPreview()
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

function initialOptions(query) {
  return [
    String(query.kind || '').toLowerCase() === 'port' ? 'port' : 'web',
    String(query.template || ''),
    String(query.entry_agent_id || query.agent_id || '').trim()
  ]
}

const { confirmOpen: leaveOpen, confirmLeave, cancelLeave } = usePageDraftGuard({
  router,
  isDirty: dirty,
  saving: createLoading,
  keepsDraft: (to, from) => to.name === from.name &&
    JSON.stringify(initialOptions(to.query)) === JSON.stringify(initialOptions(from.query))
})

// A new template link can reuse this route component.
watch(() => JSON.stringify(initialOptions(route.query)), () => {
  if (route.name !== 'service-create') return
  handleCreateAnother()
  const [kind, template, agent] = initialOptions(route.query)
  initialKind.value = kind
  initialTemplate.value = template
  initialEntryAgentId.value = agent
})

function handleBackToList() {
  router.push({ name: 'services' })
}

function handleViewService(id, tab, check) {
  if (!id) return handleBackToList()
  router.push(serviceDetailLocation(id, tab, check))
}

function handleCreateAnother() {
  resetPreview()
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
  nextTick(() => formRef.value?.focusStart?.())
}
</script>

<style scoped>
.service-create-page {
  display: grid;
  gap: var(--space-3);
  container: workbench-page / inline-size;
  margin-inline: auto;
  max-width: 74rem;
  width: 100%;
  min-width: 0;
}

.service-create-page--result { max-width: 58rem; }

.service-create-page__header {
  margin: 0;
}

.service-create-page__back {
  display: inline-grid;
  place-items: center;
  width: var(--control-height-md);
  height: var(--control-height-md);
  border-radius: var(--radius-control);
  color: var(--color-text-secondary);
  margin-inline-start: calc(-1 * var(--space-2));
  text-decoration: none;
  font-size: 1.125rem;
  transition: background-color var(--duration-fast) var(--ease-default), color var(--duration-fast) var(--ease-default);
}

.service-create-page__back:hover {
  background: var(--color-bg-hover);
  color: var(--color-text-primary);
}

.service-create-page__card {
  min-width: 0;
}

@container workbench-page (width < 59rem) {
  .service-create-page:not(.service-create-page--result) > .service-create-page__card,
  .service-create-page:not(.service-create-page--result) > .service-create-page__header {
    width: min(100%, 48rem);
    margin-inline: auto;
  }
}
</style>
