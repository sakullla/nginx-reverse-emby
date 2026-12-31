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

      <template v-if="service && activeTab !== 'overview'" #badge>
        <ServiceStatusBadge :service="service" data-testid="detail-status" />
      </template>

      <template v-if="service" #meta>
        <ServiceClientAddress :service="service" :agents="agents" prefix="detail" />
      </template>

      <template v-if="service" #actions>
        <BaseButton
          v-if="canWrite && service.status !== 'deleting' && activeTab !== 'settings'"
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
        <span v-if="moreItems.length" data-testid="detail-more-menu">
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

    <p v-if="resolving" role="status">{{ t('common.loading') }}</p>
    <ErrorState
      v-else-if="!canRead || serviceQuery.isError.value"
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
      <div v-if="service && timeContext.since" class="service-detail-page__alert" data-testid="detail-alert-context">
        <span v-if="timeContext.alert_at">{{ t('serviceCenter.guide.eventTime', { time: formatServiceTimestamp(timeContext.alert_at, locale) }) }}</span>
        <span>{{ formatLogWindow(timeContext, locale) }}</span>
        <span v-if="timeContext.agent_id" data-testid="detail-event-node">{{ t('serviceCenter.guide.eventNode', { node: serviceNodeName(service, timeContext.agent_id, agents) }) }}</span>
        <span v-if="timeContext.alert_scope === 'service'" data-testid="detail-alert-scope">{{ t('serviceCenter.guide.chooseLogNode') }}</span>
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
              ref="overviewRef"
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
          <div v-else-if="activeTab === 'settings'" class="service-detail-page__stack service-detail-page__settings">
            <template v-if="!canWrite">
              <p role="status" data-testid="detail-readonly">{{ t('overview.readOnly') }}</p>
              <ServiceConfigSummary :service="service" />
            </template>
            <ServiceSettingsEditor
              v-else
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
              v-if="canWrite && service.status !== 'deleting'"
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
            :agents="agents"
            :egress-profiles="egressProfiles"
            :retrying="retryMutation.isPending.value"
            @refresh="serviceQuery.refetch()"
            @retry="handleRetry"
          />
          <!-- Activity: traffic and access logs -->
          <div v-else-if="activeTab === 'activity'" class="service-detail-page__stack" data-testid="service-activity-tab">
            <ServiceTrafficTab
              :service="service"
              :agents="agents"
              :traffic-stats-enabled="trafficStatsEnabled"
            />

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
            <ServiceDiagnosticsTab
              v-if="activeTab === 'diagnostics'"
              ref="diagnosticsRef"
              :service="service"
              :agents="agents"
              @edit-service="openEditDrawer"
              @refresh="serviceQuery.refetch()"
            />
          </KeepAlive>
          <template v-if="activeTab === 'diagnostics'">
            <ServiceMonitoring :service="service" :refreshing="serviceQuery.isFetching.value" @refresh="serviceQuery.refetch()" />
            <ServiceHealthPanel
              ref="healthPanelRef"
              :service="service"
              :agents="agents"
              :time-context="timeContext"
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
      v-if="canWrite && workbenchMounted && !blockedRead"
      v-model="workbenchOpen"
      :mode="workbenchMode"
      :service="service"
      :egress-profiles="egressProfiles"
      :focus-field="workbenchFocusField"
      @created="onCloneCreated"
    />

    <ServiceActionPreview v-if="canWrite && !blockedRead" ref="actionPreview" />
    <ServiceDeleteModal
      :services="canWrite && deleteOpen && !blockedRead ? [deletingService] : null"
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
import { serviceReadBlocked } from '../../api/serviceModel.js'
import { fetchAlertChannels } from '../../api/alerts.js'
import { useAuthState } from '../../context/useAuthState'
import {
  BaseButton,
  BaseMenu,
  BaseTabs,
  ConfirmDialog,
  ErrorState,
  PageHeader,
  SectionCard,
  SkeletonList
} from '../../components/base'
import ServiceClientAddress from '../../components/service/detail/ServiceClientAddress.vue'
import { ServiceSettingsEditor } from '../../components/service/editor'
import ServiceDeleteModal from '../../components/service/list/ServiceDeleteModal.vue'
import ServiceStatusBadge from '../../components/service/list/ServiceStatusBadge.vue'
import {
  serviceCanDiagnose,
  serviceCanRetry,
  serviceNodeName,
  serviceDisplayName,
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
import { formatLogWindow, logNodeId } from '../../components/logs/logScope.js'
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
import { serviceListLocation } from '../../components/service/list/useListReturn.js'
import { serviceTimeContext } from '../../components/service/detail/serviceContext.js'
import { serviceIssues } from '../../components/service/detail/serviceHealth.js'
import { agentsFromServices, mergeAgentLists, useAgentLookup } from '../../components/service/serviceAgents.js'
import { useEgressProfiles } from '../../hooks/useEgressProfiles.js'
import { useSystemInfo } from '../../hooks/useSystemInfo.js'
import { messageStore } from '../../stores/messages.js'
import { useI18n } from '../../i18n'
import { useResourceAccess } from '../../context/resourceAccess.js'

import { serviceToggleItem } from '../../components/service/list/useServiceListItem.js'
import ServiceActionPreview from '../../components/service/editor/ServiceActionPreview.vue'
import ServiceMonitoring from '../../components/service/detail/ServiceMonitoring.vue'
import ServiceConfigSummary from '../../components/service/detail/ServiceConfigSummary.vue'
import ServiceHistory from '../../components/service/detail/ServiceHistory.vue'
import { writeOptions, serviceActionInput } from '../../components/service/editor/serviceChanges'
const actionPreview = ref(null)
const deletingService = ref(null)

const TAB_ICONS = {
  overview: 'i-ph-squares-four',
  settings: 'i-ph-sliders-horizontal',
  activity: 'i-ph-chart-line',
  diagnostics: 'i-ph-stethoscope',
  history: 'i-ph-clock-counter-clockwise'
}
const VALID_TABS = Object.keys(TAB_ICONS)
// Bookmarks from the former six-tab layout.
const LEGACY_TABS = { traffic: 'activity', logs: 'activity', resources: 'diagnostics' }

const { t, locale } = useI18n()
const { canRead, canWrite, canAdmin, resolving } = useResourceAccess()
const route = useRoute()
const router = useRouter()

// Only use history for a same-panel list entry. A bookmark or a dashboard
// visit always has a safe fallback without sending the user off the panel.
const previous = window.history.state?.back
const fromList = typeof previous === 'string' && /^\/services(?:\?|$)/.test(previous)
const listLocation = computed(() => fromList ? previous : serviceListLocation(router, route) || { name: 'services' })

function returnToList(event) {
  if (!fromList || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey || event.button > 0) return
  event.preventDefault()
  router.back()
}

const serviceId = computed(() => String(route.params?.id || '').trim())

const timeContext = computed(() => {
  const time = serviceTimeContext(route.query)
  if (time.alert_scope === 'service') return time
  const agent = logNodeId(route.query?.agent_id)
  return agent ? { ...time, agent_id: agent } : time
})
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
const overviewRef = ref(null)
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
    iconClass: TAB_ICONS[id],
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
const serviceQuery = useService(serviceId, { enabled: canRead })
const egressProfilesQuery = useEgressProfiles()
const systemInfoQuery = useSystemInfo()

const blockedRead = computed(() => !canRead.value || serviceReadBlocked(serviceQuery.error.value))
const service = computed(() => blockedRead.value ? null : serviceQuery.data.value || null)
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
const agentLookup = useAgentLookup(computed(() => [service.value?.entry_agent_id, service.value?.service_agent_id, timeContext.value.agent_id].filter(Boolean)))
const agents = computed(() => mergeAgentLists(agentsFromServices(service.value), agentLookup.agents.value))
const egressProfiles = computed(() => (Array.isArray(egressProfilesQuery.data.value) ? egressProfilesQuery.data.value : []))
const trafficStatsEnabled = computed(() => systemInfoQuery.data.value?.traffic_stats_enabled !== false)
const readStatus = computed(() => Number(serviceQuery.error.value?.status ?? serviceQuery.error.value?.response?.status))
const isForbidden = computed(() => !canRead.value || [401, 403].includes(readStatus.value) || serviceQuery.error.value?.forbidden === true)
const isNotFound = computed(() => readStatus.value === 404 || serviceQuery.error.value?.notFound === true)

const logsAgentId = ref('')
watch(
  () => [service.value?.id, timeContext.value.alert_scope === 'service' ? '' : timeContext.value.agent_id || service.value?.entry_agent_id],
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
const canRetry = computed(() => serviceCanRetry(service.value))
defineExpose({ inlineServiceId: computed(() => service.value?.id && !serviceQuery.isError.value ? String(service.value.id) : '') })

// Unified Workbench Drawer (edit & clone)
const workbenchMounted = ref(false)
const workbenchOpen = ref(false)
const workbenchMode = ref('edit')
const workbenchFocusField = ref('')

watch(workbenchOpen, (open) => {
  if (!open) workbenchFocusField.value = ''
})

function openEditDrawer(payload = null) {
  if (!canWrite.value || !service.value || service.value.status === 'deleting') return
  workbenchMounted.value = true
  workbenchMode.value = 'edit'
  workbenchFocusField.value = typeof payload?.field === 'string' ? payload.field.trim() : ''
  workbenchOpen.value = true
}

function onCloneCreated({ service: created } = {}) {
  if (!created?.id) return
  // Keep the user's original filters. A short-lived publication entry is
  // shown even when the cloned service is outside the current results.
  if (fromList) router.back()
  else router.replace(listLocation.value)
}

function openCloneDrawer() {
  if (!canWrite.value || !service.value || service.value.status === 'deleting') return
  workbenchMounted.value = true
  workbenchMode.value = 'clone'
  workbenchFocusField.value = ''
  workbenchOpen.value = true
}

// The overview has its own buttons for alerts, diagnostics and (when something
// failed) retry; there the menu only lists what the page does not show.
const moreItems = computed(() => {
  const onOverview = activeTab.value === 'overview'
  const items = []
  items.push({
    id: 'clone',
    iconClass: 'i-ph-copy',
    label: t('serviceCenter.actions.clone'),
    disabled: service.value?.status === 'deleting'
  })
  if (canRetry.value && !(onOverview && overviewRef.value?.showsRetry)) items.push({ id: 'retry', iconClass: 'i-ph-arrow-clockwise', label: t('serviceCenter.actions.retry') })
  if (!onOverview) {
    if (serviceCanDiagnose(service.value)) items.push({
      id: 'diagnose',
      iconClass: 'i-ph-stethoscope',
      label: t('serviceCenter.actions.runDiagnostics')
    })
    items.push({ id: 'alerts', iconClass: 'i-ph-bell', label: t('serviceCenter.links.viewAlerts') })
  }
  items.push({ id: 'ai', iconClass: 'i-ph-sparkle', label: t('serviceCenter.links.openMcp') })
  if (service.value?.status !== 'deleting') items.push(serviceToggleItem(service.value, t, patchMutation.isPending.value))
  items.push({
    id: 'delete',
    iconClass: 'i-ph-trash',
    label: t('serviceCenter.actions.delete'),
    danger: true,
    disabled: service.value?.status === 'deleting'
  })
  return items.filter(item => {
    if (item.id === 'alerts') return true
    if (item.id === 'ai') return canAdmin.value
    return canWrite.value
  })
})

function handleMoreSelect(item) {
  const id = typeof item === 'string' ? item : item?.id
  if (!moreItems.value.some(item => item.id === id && !item.disabled)) return
  if (id === 'clone') openCloneDrawer()
  else if (id === 'retry') handleRetry()
  else if (id === 'diagnose') runDiagnosticsFromMenu()
  else if (id === 'alerts') router.push({ path: '/notifications', query: linkedQuery.value })
  else if (id === 'ai') router.push({ path: '/settings', query: { tab: 'mcp' } })
  else if (id === 'toggle-enabled') handleToggleEnabled(!service.value.enabled)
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
  if (canWrite.value) panel.runDiagnostics()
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
  if (!canWrite.value) return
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
watch([blockedRead, canWrite], ([blocked, allowed]) => {
  if (!blocked && allowed) return
  workbenchOpen.value = false
  workbenchMounted.value = false
  closeDeleteModal()
  deletingService.value = null
  clearSettingsErrors()
})
const deleteError = ref('')

async function handleToggleEnabled(enabled) {
  if (!canWrite.value || !service.value) return
  try {
    const target = service.value
    const token = await actionPreview.value.review(target, enabled ? 'enable' : 'disable')
    if (!canWrite.value || token === null) return
    await patchMutation.mutateAsync({ id: target.id, patch: { enabled }, ...writeOptions(target, token) })
  } catch (err) {
    messageStore.error(err, t('serviceCenter.detail.loadErrorTitle'))
  }
}

async function handleRetry() {
  if (!canWrite.value || !service.value) return
  const target = service.value
  const token = await actionPreview.value.review(target, 'retry')
  if (canWrite.value && token !== null) await retryMutation.mutateAsync(serviceActionInput(target, token))
}

async function handleCompleteCutover() {
  if (!canWrite.value || !service.value) return
  const target = service.value
  const token = await actionPreview.value.review(target, 'cutover/complete')
  if (canWrite.value && token !== null) await completeCutoverMutation.mutateAsync(serviceActionInput(target, token))
}

async function handleCancelCutover() {
  if (!canWrite.value || !service.value) return
  const target = service.value
  const token = await actionPreview.value.review(target, 'cutover/cancel')
  if (canWrite.value && token !== null) await cancelCutoverMutation.mutateAsync(serviceActionInput(target, token))
}

async function handleUpdateClientCheck(clientCheck) {
  if (!canWrite.value || !service.value) return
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
  if (!canWrite.value || !service.value) return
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
    if (err?.fieldErrors && typeof err.fieldErrors === 'object' && Object.keys(err.fieldErrors).length > 0) {
      settingsErrors.value = { ...err.fieldErrors }
      const firstField = err?.fields?.[0]?.field || Object.keys(settingsErrors.value)[0]
      if (firstField) settingsEditorRef.value?.jumpToField?.(firstField)
      settingsSubmitError.value = err?.message || ''
    } else if (err?.status === 409 || err?.conflict) {
      settingsErrors.value = {}
      settingsEditorRef.value?.openConflictReview?.()
    } else {
      settingsErrors.value = {}
      settingsSubmitError.value = err?.message || ''
    }
  } finally {
    savingSettings.value = false
  }
}

function openDeleteModal() {
  if (!canWrite.value) return
  deletingService.value = service.value
  deleteError.value = ''
  deleteOpen.value = true
}

function closeDeleteModal() {
  deleteOpen.value = false
  deleteError.value = ''
}

async function confirmDelete() {
  if (!canWrite.value || !service.value) return
  deleteError.value = ''
  try {
    const result = await deleteMutation.mutateAsync(serviceActionInput(deletingService.value))
    messageStore.success(t('serviceCenter.delete.startedToast'))
    closeDeleteModal()
    if (!result?.service || result.service.status !== 'deleting') {
      bypassLeaveGuard = true
      router.push(listLocation.value)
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

.service-detail-page__enable {
  display: inline-flex;
  align-items: center;
  gap: var(--space-2);
  margin-right: var(--space-2);
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
}

.service-detail-page__enable label {
  padding-block: var(--space-2);
  cursor: pointer;
}

.service-detail-page__panel,
.service-detail-page__stack {
  min-width: 0;
}

.service-detail-page__stack {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-5);
}

.service-detail-page__logs-card :deep(.section-block__header) {
  align-items: center;
  flex-wrap: nowrap;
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

@media (min-height: 34rem) {
  .service-detail-page { --detail-tab-height: 2.875rem; }
  .service-detail-page__panel :deep(:is(button, input, select, textarea, a, summary, [tabindex])) {
    scroll-margin-block-start: var(--detail-tab-height);
  }
}

.service-detail-page__settings {
  container: workbench-page / inline-size;
  max-width: 74rem;
}

@container workbench-page (width < 59rem) {
  .service-detail-page__settings > * {
    width: min(100%, 48rem);
  }
}

.service-detail-page__danger {
  padding-top: var(--space-4);
  border-top: 1px solid var(--color-border-subtle);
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
  .service-detail-page__enable label { padding-block: var(--space-3); }
}

@media (max-width: 370px) {
  .service-detail-page__edit-long { display: none; }
  .service-detail-page__edit-short { display: inline; }
}
</style>
