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
      <p v-if="resolving" role="status">{{ t('common.loading') }}</p>
      <p v-else-if="!canWrite" role="status" data-testid="publish-readonly">{{ t('overview.readOnly') }}</p>
      <ServiceWorkbenchForm
        v-else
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
        :uncertain="uncertain"
        @draft-change="handleDraftChange"
        @submit="publish"
        @cancel="handleBackToList"
      />
    </SectionCard>

    <ConfirmDialog
      v-model="leaveOpen"
      :title="t('serviceWizard.exitConfirmTitle')"
      :message="t(uncertain ? 'serviceWizard.publication.leaveUnknown' : 'serviceWizard.exitConfirmBody')"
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
import { useServicePublication } from '../../components/service/workbench/useServicePublication'
import { ConfirmDialog, PageHeader, SectionCard } from '../../components/base'
import { ServiceWorkbenchForm } from '../../components/service/workbench'
import { serviceDetailLocation } from '../../components/service/detail/serviceContext.js'
import { useEgressProfiles } from '../../hooks/useEgressProfiles'
import { useI18n } from '../../i18n'
import { useResourceAccess } from '../../context/resourceAccess.js'

const { t } = useI18n()
const { canWrite, resolving } = useResourceAccess()
const route = useRoute()
const router = useRouter()

const egressProfilesQuery = useEgressProfiles()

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
const formDirty = ref(false)
const {
  saving: createLoading, submitted, serverErrors, submitError: createError,
  uncertain, publish, resetPublication
} = useServicePublication({
  onViewService: handleViewService,
  onCreated: () => {
    formDirty.value = false
    return router.push(backToListLocation.value)
  }
})
const backToListLocation = computed(() => (
  initialEntryAgentId.value
    ? { name: 'services', query: { agent_id: initialEntryAgentId.value } }
    : { name: 'services' }
))

const dirty = computed(() => !submitted.value && (uncertain.value || Boolean(formRef.value?.isDirty ?? formDirty.value)))

function handleDraftChange(payload) {
  formDirty.value = Boolean(payload?.dirty)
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
  resetPublication()
  formDirty.value = false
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
