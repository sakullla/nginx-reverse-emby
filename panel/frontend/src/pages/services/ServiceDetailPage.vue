<template>
  <div class="service-detail-page" data-testid="service-detail-page">
    <PageHeader :title="pageTitle" :description="pageSubtitle">
      <template #eyebrow>
        <RouterLink class="service-detail-page__back" :to="{ name: 'services' }" data-testid="service-detail-back">
          ← {{ t('serviceShell.backToList') }}
        </RouterLink>
      </template>

      <template v-if="service" #meta>
        <BaseBadge :tone="service.kind === 'web' ? 'primary' : 'neutral'" size="sm">
          {{ serviceKindLabel(service, t) }}
        </BaseBadge>
        <ServiceStatusBadge :service="service" />
      </template>

      <template v-if="service" #actions>
        <BaseSwitch
          v-if="service.status !== 'deleting'"
          :model-value="service.enabled === true"
          size="sm"
          :disabled="patchMutation.isPending.value"
          :aria-label="t('serviceCenter.actions.toggleEnabled', { name: pageTitle })"
          data-testid="detail-enable-switch"
          @update:model-value="handleToggleEnabled"
        />
        <BaseButton
          v-if="canRetry"
          variant="secondary"
          size="sm"
          :loading="retryMutation.isPending.value"
          data-testid="detail-retry-btn"
          @click="handleRetry"
        >
          {{ t('serviceCenter.actions.retry') }}
        </BaseButton>
        <a
          v-if="openHref"
          class="btn btn--secondary btn--sm"
          :href="openHref"
          target="_blank"
          rel="noopener noreferrer"
          data-testid="detail-open-entry"
        >
          {{ t('serviceCenter.actions.open') }}
        </a>
        <BaseButton
          v-if="service.status !== 'deleting'"
          variant="danger-soft"
          size="sm"
          data-testid="detail-delete-btn"
          @click="openDeleteModal"
        >
          {{ t('serviceCenter.actions.delete') }}
        </BaseButton>
      </template>
    </PageHeader>

    <ErrorState
      v-if="serviceQuery.isError.value"
      :title="isNotFound ? t('serviceCenter.detail.notFoundTitle') : t('serviceCenter.detail.loadErrorTitle')"
      :message="isNotFound ? t('serviceCenter.detail.notFoundDesc') : (serviceQuery.error.value?.message || '')"
      @retry="serviceQuery.refetch"
    />

    <template v-else>
      <BaseTabs
        :model-value="activeTab"
        :tabs="tabs"
        :aria-label="t('serviceShell.detail.tabsAria')"
        data-testid="service-detail-tabs"
        @update:model-value="setTab"
      />

      <div :id="`tab-panel-${activeTab}`" role="tabpanel" class="service-detail-page__panel">
        <SkeletonList v-if="!service && serviceQuery.isFetching.value" :rows="3" />

        <template v-else-if="service">
          <!-- Overview Tab -->
          <ServiceOverviewTab
            v-if="activeTab === 'overview'"
            :service="service"
            :agents="agents"
            :retrying="retryMutation.isPending.value"
            :completing-cutover="completeCutoverMutation.isPending.value"
            :cancelling-cutover="cancelCutoverMutation.isPending.value"
            :patching-client-check="patchingClientCheck"
            @retry="handleRetry"
            @complete-cutover="handleCompleteCutover"
            @cancel-cutover="handleCancelCutover"
            @update-client-check="handleUpdateClientCheck"
            @open-tab="setTab"
          />

          <!-- Settings Tab (embeds F3a ServiceSettingsEditor) -->
          <ServiceSettingsEditor
            v-else-if="activeTab === 'settings'"
            mode="edit"
            :service="service"
            :agents="agents"
            :relay-listeners="relayListeners"
            :egress-profiles="egressProfiles"
            :errors="settingsErrors"
            :loading="savingSettings"
            :submit-error="settingsSubmitError"
            @save="handleSaveSettings"
            @reset="clearSettingsErrors"
          />

          <!-- Traffic Tab -->
          <ServiceTrafficTab
            v-else-if="activeTab === 'traffic'"
            :service="service"
            :agents="agents"
            :traffic-stats-enabled="trafficStatsEnabled"
          />

          <!-- Logs Tab (reuses F8 AccessLogsPanel) -->
          <div v-else-if="activeTab === 'logs'" class="service-detail-page__logs" data-testid="service-logs-tab">
            <div class="service-detail-page__logs-head">
              <RouterLink
                class="btn btn--secondary btn--sm"
                :to="{ path: '/logs', query: { service_id: String(service.id) } }"
                data-testid="detail-open-full-logs"
              >
                {{ t('serviceCenter.detail.logsOpenFull') }}
              </RouterLink>
            </div>
            <AccessLogsPanel
              v-model:agent-id="logsAgentId"
              :service-id="service.id"
              :service="service"
              :agents="agents"
              embedded
              manage-drawer
            />
          </div>

          <!-- Diagnostics Tab -->
          <ServiceDiagnosticsTab
            v-else-if="activeTab === 'diagnostics'"
            :service="service"
            :agents="agents"
            :auto-run="autoRunDiagnostics"
          />

          <!-- Associated Resources Tab -->
          <ServiceResourcesTab
            v-else-if="activeTab === 'resources'"
            :service="service"
            :agents="agents"
            :relay-listeners="relayListeners"
            :all-services="allServices"
            :egress-profiles="egressProfiles"
          />
        </template>
      </div>
    </template>

    <ServiceDeleteModal
      :services="deleteOpen ? [service] : null"
      :agents="agents"
      :relay-listeners="relayListeners"
      :all-services="allServices"
      :submitting="deleteMutation.isPending.value"
      :error="deleteError"
      @cancel="closeDeleteModal"
      @confirm="confirmDelete"
    />
  </div>
</template>

<script setup>
import { computed, ref, watch } from 'vue'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import {
  BaseBadge,
  BaseButton,
  BaseSwitch,
  BaseTabs,
  ErrorState,
  PageHeader,
  SkeletonList
} from '../../components/base'
import { ServiceSettingsEditor } from '../../components/service/editor'
import {
  ServiceDeleteModal,
  ServiceStatusBadge,
  safeHttpHref,
  serviceCanRetry,
  serviceDisplayName,
  serviceEntrySummary,
  serviceKindLabel
} from '../../components/service/list'
import {
  ServiceDiagnosticsTab,
  ServiceOverviewTab,
  ServiceResourcesTab,
  ServiceTrafficTab
} from '../../components/service/detail'
import { AccessLogsPanel } from '../../components/logs'
import {
  useAllServices,
  useCancelServiceCutover,
  useCompleteServiceCutover,
  useDeleteService,
  usePatchService,
  useRetryService,
  useService,
  useUpdateService
} from '../../hooks/useServices.js'
import { useAgents } from '../../hooks/useAgents.js'
import { useAllRelayListeners } from '../../hooks/useRelayListeners.js'
import { useEgressProfiles } from '../../hooks/useEgressProfiles.js'
import { useSystemInfo } from '../../hooks/useSystemInfo.js'
import { messageStore } from '../../stores/messages.js'
import { useI18n } from '../../i18n'

const VALID_TABS = ['overview', 'settings', 'traffic', 'logs', 'diagnostics', 'resources']

const { t } = useI18n()
const route = useRoute()
const router = useRouter()

const serviceId = computed(() => String(route.params?.id || '').trim())

function readTabFromQuery() {
  const raw = Array.isArray(route.query?.tab) ? route.query.tab[0] : route.query?.tab
  return VALID_TABS.includes(raw) ? raw : 'overview'
}

const activeTab = ref(readTabFromQuery())
watch(
  () => route.query?.tab,
  () => {
    const next = readTabFromQuery()
    if (next !== activeTab.value) activeTab.value = next
  }
)

const autoRunDiagnostics = computed(() => {
  const run = Array.isArray(route.query?.run) ? route.query.run[0] : route.query?.run
  return activeTab.value === 'diagnostics' && run === '1'
})

const tabs = computed(() => VALID_TABS.map((id) => ({
  id,
  label: t(`serviceShell.detail.tabs.${id}`)
})))

function setTab(next) {
  const target = VALID_TABS.includes(next) ? next : 'overview'
  activeTab.value = target
  const query = { ...route.query }
  if (target === 'overview') delete query.tab
  else query.tab = target
  if (target !== 'diagnostics') delete query.run
  router.replace({ query })
}

// Queries
const serviceQuery = useService(serviceId)
const allServicesQuery = useAllServices()
const agentsQuery = useAgents()
const relayListenersQuery = useAllRelayListeners()
const egressProfilesQuery = useEgressProfiles()
const systemInfoQuery = useSystemInfo()

const service = computed(() => serviceQuery.data.value || null)
const allServices = computed(() => (
  Array.isArray(allServicesQuery.data.value)
    ? allServicesQuery.data.value
    : (service.value ? [service.value] : [])
))
const agents = computed(() => (Array.isArray(agentsQuery.data.value) ? agentsQuery.data.value : []))
const relayListeners = computed(() => (Array.isArray(relayListenersQuery.data.value) ? relayListenersQuery.data.value : []))
const egressProfiles = computed(() => (Array.isArray(egressProfilesQuery.data.value) ? egressProfilesQuery.data.value : []))
const trafficStatsEnabled = computed(() => systemInfoQuery.data.value?.traffic_stats_enabled !== false)
const isNotFound = computed(() => serviceQuery.error.value?.status === 404 || serviceQuery.error.value?.notFound === true)

const logsAgentId = ref('')
watch(
  () => [service.value?.id, service.value?.entry_agent_id],
  ([nextId, nextEntry], [prevId, prevEntry] = []) => {
    if (nextId !== prevId || nextEntry !== prevEntry || !logsAgentId.value) {
      logsAgentId.value = nextEntry ? String(nextEntry) : ''
    }
  },
  { immediate: true }
)

const pageTitle = computed(() => (
  service.value ? serviceDisplayName(service.value, t) : t('serviceShell.detail.title', { id: serviceId.value })
))
const pageSubtitle = computed(() => (service.value ? serviceEntrySummary(service.value) : ''))
const openHref = computed(() => (service.value?.kind === 'web' ? safeHttpHref(service.value?.entry?.frontend_url) : ''))
const canRetry = computed(() => serviceCanRetry(service.value))

// Mutations
const patchMutation = usePatchService({ notify: false })
const updateMutation = useUpdateService({ notify: false })
const retryMutation = useRetryService()
const completeCutoverMutation = useCompleteServiceCutover()
const cancelCutoverMutation = useCancelServiceCutover()
const deleteMutation = useDeleteService({ notify: false })

const settingsErrors = ref({})
const settingsSubmitError = ref('')
const savingSettings = ref(false)
const patchingClientCheck = ref(false)
const deleteOpen = ref(false)
const deleteError = ref('')

function clearSettingsErrors() {
  settingsErrors.value = {}
  settingsSubmitError.value = ''
}

async function handleToggleEnabled(enabled) {
  if (!service.value) return
  try {
    await patchMutation.mutateAsync({ id: service.value.id, patch: { enabled } })
  } catch (err) {
    messageStore.error(err, t('serviceCenter.detail.loadErrorTitle'))
  }
}

async function handleRetry() {
  if (!service.value) return
  await retryMutation.mutateAsync(service.value.id)
}

async function handleCompleteCutover() {
  if (!service.value) return
  await completeCutoverMutation.mutateAsync(service.value.id)
}

async function handleCancelCutover() {
  if (!service.value) return
  await cancelCutoverMutation.mutateAsync(service.value.id)
}

async function handleUpdateClientCheck(clientCheck) {
  if (!service.value) return
  patchingClientCheck.value = true
  try {
    await patchMutation.mutateAsync({
      id: service.value.id,
      patch: { client_check: clientCheck }
    })
    messageStore.success(t('serviceCenter.detail.clientCheckUpdated'))
  } catch (err) {
    messageStore.error(err)
  } finally {
    patchingClientCheck.value = false
  }
}

async function handleSaveSettings(payload) {
  if (!service.value) return
  savingSettings.value = true
  clearSettingsErrors()
  try {
    if (payload.isMetaOnly && payload.patch) {
      await patchMutation.mutateAsync({ id: service.value.id, patch: payload.patch })
      messageStore.success(t('serviceCenter.detail.metaSaved'))
    } else {
      await updateMutation.mutateAsync({ id: service.value.id, input: payload.input })
      messageStore.success(t('serviceCenter.detail.settingsSaved'))
    }
  } catch (err) {
    settingsErrors.value = err?.fieldErrors && typeof err.fieldErrors === 'object' ? { ...err.fieldErrors } : {}
    settingsSubmitError.value = err?.message || ''
  } finally {
    savingSettings.value = false
  }
}

function openDeleteModal() {
  deleteError.value = ''
  deleteOpen.value = true
}

function closeDeleteModal() {
  deleteOpen.value = false
  deleteError.value = ''
}

async function confirmDelete() {
  if (!service.value) return
  deleteError.value = ''
  try {
    const result = await deleteMutation.mutateAsync(service.value.id)
    messageStore.success(t('serviceCenter.delete.startedToast'))
    closeDeleteModal()
    if (!result?.service || result.service.status !== 'deleting') {
      router.push({ name: 'services' })
    }
  } catch (err) {
    deleteError.value = err?.message || t('common.requestFailed')
  }
}
</script>

<style scoped>
.service-detail-page {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-4);
  min-width: 0;
}

.service-detail-page__back {
  color: var(--color-text-tertiary);
  text-decoration: none;
}

.service-detail-page__back:hover {
  color: var(--color-text-primary);
}

.service-detail-page__panel {
  min-width: 0;
}

.service-detail-page__logs {
  display: grid;
  gap: var(--space-3);
  min-width: 0;
}

.service-detail-page__logs-head {
  display: flex;
  justify-content: flex-end;
}
</style>
