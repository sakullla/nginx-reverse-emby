<template>
  <div class="service-detail-page" data-testid="service-detail-page">
    <PageHeader :title="pageTitle" compact>
      <template #leading>
        <RouterLink
          class="service-detail-page__back"
          :to="listLocation"
          :aria-label="t('serviceShell.backToList')"
          :title="t('serviceShell.backToList')"
          data-testid="service-detail-back"
          @click.capture="returnToList"
        >
          <span class="i-ph-arrow-left" aria-hidden="true"></span>
        </RouterLink>
      </template>

      <template v-if="service" #badge>
        <ServiceStatusBadge :service="service" :show-cutover="activeTab !== 'overview'" data-testid="detail-status" />
      </template>

      <template v-if="service" #meta>
        <span class="service-detail-page__address">
          <CopyField
            v-if="access.copy"
            :value="access.copy"
            :label="t('serviceCenter.fields.entryAddress')"
            inline
            mono
            data-testid="detail-entry-copy"
          />
          <span v-else-if="service.kind === 'port'">
            {{ access.display }}
            <RouterLink
              v-if="service.entry_agent_id"
              :to="serviceAgentRoute(service, service.entry_agent_id)"
              data-testid="detail-open-entry-node"
            >{{ t('serviceCenter.healthStrip.openNode') }}</RouterLink>
          </span>
          <a
            v-if="openHref"
            class="service-detail-page__open"
            :href="openHref"
            target="_blank"
            rel="noopener noreferrer"
            data-testid="detail-open-entry"
          >
            {{ t('serviceCenter.actions.open') }}
            <span class="i-ph-arrow-square-out" aria-hidden="true"></span>
          </a>
        </span>
      </template>

      <template v-if="service" #actions>
        <BaseSwitch
          v-if="service.status !== 'deleting'"
          class="service-detail-page__enable"
          :model-value="service.enabled === true"
          :label="service.enabled === true ? t('serviceCenter.detail.enabledLabel') : t('serviceCenter.detail.disabledLabel')"
          size="sm"
          :disabled="patchMutation.isPending.value"
          :aria-label="t('serviceCenter.actions.toggleEnabled', { name: pageTitle })"
          data-testid="detail-enable-switch"
          @update:model-value="handleToggleEnabled"
        />
        <BaseButton
          v-if="service.status !== 'deleting' && activeTab !== 'settings'"
          variant="primary"
          size="sm"
          data-testid="detail-edit-btn"
          :aria-label="t('serviceCenter.actions.editConfig')"
          @click="openEditDrawer"
        >
          <span class="i-ph-pencil-simple" aria-hidden="true"></span>
          <span class="service-detail-page__edit-long">{{ t('serviceCenter.actions.editConfig') }}</span>
          <span class="service-detail-page__edit-short">{{ t('serviceCenter.actions.edit') }}</span>
        </BaseButton>
        <span data-testid="detail-more-menu">
          <BaseMenu
            :items="moreItems"
            variant="icon"
            :aria-label="t('serviceCenter.actions.more')"
            align="end"
            @select="handleMoreSelect"
          />
        </span>
      </template>
    </PageHeader>

    <ErrorState
      v-if="serviceQuery.isError.value"
      :title="isNotFound ? t('serviceCenter.detail.notFoundTitle') : t('serviceCenter.detail.loadErrorTitle')"
      :message="isForbidden ? t('serviceCenter.guide.noAccess') : isNotFound ? t('serviceCenter.detail.notFoundDesc') : (serviceQuery.error.value?.message || '')"
      :retry-label="t('serviceCenter.actions.retry')"
      data-testid="detail-error-state"
      @retry="serviceQuery.refetch"
    >
      <template #action>
        <BaseButton
          variant="secondary"
          size="sm"
          :to="listLocation"
          data-testid="detail-error-back-btn"
        >
          {{ t('serviceShell.backToList') }}
        </BaseButton>
        <BaseButton
          v-if="!isNotFound && !isForbidden"
          variant="primary"
          size="sm"
          data-testid="detail-error-retry-btn"
          @click="serviceQuery.refetch()"
        >
          {{ t('serviceCenter.actions.retry') }}
        </BaseButton>
      </template>
    </ErrorState>

    <template v-else>
      <div v-if="service && timeContext.alert_at" class="service-detail-page__alert" data-testid="detail-alert-context">
        <span>{{ t('serviceCenter.guide.eventTime', { time: formatServiceTimestamp(timeContext.alert_at, locale) }) }}</span>
        <span v-if="service.updated_at">{{ t('serviceCenter.guide.changedAt', { time: formatServiceTimestamp(service.updated_at, locale) }) }}</span>
        <RouterLink :to="{ path: '/logs', query: linkedQuery }">{{ t('serviceCenter.guide.alertLogs') }}</RouterLink>
      </div>
      <BaseTabs
        class="service-detail-page__tabs"
        page-navigation
        :model-value="activeTab"
        :tabs="tabs"
        :aria-label="t('serviceShell.detail.tabsAria')"
        data-testid="service-detail-tabs"
        @update:model-value="setTab"
      />

      <div
        :id="`tab-panel-${activeTab}`"
        role="tabpanel"
        :aria-label="t(`serviceCenter.detail.tabs.${activeTab}`)"
        class="service-detail-page__panel"
        :class="{ 'service-detail-page__stack': activeTab === 'diagnostics' }"
        :data-testid="activeTab === 'diagnostics' ? 'service-diagnostics-panel' : undefined"
      >
        <SkeletonList v-if="!service && serviceQuery.isFetching.value" :rows="3" />

        <template v-else-if="service">
          <div v-if="activeTab === 'overview'" class="service-detail-page__stack">
            <ServiceOverviewTab
              :key="service.id"
              :time-context="timeContext"
              :service="service"
              :traffic-stats-enabled="trafficStatsEnabled"
              @open-tab="setTab"
              @edit="openEditDrawer"
              @show-check="showHealthCheck"
              @monitoring="monitoringRef?.focusReport()"
              :agents="agents"
              :alert-channels="alertChannels"
              :retrying="retryMutation.isPending.value"
              :completing-cutover="completeCutoverMutation.isPending.value"
              :cancelling-cutover="cancelCutoverMutation.isPending.value"
              @retry="handleRetry"
              @complete-cutover="handleCompleteCutover"
              @cancel-cutover="handleCancelCutover"
              @check="runDiagnosticsFromMenu"
              @refresh="serviceQuery.refetch()"
            >
              <template #monitoring>
                <ServiceMonitoring
                  ref="monitoringRef"
                  :service="service"
                  :refreshing="serviceQuery.isFetching.value"
                  @refresh="serviceQuery.refetch()"
                />
              </template>
            </ServiceOverviewTab>
          </div>

          <!-- Settings (?tab=settings): unified ServiceWorkbenchForm + danger zone -->
          <div v-else-if="activeTab === 'settings'" class="service-detail-page__stack">
            <ServiceSettingsEditor
              ref="settingsEditorRef"
              mode="edit"
              :service="service"
              :egress-profiles="egressProfiles"
              :errors="settingsErrors"
              :loading="savingSettings"
              :submit-error="settingsSubmitError"
              @save="handleSaveSettings"
              @reset="clearSettingsErrors"
            />
            <SectionCard
              v-if="service.status !== 'deleting'"
              :title="t('serviceCenter.detail.dangerTitle')"
              :description="t('serviceCenter.detail.dangerDesc')"
              heading-tag="h3"
              class="service-detail-page__danger"
              data-testid="detail-danger-zone"
            >
              <template #actions>
                <BaseButton
                  variant="danger-soft"
                  size="sm"
                  data-testid="detail-delete-btn"
                  @click="openDeleteModal"
                >
                  {{ t('serviceCenter.actions.delete') }}
                </BaseButton>
              </template>
            </SectionCard>
          </div>

          <ServiceHistory
            v-else-if="activeTab === 'history'"
            :service="service"
            :retrying="retryMutation.isPending.value"
            @refresh="serviceQuery.refetch()"
            @retry="handleRetry"
          />
          <!-- Activity: traffic and access logs -->
          <div v-else-if="activeTab === 'activity'" class="service-detail-page__stack" data-testid="service-activity-tab">
            <SectionCard padding="md">
              <ServiceTrafficTab
                :service="service"
                :agents="agents"
                :traffic-stats-enabled="trafficStatsEnabled"
              />
            </SectionCard>

            <SectionCard
              :title="t('serviceCenter.detail.logsTitle')"
              heading-tag="h3"
              class="service-detail-page__logs-card"
              data-testid="service-logs-tab"
            >
              <template #actions>
                <BaseButton
                  variant="ghost"
                  size="sm"
                  :to="{ path: '/logs', query: linkedQuery }"
                  data-testid="detail-open-full-logs"
                >
                  {{ t('serviceCenter.detail.logsOpenFull') }}
                </BaseButton>
                <BaseButton
                  variant="ghost"
                  size="sm"
                  :to="{ path: '/notifications', query: linkedQuery }"
                  data-testid="detail-open-alerts"
                >
                  {{ t('serviceCenter.links.viewAlerts') }}
                </BaseButton>
                <BaseButton
                  variant="ghost"
                  size="sm"
                  :to="{ path: '/settings', query: { tab: 'mcp' } }"
                  data-testid="detail-open-mcp"
                >
                  {{ t('serviceCenter.links.openMcp') }}
                </BaseButton>
              </template>
              <AccessLogsPanel
                :initial-time="timeContext"
                v-model:agent-id="logsAgentId"
                :service-id="service.id"
                :service="service"
                :agents="agents"
                embedded
                manage-drawer
              />
            </SectionCard>
          </div>

          <!-- Keep an in-flight probe and its result only for this service revision. -->
          <KeepAlive :key="diagnosticContext">
            <SectionCard v-if="activeTab === 'diagnostics'" padding="md">
              <ServiceDiagnosticsTab
                ref="diagnosticsRef"
                :service="service"
                :agents="agents"
                @edit-service="openEditDrawer"
                @refresh="serviceQuery.refetch()"
              />
            </SectionCard>
          </KeepAlive>
          <template v-if="activeTab === 'diagnostics'">
            <ServiceMonitoring :service="service" :refreshing="serviceQuery.isFetching.value" @refresh="serviceQuery.refetch()" />
            <ServiceHealthPanel
              ref="healthPanelRef"
              :service="service"
              :agents="agents"
              :patching-client-check="patchingClientCheck"
              @update-client-check="handleUpdateClientCheck"
            >
              <template #after-sync>
                <ServiceResourcesTab
                  :time-context="timeContext"
                  :service="service"
                  :agents="agents"
                  :egress-profiles="egressProfiles"
                  :default-open="openedFromLegacyResources"
                />
              </template>
            </ServiceHealthPanel>
          </template>
        </template>
      </div>
    </template>

    <!-- Unified Slide-Over Workbench Drawer for Edit & Clone -->
    <ServiceWorkbenchDrawer
      v-if="workbenchMounted"
      v-model="workbenchOpen"
      :mode="workbenchMode"
      :service="service"
      :egress-profiles="egressProfiles"
      :focus-field="workbenchFocusField"
    />

    <ServiceActionPreview ref="actionPreview" />
    <ServiceDeleteModal
      :services="deleteOpen ? [deletingService] : null"
      :agents="agents"
      :submitting="deleteMutation.isPending.value"
      :error="deleteError"
      @cancel="closeDeleteModal"
      @confirm="confirmDelete"
    />

    <ConfirmDialog
      v-model="leaveConfirmOpen"
      :title="t('serviceWizard.workbench.discardTitle')"
      :message="t('serviceWizard.workbench.discardBody')"
      :confirm-text="t('serviceWizard.exitLeave')"
      :cancel-text="t('serviceWizard.exitStay')"
      tone="danger"
      data-test="detail-settings-leave-dialog"
      @confirm="resolveLeaveSettings(true)"
      @cancel="resolveLeaveSettings(false)"
    />
  </div>
</template>

<script setup>
import { computed, defineAsyncComponent, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import { useQuery } from '@tanstack/vue-query'
import { fetchAlertChannels } from '../../api/alerts.js'
import { useAuthState } from '../../context/useAuthState'
import {
  BaseButton,
  BaseMenu,
  BaseSwitch,
  BaseTabs,
  ConfirmDialog,
  CopyField,
  ErrorState,
  PageHeader,
  SectionCard,
  SkeletonList
} from '../../components/base'
import { ServiceSettingsEditor } from '../../components/service/editor'
import ServiceDeleteModal from '../../components/service/list/ServiceDeleteModal.vue'
import ServiceStatusBadge from '../../components/service/list/ServiceStatusBadge.vue'
import {
  safeHttpHref,
  serviceCanDiagnose,
  serviceCanRetry,
  serviceDisplayName,
  serviceClientAddress,
  serviceAgentRoute,
  formatServiceTimestamp
} from '../../components/service/list/servicePresenter.js'

const ServiceWorkbenchDrawer = defineAsyncComponent(() => import('../../components/service/workbench/ServiceWorkbenchDrawer.vue'))
import {
  ServiceDiagnosticsTab,
  ServiceHealthPanel,
  ServiceOverviewTab,
  ServiceResourcesTab,
  ServiceTrafficTab
} from '../../components/service/detail'
import { AccessLogsPanel } from '../../components/logs'
import {
  useCancelServiceCutover,
  useCompleteServiceCutover,
  useDeleteService,
  usePatchService,
  useRetryService,
  useService,
  useUpdateService
} from '../../hooks/useServices.js'
import { serviceTimeContext } from '../../components/service/detail/serviceContext.js'
import { serviceIssues } from '../../components/service/detail/serviceHealth.js'
import { agentsFromServices, mergeAgentLists, useAgentLookup } from '../../components/service/serviceAgents.js'
import { useEgressProfiles } from '../../hooks/useEgressProfiles.js'
import { useSystemInfo } from '../../hooks/useSystemInfo.js'
import { messageStore } from '../../stores/messages.js'
import { useI18n } from '../../i18n'

import ServiceActionPreview from '../../components/service/editor/ServiceActionPreview.vue'
import ServiceMonitoring from '../../components/service/detail/ServiceMonitoring.vue'
import ServiceHistory from '../../components/service/detail/ServiceHistory.vue'
import { writeOptions, serviceActionInput, protectionError } from '../../components/service/editor/serviceChanges'
const actionPreview = ref(null)
const deletingService = ref(null)

const VALID_TABS = ['overview', 'settings', 'activity', 'diagnostics', 'history']
// Bookmarks from the former six-tab layout.
const LEGACY_TABS = { traffic: 'activity', logs: 'activity', resources: 'diagnostics' }

const { t, locale } = useI18n()
const route = useRoute()
const router = useRouter()

// Only use history for a same-panel list entry. A bookmark or a dashboard
// visit always has a safe fallback without sending the user off the panel.
const previous = window.history.state?.back
const fromList = typeof previous === 'string' && /^\/services(?:\?|$)/.test(previous)
const listLocation = fromList ? previous : { name: 'services' }

function returnToList(event) {
  if (!fromList || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey || event.button > 0) return
  event.preventDefault()
  router.back()
}

const serviceId = computed(() => String(route.params?.id || '').trim())

const timeContext = computed(() => serviceTimeContext(route.query))
const linkedQuery = computed(() => ({ service_id: serviceId.value, ...timeContext.value }))

function readRawTabFromQuery() {
  return Array.isArray(route.query?.tab) ? route.query.tab[0] : route.query?.tab
}

function normalizeTab(raw) {
  const value = LEGACY_TABS[raw] || raw
  return VALID_TABS.includes(value) ? value : 'overview'
}

function readTabFromQuery() {
  return normalizeTab(readRawTabFromQuery())
}

const activeTab = ref(readTabFromQuery())
const monitoringRef = ref(null)
const healthPanelRef = ref(null)
const openedFromLegacyResources = ref(readRawTabFromQuery() === 'resources')
const settingsEditorRef = ref(null)
const settingsErrors = ref({})
const settingsSubmitError = ref('')

function clearSettingsErrors() {
  settingsErrors.value = {}
  settingsSubmitError.value = ''
}

const hasUnsavedSettings = computed(() => (
  activeTab.value === 'settings' && Boolean(settingsEditorRef.value?.diff?.hasChanges)
))

// ---- Unsaved settings leave guard ----

const leaveConfirmOpen = ref(false)
let leaveResolver = null
let leavePromise = null
let removeRouterGuard = null
let bypassLeaveGuard = false

function askLeaveSettings() {
  if (leavePromise) return leavePromise
  leaveConfirmOpen.value = true
  leavePromise = new Promise((resolve) => {
    leaveResolver = resolve
  })
  return leavePromise
}

function resolveLeaveSettings(leave) {
  leaveConfirmOpen.value = false
  const resolve = leaveResolver
  leaveResolver = null
  leavePromise = null
  resolve?.(leave)
}

async function confirmLeaveSettings() {
  if (bypassLeaveGuard || !hasUnsavedSettings.value) return true
  return askLeaveSettings()
}

function onBeforeUnload(event) {
  if (bypassLeaveGuard || !hasUnsavedSettings.value) return
  event.preventDefault()
  event.returnValue = ''
}

onMounted(() => {
  if (typeof router?.beforeEach === 'function') {
    removeRouterGuard = router.beforeEach((to, from) => {
      if (bypassLeaveGuard || !hasUnsavedSettings.value) return true
      const sameRoute = to.name && from.name
        ? to.name === from.name
        : to.path === from.path
      const sameService = sameRoute
        && String(to.params?.id || '') === String(from.params?.id || '')
      const toRawTab = Array.isArray(to.query?.tab) ? to.query.tab[0] : to.query?.tab
      if (sameService && normalizeTab(toRawTab) === 'settings') return true
      return askLeaveSettings()
    })
  }
  if (typeof window !== 'undefined') window.addEventListener('beforeunload', onBeforeUnload)
})

onBeforeUnmount(() => {
  removeRouterGuard?.()
  resolveLeaveSettings(false)
  if (typeof window !== 'undefined') window.removeEventListener('beforeunload', onBeforeUnload)
})

watch(
  () => route.query?.tab,
  () => {
    const raw = readRawTabFromQuery()
    const next = normalizeTab(raw)
    if (raw === 'resources') openedFromLegacyResources.value = true
    else if (next !== 'diagnostics') openedFromLegacyResources.value = false
    if (next !== activeTab.value) {
      if (activeTab.value === 'settings') clearSettingsErrors()
      activeTab.value = next
    }
  }
)

watch(serviceId, () => {
  workbenchOpen.value = false
  bypassLeaveGuard = false
  clearSettingsErrors()
})

const autoRunDiagnostics = computed(() => {
  const run = Array.isArray(route.query?.run) ? route.query.run[0] : route.query?.run
  return activeTab.value === 'diagnostics' && run === '1'
})

const issues = computed(() => serviceIssues(service.value))
const diagnosticsIssueCount = computed(() => issues.value.length)
const hasDiagnosticsDanger = computed(() => issues.value.some(issue => issue.state === 'failed'))

const tabs = computed(() => VALID_TABS.map((id) => {
  const tab = {
    id,
    label: t(`serviceCenter.detail.tabs.${id}`)
  }
  if (['activity', 'diagnostics', 'history'].includes(id)) {
    tab.shortLabel = t(`serviceCenter.detail.compactTabs.${id}`)
  }
  if (id === 'diagnostics' && diagnosticsIssueCount.value > 0) {
    tab.badge = diagnosticsIssueCount.value
    tab.badgeTone = hasDiagnosticsDanger.value ? 'danger' : 'warning'
  } else if (id === 'settings' && hasUnsavedSettings.value) {
    tab.badge = '•'
    tab.badgeTone = 'primary'
  }
  return tab
}))

async function setTab(next) {
  const target = normalizeTab(next)
  if (target === activeTab.value) return
  if (activeTab.value === 'settings') {
    const allowed = await confirmLeaveSettings()
    if (!allowed) return
    clearSettingsErrors()
  }
  activeTab.value = target
  if (target !== 'diagnostics') openedFromLegacyResources.value = false
  const query = { ...route.query }
  if (target === 'overview') delete query.tab
  else query.tab = target
  if (target !== 'diagnostics') {
    delete query.run
    delete query.check
  }
  router.replace({ query })
}

// Queries
const { hasToken } = useAuthState()
const serviceQuery = useService(serviceId)
const egressProfilesQuery = useEgressProfiles()
const systemInfoQuery = useSystemInfo()

const service = computed(() => serviceQuery.data.value || null)
const alertChannelsQuery = useQuery({
  queryKey: ['alert-channels', 'service-overview'],
  queryFn: async () => {
    try {
      const list = await fetchAlertChannels()
      return { available: true, channels: Array.isArray(list) ? list : [] }
    } catch {
      return { available: false, channels: [] }
    }
  },
  enabled: computed(() => activeTab.value === 'overview' && hasToken.value && Boolean(service.value)),
  staleTime: 60_000,
  retry: false
})
const alertChannels = computed(() => (
  alertChannelsQuery.data.value?.available ? alertChannelsQuery.data.value.channels : null
))
// Node facts come from the service payload (node names and states) plus one
// /agents/options?ids lookup for the entry and service node (public host for
// the connectivity command); no full /agents, /services?all or listener lists.
const agentLookup = useAgentLookup(computed(() => [service.value?.entry_agent_id, service.value?.service_agent_id]))
const agents = computed(() => mergeAgentLists(agentsFromServices(service.value), agentLookup.agents.value))
const egressProfiles = computed(() => (Array.isArray(egressProfilesQuery.data.value) ? egressProfilesQuery.data.value : []))
const trafficStatsEnabled = computed(() => systemInfoQuery.data.value?.traffic_stats_enabled !== false)
const isForbidden = computed(() => serviceQuery.error.value?.status === 403 || serviceQuery.error.value?.forbidden === true)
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
const access = computed(() => serviceClientAddress(service.value || {}, agents.value, t))
const openHref = computed(() => (service.value?.kind === 'web' ? safeHttpHref(service.value?.entry?.frontend_url) : ''))
const canRetry = computed(() => serviceCanRetry(service.value))

// Unified Workbench Drawer (edit & clone)
const workbenchMounted = ref(false)
const workbenchOpen = ref(false)
const workbenchMode = ref('edit')
const workbenchFocusField = ref('')

watch(workbenchOpen, (open) => {
  if (!open) workbenchFocusField.value = ''
})

function openEditDrawer(payload = null) {
  if (!service.value || service.value.status === 'deleting') return
  workbenchMounted.value = true
  workbenchMode.value = 'edit'
  workbenchFocusField.value = typeof payload?.field === 'string' ? payload.field.trim() : ''
  workbenchOpen.value = true
}

function openCloneDrawer() {
  if (!service.value || service.value.status === 'deleting') return
  workbenchMounted.value = true
  workbenchMode.value = 'clone'
  workbenchFocusField.value = ''
  workbenchOpen.value = true
}

const moreItems = computed(() => {
  const items = []
  items.push({
    id: 'clone',
    label: t('serviceCenter.actions.clone'),
    disabled: service.value?.status === 'deleting'
  })
  if (canRetry.value) items.push({ id: 'retry', label: t('serviceCenter.actions.retry') })
  if (serviceCanDiagnose(service.value)) items.push({
    id: 'diagnose',
    label: t('serviceCenter.actions.runDiagnostics')
  })
  items.push({
    id: 'delete',
    label: t('serviceCenter.actions.delete'),
    danger: true,
    separatorBefore: true,
    disabled: service.value?.status === 'deleting'
  })
  return items
})

function handleMoreSelect(item) {
  const id = typeof item === 'string' ? item : item?.id
  if (id === 'clone') openCloneDrawer()
  else if (id === 'retry') handleRetry()
  else if (id === 'diagnose') runDiagnosticsFromMenu()
  else if (id === 'delete') openDeleteModal()
}

const diagnosticsRef = ref(null)
const diagnosticContext = computed(() => {
  const current = service.value
  return [current?.id, current?.revision, current?.enabled, current?.status === 'deleting'].join('/')
})

// Consume a deep link once. Returning to this tab must not dispatch another probe.
watch([autoRunDiagnostics, diagnosticsRef], ([requested, panel]) => {
  if (!requested || !panel) return
  const query = { ...route.query }
  delete query.run
  delete query.check
  router.replace({ query })
  panel.runDiagnostics()
}, { flush: 'post' })

// Opening a manual access check must never run a probe or record a result.
watch([() => route.query?.check, healthPanelRef], async ([check, panel]) => {
  if (check !== 'client' || activeTab.value !== 'diagnostics' || !panel || autoRunDiagnostics.value) return
  const query = { ...route.query }
  delete query.check
  await router.replace({ query })
  if (panel === healthPanelRef.value && activeTab.value === 'diagnostics') await panel.focusSection('client')
}, { flush: 'post' })

async function showHealthCheck(target) {
  await setTab('diagnostics')
  await healthPanelRef.value?.focusSection(target)
}

async function runDiagnosticsFromMenu() {
  if (activeTab.value === 'diagnostics' && diagnosticsRef.value) {
    await diagnosticsRef.value.runDiagnostics()
    return
  }
  if (activeTab.value === 'settings') {
    const allowed = await confirmLeaveSettings()
    if (!allowed) return
    clearSettingsErrors()
  }
  activeTab.value = 'diagnostics'
  router.replace({ query: { ...route.query, tab: 'diagnostics', run: '1' } })
}

// Mutations
const patchMutation = usePatchService({ notify: false })
const updateMutation = useUpdateService({ notify: false })
const retryMutation = useRetryService()
const completeCutoverMutation = useCompleteServiceCutover()
const cancelCutoverMutation = useCancelServiceCutover()
const deleteMutation = useDeleteService({ notify: false })

const savingSettings = ref(false)
const patchingClientCheck = ref(false)
const deleteOpen = ref(false)
const deleteError = ref('')

async function handleToggleEnabled(enabled) {
  if (!service.value) return
  try {
    const target = service.value
    const token = await actionPreview.value.review(target, enabled ? 'enable' : 'disable')
    if (token === null) return
    await patchMutation.mutateAsync({ id: target.id, patch: { enabled }, ...writeOptions(target, token) })
  } catch (err) {
    messageStore.error(err, t('serviceCenter.detail.loadErrorTitle'))
  }
}

async function handleRetry() {
  if (!service.value) return
  const target = service.value
  const token = await actionPreview.value.review(target, 'retry')
  if (token !== null) await retryMutation.mutateAsync(serviceActionInput(target, token))
}

async function handleCompleteCutover() {
  if (!service.value) return
  const target = service.value
  const token = await actionPreview.value.review(target, 'cutover/complete')
  if (token !== null) await completeCutoverMutation.mutateAsync(serviceActionInput(target, token))
}

async function handleCancelCutover() {
  if (!service.value) return
  const target = service.value
  const token = await actionPreview.value.review(target, 'cutover/cancel')
  if (token !== null) await cancelCutoverMutation.mutateAsync(serviceActionInput(target, token))
}

async function handleUpdateClientCheck(clientCheck) {
  if (!service.value) return
  patchingClientCheck.value = true
  try {
    await patchMutation.mutateAsync({
      id: service.value.id,
      ...writeOptions(service.value),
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
    const options = writeOptions({ version: payload.version }, payload.planToken)
    let saved
    if (payload.isMetaOnly && payload.patch) {
      saved = await patchMutation.mutateAsync({ id: service.value.id, patch: payload.patch, ...options })
      messageStore.success(t('serviceCenter.detail.metaSaved'))
    } else {
      saved = await updateMutation.mutateAsync({ id: service.value.id, input: payload.input, ...options })
      messageStore.success(t('serviceCenter.detail.settingsSaved'))
    }
    settingsEditorRef.value?.acceptSaved?.(saved?.service)
  } catch (err) {
    settingsErrors.value = err?.fieldErrors && typeof err.fieldErrors === 'object' ? { ...err.fieldErrors } : {}
    settingsSubmitError.value = err?.conflict
      ? protectionError(err, locale.value === 'en-US') + (locale.value === 'en-US' ? ' Reopen Save to compare.' : ' 再次点击保存可比较草稿。')
      : err?.message || ''
  } finally {
    savingSettings.value = false
  }
}

function openDeleteModal() {
  deletingService.value = service.value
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
    const result = await deleteMutation.mutateAsync(serviceActionInput(deletingService.value))
    messageStore.success(t('serviceCenter.delete.startedToast'))
    closeDeleteModal()
    if (!result?.service || result.service.status !== 'deleting') {
      bypassLeaveGuard = true
      router.push({ name: 'services' })
    }
  } catch (err) {
    deleteError.value = err?.message || t('common.failed')
  }
}
</script>

<style scoped>
.service-detail-page__alert {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-2) var(--space-4);
  font-size: var(--text-sm);
  color: var(--color-text-secondary);
}

.service-detail-page__alert a {
  color: var(--color-primary);
  text-decoration: underline;
}

.service-detail-page {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-4);
  min-width: 0;
}

.service-detail-page__back {
  display: inline-grid;
  place-items: center;
  width: 2.25rem;
  height: 2.25rem;
  margin-left: calc(-1 * var(--space-2));
  border-radius: var(--radius-control);
  color: var(--color-text-secondary);
  text-decoration: none;
  font-size: var(--text-lg);
  transition: background-color var(--duration-fast) var(--ease-default), color var(--duration-fast) var(--ease-default);
}

.service-detail-page__back:hover {
  background: var(--color-bg-hover);
  color: var(--color-text-primary);
}

.service-detail-page__address {
  overflow-wrap: anywhere;
  display: inline-flex;
  align-items: center;
  gap: var(--space-2);
  min-width: 0;
  max-width: 100%;
  font-variant-numeric: tabular-nums;
}

.service-detail-page__address :deep(.copy-field) {
  min-width: 0;
  max-width: 100%;
}

.service-detail-page__address > span > a {
  display: inline-flex;
  margin-inline-start: var(--space-1);
  color: var(--color-primary);
  padding-block: var(--space-1-5);
}

.service-detail-page__open {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1);
  padding: 2px var(--space-2);
  flex-shrink: 0;
  min-height: 1.75rem;
  border-radius: var(--radius-sm);
  background: transparent;
  color: var(--color-primary);
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
  text-decoration: none;
  transition: background-color var(--duration-fast) var(--ease-default);
}

.service-detail-page__open:hover {
  background: var(--color-primary-100);
}

.service-detail-page__panel,
.service-detail-page__stack {
  min-width: 0;
}

.service-detail-page__stack {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-4);
}

.service-detail-page__logs-card :deep(.section-block__header) {
  flex-wrap: wrap;
}

.service-detail-page__logs-card :deep(.section-block__actions) {
  max-width: 100%;
  min-width: 0;
  flex-shrink: 1;
  justify-content: flex-start;
}

.service-detail-page__edit-short { display: none; }

.service-detail-page :deep(.page-header) {
  row-gap: var(--space-2);
  margin-bottom: calc(-1 * var(--space-2));
}

.service-detail-page :deep(.page-header__main) { max-width: 100%; }
.service-detail-page :deep(.page-header__title-row) { flex-wrap: wrap; }
.service-detail-page :deep(.page-header__title) { max-width: calc(100% - 3rem); }
.service-detail-page :deep(.page-header__meta) { margin-top: 0; }

.service-detail-page__address :deep(.copy-field__value) {
  overflow-wrap: anywhere;
  white-space: normal;
  line-height: 1.5;
}

@media (min-height: 34rem) {
  .service-detail-page { --detail-tab-height: 2.875rem; }
  .service-detail-page__panel :deep(:is(button, input, select, textarea, a, summary, [tabindex])) {
    scroll-margin-block-start: var(--detail-tab-height);
  }
}

.service-detail-page__danger {
  align-items: start;
  border: 1px solid var(--color-danger-border);
  box-shadow: none;
}
.service-detail-page__danger :deep(.section-block__header) { align-items: center; }
.service-detail-page__danger :deep(.section-block__body:empty) { display: none; }

@media (max-width: 640px) {
  .service-detail-page { gap: var(--space-3); }
  .service-detail-page__stack { gap: var(--space-3); }
  .service-detail-page :deep(.page-header__actions) {
    flex: 1 1 100%;
    gap: var(--space-1-5);
    justify-content: flex-end;
  }

  .service-detail-page__enable { margin-right: auto; }
  .service-detail-page :deep(.page-header__title-row) { gap: var(--space-1-5) var(--space-2); }
  .service-detail-page__open { min-height: 2.25rem; }
  .service-detail-page__address { gap: 0; }
}

@media (max-width: 370px) {
  .service-detail-page__edit-long { display: none; }
  .service-detail-page__edit-short { display: inline; }
}
</style>
