<template>
  <div class="service-create-page" data-testid="service-create-page">
    <PageHeader
      :title="t('serviceWizard.pageTitle')"
      class="service-create-page__header"
      compact
    >
      <template #leading>
        <RouterLink
          class="service-create-page__back"
          :to="backToListLocation"
          :aria-label="t('serviceWizard.backToServices')"
          :title="t('serviceWizard.backToServices')"
          data-testid="wizard-back-link"
        >
          <span class="i-ph-arrow-left" aria-hidden="true"></span>
        </RouterLink>
      </template>
    </PageHeader>

    <SectionCard padding="md" class="service-create-page__card">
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
        @draft-change="handleDraftChange"
        @submit="handleSubmit"
        @cancel="handleBackToList"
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
import { computed, nextTick, ref, watch } from 'vue'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import { usePageDraftGuard } from '../../composables/usePageDraftGuard'
import { isUncertainPublish } from '../../components/service/workbench/publishError'
import { notifyServicePublished } from '../../components/service/workbench/publishFeedback'
import { ConfirmDialog, PageHeader, SectionCard } from '../../components/base'
import { ServiceWorkbenchForm } from '../../components/service/workbench'
import { rememberEntryAgent } from '../../components/service/composer'
import { newServiceIdempotencyKey } from '../../api/serviceModel'
import { serviceDetailLocation } from '../../components/service/detail/serviceContext.js'
import { agentsFromServices, mergeAgentLists } from '../../components/service/serviceAgents.js'
import { protectionError } from '../../components/service/editor/serviceChanges'
import { useEgressProfiles } from '../../hooks/useEgressProfiles'
import { useCreateService } from '../../hooks/useServices'
import { useI18n } from '../../i18n'

const { t, isEnglish: en } = useI18n()
const route = useRoute()
const router = useRouter()

const egressProfilesQuery = useEgressProfiles()
const createMutation = useCreateService({ notify: false })

const egressProfiles = computed(() => (Array.isArray(egressProfilesQuery.data?.value) ? egressProfilesQuery.data.value : []))

function initialOptions(query) {
  return [
    String(query.kind || '').toLowerCase() === 'port' ? 'port' : 'web',
    String(query.template || ''),
    String(query.entry_agent_id || query.agent_id || '').trim()
  ]
}

const [kind, template, entryAgentId] = initialOptions(route.query)
const initialKind = ref(kind)
const initialTemplate = ref(template)
const initialEntryAgentId = ref(entryAgentId)
const sessionKey = ref(0)

const formRef = ref(null)
const serverErrors = ref({})
const formDirty = ref(false)

const createLoading = ref(false)
const createError = ref('')
const submitted = ref(false)
const idempotencyKey = ref(newServiceIdempotencyKey())

const backToListLocation = computed(() => (
  initialEntryAgentId.value
    ? { name: 'services', query: { agent_id: initialEntryAgentId.value } }
    : { name: 'services' }
))

const dirty = computed(() => !submitted.value && Boolean(formRef.value?.isDirty ?? formDirty.value))

function handleDraftChange(payload) {
  formDirty.value = Boolean(payload?.dirty)
}

async function handleSubmit({ input, agents = [] }) {
  if (createLoading.value) return
  createLoading.value = true
  createError.value = ''
  serverErrors.value = {}

  try {
    const result = await createMutation.mutateAsync({
      input,
      idempotencyKey: idempotencyKey.value
    })
    const created = result?.service || null
    submitted.value = true
    formDirty.value = false
    createLoading.value = false
    rememberEntryAgent(input.entry_agent_id)
    const knownAgents = mergeAgentLists(agents || [], agentsFromServices(created))
    notifyServicePublished({
      service: created,
      input,
      agents: knownAgents,
      t,
      onViewService: (id) => handleViewService(id)
    })
    await router.push(backToListLocation.value)
  } catch (error) {
    if (error?.fieldErrors && Object.keys(error.fieldErrors).length > 0) {
      serverErrors.value = { ...error.fieldErrors }
      idempotencyKey.value = newServiceIdempotencyKey()
      const firstField = error.fields?.[0]?.field || Object.keys(error.fieldErrors)[0]
      if (firstField) formRef.value?.jumpToField?.(firstField)
    } else {
      if (error?.conflict) {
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
  resetPageSession()
  const [nextKind, nextTemplate, nextAgent] = initialOptions(route.query)
  initialKind.value = nextKind
  initialTemplate.value = nextTemplate
  initialEntryAgentId.value = nextAgent
})

function handleBackToList() {
  router.push(backToListLocation.value)
}

function handleViewService(id, tab, check) {
  if (!id) return handleBackToList()
  router.push(serviceDetailLocation(id, tab, check))
}

function resetPageSession() {
  serverErrors.value = {}
  createError.value = ''
  submitted.value = false
  formDirty.value = false
  idempotencyKey.value = newServiceIdempotencyKey()
  sessionKey.value += 1
  nextTick(() => formRef.value?.focusStart?.())
}
</script>

<style scoped>
.service-create-page {
  display: grid;
  gap: var(--space-3);
  container: workbench-page / inline-size;
  margin-inline: auto;
  max-width: 48rem;
  width: 100%;
  min-width: 0;
}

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
</style>
