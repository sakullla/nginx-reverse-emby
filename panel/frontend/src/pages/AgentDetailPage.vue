<template>
  <ServiceReturnLink v-if="!denied && canRead" :agent-id="returnAgentId" />
  <div v-if="agent" class="agent-detail">
    <AgentDetailHeader
      :agent="agent"
      :sync-label="syncStatusLabel"
      :last-seen-text="lastSeenText"
      :ipv4="displayIPv4"
      :ipv6="displayIPv6"
      :ddns-badge="ddnsBadge"
      :refreshing="refreshing"
      @refresh="refreshDetail"
      @edit="canWrite && (editingAgent = agent)"
      @ddns="canWrite && (ddnsModalVisible = true)"
      @delete="canWrite && startDelete(agent)"
    />

    <OperationStatusList :agent-id="agentId" />

    <BaseCallout
      v-if="isAgentsError"
      tone="warning"
      compact
      inline-actions
      :title="t('agents.detail.overview.detailsStale')"
      data-testid="detail-stale"
    >
      <template #actions>
        <BaseButton size="sm" variant="secondary" :loading="isAgentsFetching" @click="retryAgents">{{ t('common.retry') }}</BaseButton>
      </template>
    </BaseCallout>

    <BaseCallout
      v-if="agentNeedsUpgrade"
      tone="warning"
      compact
      inline-actions
      data-testid="detail-needs-upgrade-banner"
    >
      <strong data-testid="detail-needs-upgrade-badge">{{ t('agents.upgrade.detailBannerTitle') }}</strong>
      <p>{{ t('agents.upgrade.detailBannerShort', { version: runningPackageVersion }) }}</p>
      <template #actions>
        <BaseButton variant="secondary" size="sm" data-testid="detail-upgrade-guide-btn" @click="upgradeGuideOpen = true">
          {{ t('agents.upgrade.openGuide') }}
        </BaseButton>
      </template>
    </BaseCallout>

    <BaseCallout
      v-if="syncStatusTone === 'warning' && activeTab !== 'system'"
      tone="warning"
      compact
      inline-actions
      data-testid="detail-sync-failed"
      :title="t('agents.detail.sync.failedTitle')"
    >
      <p v-if="agent.last_apply_message" class="agent-detail__wrap">{{ agent.last_apply_message }}</p>
      <template #actions>
        <BaseButton variant="secondary" size="sm" data-testid="detail-sync-failed-view" @click="setTab('system')">
          {{ t('agents.detail.sync.viewEvents') }}
        </BaseButton>
      </template>
    </BaseCallout>

    <BaseTabs
      v-model="activeTab"
      class="agent-detail__tabs"
      page-navigation
      :tabs="tabs"
      :aria-label="t('agents.detail.tabs.aria')"
      data-testid="detail-tabs"
    />

    <div :id="`tab-panel-${activeTab}`" class="agent-detail__panel" role="tabpanel" :aria-label="activeTabLabel">
      <AgentDetailOverviewTab
        v-if="activeTab === 'overview'"
        :agent="agent"
        :version="runningPackageVersion"
        :package-status="runningPackageStatus || ''"
        :sync-tone="syncStatusTone"
        :sync-label="syncStatusLabel"
        :last-seen-text="seenValue"
        :metrics="agentMetricsData"
        :metrics-error="metricsLoadError"
        :metrics-retrying="metricsRetrying"
        :show-offline-panel="showOfflinePanel"
        :offline-title="offlineTitle"
        :traffic="traffic"
        :resource-states="resources"
        @retry-resource="retryResource"
        @open-management="openTrafficManagement"
        :service-count="agentServices.length"
        :web-count="webServicesCount"
        :port-count="portServicesCount"
        :certificate-count="certificates.length"
        :listener-count="relayListeners.length"
        @retry-metrics="retryAgentStats"
        @open-tab="setTab"
        @open-related="openRelatedSection"
      />
      <AgentDetailRelatedTab
        v-else-if="activeTab === 'related'"
        :agent-id="String(agentId)"
        :resource-states="resources"
        @retry-resource="retryResource"
        :services="agentServices"
        :certificates="certificates"
        :listeners="relayListeners"
        @navigate="(to) => router.push(to)"
      />
      <AgentDetailTrafficTab
        ref="trafficPanel"
        v-else-if="activeTab === 'traffic'"
        :key="agentId"
        :agent-id="String(agentId)"
        :local="agent.is_local"
        :traffic="traffic"
        :refresh-key="agentStatsRefreshKey"
      />
      <AgentDetailSystemTab
        v-else-if="activeTab === 'system'"
        :agent="agent"
        :agent-id="String(agentId)"
        :version="runningPackageVersion"
        :running-sha="runningPackageSha"
        :package-status="runningPackageStatus || ''"
        :ipv4="displayIPv4"
        :ipv6="displayIPv6"
        :ddns-badge="ddnsBadge"
        :sync-tone="syncStatusTone"
        :sync-label="syncStatusLabel"
        @ddns="canWrite && (ddnsModalVisible = true)"
      />
    </div>

    <AgentUpgradeGuideModal v-model="upgradeGuideOpen" :agent="agent" />

    <ConfirmDialog
      v-model="discardPolicy"
      :title="t('agents.detail.traffic.discardTitle')"
      :message="t('agents.detail.traffic.discardBody')"
      :confirm-text="t('agents.detail.traffic.discard')"
      :cancel-text="t('agents.detail.traffic.keepEditing')"
      tone="danger"
      @confirm="confirmLeave"
      @cancel="cancelLeave"
    />

    <AgentEditModal v-if="canWrite" :agent="editingAgent" testid-prefix="detail-edit" @close="editingAgent = null" />

    <AgentDdnsModal
      v-if="canWrite && ddnsModalVisible"
      :key="agent.id"
      :agent="agent"
      @close="ddnsModalVisible = false"
    />

    <DeleteConfirmDialog
      :show="canWrite && !!deletingAgent"
      :title="t('agents.detail.deleteTitle')"
      :message="t('agents.page.deleteMessage')"
      :name="deletingAgent?.name"
      :confirm-text="t('agents.detail.deleteConfirm')"
      :loading="deleting"
      :error="deleteError"
      @confirm="confirmDelete"
      @cancel="cancelDelete"
    >
      <template #details>
        <AgentRemovalScope v-if="deletingAgent" :agents="[deletingAgent]" @open="reviewRemoval" />
      </template>
    </DeleteConfirmDialog>
  </div>
  <div v-else-if="isLoading" class="agent-detail" data-testid="detail-loading">
    <SkeletonList variant="cards" :count="4" :label="t('agents.detail.loadingLabel')" />
  </div>
  <div v-else-if="isAgentsError" class="agent-detail">
    <ErrorState
      data-testid="detail-load-error"
      :title="t('agents.detail.loadErrorTitle')"
      :message="denied || !canRead ? t('infra.impact.accessLost') : t('agents.detail.loadErrorMessage')"
      :retrying="isAgentsFetching"
      @retry="retryAgents"
    />
  </div>
  <div v-else class="agent-detail" data-testid="detail-not-found">
    <EmptyState
      illustration="nodes"
      :title="t('agents.detail.notFoundTitle')"
      :description="t('agents.detail.notFoundDesc')"
    >
      <template #action>
        <BaseButton variant="secondary" to="/agents">{{ t('agents.detail.backToAgents') }}</BaseButton>
      </template>
    </EmptyState>
  </div>
</template>

<script setup>
import ServiceReturnLink from '../components/common/ServiceReturnLink.vue'
import { computed, nextTick, reactive, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useQuery } from '@tanstack/vue-query'
import { useI18n } from '../i18n'
import BaseButton from '../components/base/BaseButton.vue'
import BaseCallout from '../components/base/BaseCallout.vue'
import BaseTabs from '../components/base/BaseTabs.vue'
import EmptyState from '../components/base/EmptyState.vue'
import ErrorState from '../components/base/ErrorState.vue'
import SkeletonList from '../components/base/SkeletonList.vue'
import DeleteConfirmDialog from '../components/DeleteConfirmDialog.vue'
import ConfirmDialog from '../components/base/ConfirmDialog.vue'
import { usePageDraftGuard } from '../composables/usePageDraftGuard.js'
import AgentDdnsModal from '../components/agent/AgentDdnsModal.vue'
import AgentEditModal from '../components/agent/AgentEditModal.vue'
import AgentUpgradeGuideModal from '../components/agent/AgentUpgradeGuideModal.vue'
import AgentRemovalScope from '../components/agent/AgentRemovalScope.vue'
import AgentDetailHeader from '../components/agent/detail/AgentDetailHeader.vue'
import AgentDetailOverviewTab from '../components/agent/detail/AgentDetailOverviewTab.vue'
import AgentDetailRelatedTab from '../components/agent/detail/AgentDetailRelatedTab.vue'
import AgentDetailSystemTab from '../components/agent/detail/AgentDetailSystemTab.vue'
import AgentDetailTrafficTab from '../components/agent/detail/AgentDetailTrafficTab.vue'
import { metricsAreEmpty, metricsFromAgentStats } from '../components/agent/detail/agentDetailFormat.js'
import { useAgentDetailTraffic } from '../components/agent/detail/useAgentDetailTraffic.js'
import { isAgentNeedsUpgrade, localizedDdnsStatusBadge, runningPackageLabel } from '../components/agent/agentUpgrade.js'
import OperationStatusList from '../components/operations/OperationStatusList.vue'
import { useAgentDeletion } from '../components/agent/useAgentDeletion.js'
import { useResourceAccess, useResourceResult } from '../context/resourceAccess.js'
import { useAgentDetail } from '../components/agent/useAgentDetail'
import { useAgentResources } from '../components/agent/detail/useAgentResources'
import { fetchAgentStats, fetchSystemInfo } from '../api'
import { agentLastSeen, agentSyncLabel, agentSyncState, getAgentStatus } from '../utils/agentHelpers.js'

const route = useRoute()
const router = useRouter()
const { t, locale } = useI18n()
const agentId = computed(() => route.params.id)
const { canRead, canWrite } = useResourceAccess()

// ---- Node record (GET /agents/{id}; never the full node list) ----
const {
  data: agentData,
  denied,
  isLoading,
  isError: agentsIsError,
  isFetching: agentsIsFetching,
  refetch: refetchAgents,
} = useResourceResult(useAgentDetail(agentId))
const isAgentsError = computed(() => Boolean(agentsIsError?.value || denied.value || !canRead.value))
const isAgentsFetching = computed(() => Boolean(agentsIsFetching?.value))
const agent = computed(() => (canRead.value && agentData.value?.id === agentId.value ? agentData.value : null))
const agentNeedsUpgrade = computed(() => isAgentNeedsUpgrade(agent.value))
const upgradeGuideOpen = ref(false)

function reviewRemoval() {
  if (deleting.value) return
  cancelDelete()
  openRelatedSection('detail-related-services')
}

function retryAgents() {
  return refetchAgents?.()
}

const runningPackageSha = computed(() => String(agent.value?.runtime_package_sha256 || '').trim())
const desiredPackageSha = computed(() => String(agent.value?.desired_package_sha256 || '').trim())
const runningPackageVersion = computed(() => runningPackageLabel(agent.value, t))
const runningPackageStatus = computed(() => {
  if (agent.value?.package_sync_status === 'unavailable') return 'unavailable'
  const running = runningPackageSha.value
  const desired = desiredPackageSha.value
  if (running && desired && running.toLowerCase() !== desired.toLowerCase()) return 'pending'
  return agent.value?.package_sync_status
})

const ddnsBadge = computed(() => localizedDdnsStatusBadge(agent.value?.ddns_status?.status, t))

const syncState = computed(() => agentSyncState(agent.value))
const syncStatusTone = computed(() => {
  const status = syncState.value
  if (status === 'success') return 'success'
  // The node keeps serving its previous configuration, so a failed sync is a
  // warning (utils/statusSemantics), not an outage.
  if (status === 'failed' || status === 'error') return 'warning'
  if (status === 'pending') return 'info'
  return 'neutral'
})
const syncStatusLabel = computed(() => {
  let status = syncState.value
  if (!status || status === 'success') return agent.value ? agentSyncLabel(agent.value, t) : '—'
  // An offline node is not syncing; it applies the change once it reconnects.
  if (status === 'pending' && getAgentStatus(agent.value) === 'offline') status = 'waiting'
  const key = `agents.detail.sync.statusLabel.${status}`
  const translated = t(key)
  return translated !== key ? translated : status
})

const seen = computed(() => agentLastSeen(agent.value, t, locale.value))
const lastSeenText = computed(() => seen.value.absolute
  ? t('agents.card.lastOnline', { time: seen.value.relative }) : t('agents.impact.unknownTime'))
const seenValue = computed(() => [seen.value.relative, seen.value.absolute].filter(Boolean).join(' · '))

// Older nodes report only last_seen_ip. Keep IPv6 out of the IPv4 copy action.
function agentAddress(family) {
  const node = agent.value
  const candidates = [node?.['last_seen_ipv' + family], node?.ddns_status?.['last_resolved_ipv' + family], node?.last_seen_ip]
  return candidates.map(value => String(value || '').trim()).find(value =>
    family === 4 ? /^\d{1,3}(?:\.\d{1,3}){3}$/.test(value) : value.split(':').length > 2
  ) || ''
}
const displayIPv4 = computed(() => agentAddress(4))
const displayIPv6 = computed(() => agentAddress(6))

// ---- Related resources ----
const readableAgentId = computed(() => canRead.value && !denied.value && agentData.value !== null ? agentId.value : '')
const { resources, retryResource, refreshResources } = useAgentResources(readableAgentId)
const agentServices = computed(() => [...new Map(resources.value.services.items.map(service => [String(service.id), service])).values()])
const webServicesCount = computed(() => agentServices.value.filter((service) => service.kind === 'web').length)
const portServicesCount = computed(() => agentServices.value.filter((service) => service.kind === 'port').length)
const servicesById = computed(() => new Map(agentServices.value.map((service) => [String(service.id), service])))

const certificates = computed(() => resources.value.certificates.items)
const returnAgentId = computed(() => {
  const serviceId = route.query?.service_id
  return agent.value && !resources.value.services.failed && servicesById.value.has(serviceId)
    ? String(agent.value.id) : ''
})
const relayListeners = computed(() => resources.value.listeners.items)

// ---- Host metrics ----
const {
  data: agentStatsData,
  dataUpdatedAt: agentStatsUpdatedAt,
  isError: agentStatsIsError,
  isFetched: agentStatsIsFetched,
  refetch: refetchAgentStats,
} = useQuery({
  queryKey: ['agent-stats', agentId],
  queryFn: () => fetchAgentStats(agentId.value),
  enabled: () => !!readableAgentId.value,
  refetchInterval: 10_000,
})
const agentStatsRefreshKey = computed(() => agentStatsUpdatedAt.value || 0)
const agentMetricsData = computed(() => (
  metricsFromAgentStats(agentStatsData.value ?? {}) || agent.value?.monitor?.metrics || agent.value?.metrics || {}
))
const metricsLoadError = computed(() => agentStatsIsError.value && !(agent.value?.monitor?.metrics || agent.value?.metrics))
const detailIsOffline = computed(() => getAgentStatus(agent.value) === 'offline')
const showOfflinePanel = computed(() => detailIsOffline.value
  || (metricsAreEmpty(agentMetricsData.value) && agentStatsIsFetched.value))
const offlineTitle = computed(() => (detailIsOffline.value ? t('agents.card.offlineTitle') : t('agents.card.noMetricsTitle')))

const metricsRetrying = ref(false)
async function retryAgentStats() {
  if (metricsRetrying.value) return
  metricsRetrying.value = true
  try {
    await refetchAgentStats()
  } finally {
    metricsRetrying.value = false
  }
}

// ---- Traffic ----
const { data: systemInfoData, isSuccess: isSystemInfoLoaded } = useQuery({
  queryKey: ['system-info'],
  queryFn: fetchSystemInfo,
})
const trafficStatsEnabled = computed(() => !!readableAgentId.value && isSystemInfoLoaded.value && systemInfoData.value?.traffic_stats_enabled !== false)
const traffic = reactive(useAgentDetailTraffic({
  agentId,
  agent,
  enabled: trafficStatsEnabled,
  servicesById,
  t,
}))
const { confirmOpen: discardPolicy, confirmLeave, cancelLeave } = usePageDraftGuard({
  router,
  isDirty: () => Boolean(agent.value && canWrite.value && traffic.dirty),
  saving: computed(() => traffic.savingPolicy),
  keepsDraft: (to, from) => to.name === from.name && to.params.id === from.params.id,
})

// ---- Tabs (synced to ?tab=) ----
const TAB_IDS = ['overview', 'related', 'traffic', 'system']
const tabs = computed(() => [
  { id: 'overview', label: t('agents.detail.tabs.overview'), dataTest: 'detail-tab-btn-overview' },
  {
    id: 'related',
    label: t('agents.detail.tabs.related'),
    dataTest: 'detail-tab-btn-related',
  },
  ...(trafficStatsEnabled.value ? [{ id: 'traffic', label: t('agents.detail.tabs.traffic'), dataTest: 'detail-tab-btn-traffic' }] : []),
  { id: 'system', label: t('agents.detail.tabs.system'), dataTest: 'detail-tab-btn-system' },
])

function normalizeTab(value) {
  const raw = Array.isArray(value) ? value[0] : value
  return TAB_IDS.includes(raw) ? raw : 'overview'
}

const requestedTab = ref(normalizeTab(route.query?.tab))
const activeTab = computed({
  get: () => (tabs.value.some((tab) => tab.id === requestedTab.value) ? requestedTab.value : 'overview'),
  set: (value) => setTab(value),
})
const activeTabLabel = computed(() => tabs.value.find((tab) => tab.id === activeTab.value)?.label || '')

watch(() => route.query?.tab, (value) => {
  requestedTab.value = normalizeTab(value)
})

function setTab(value) {
  const next = normalizeTab(value)
  requestedTab.value = next
  const query = { ...(route.query || {}) }
  if (next === 'overview') delete query.tab
  else query.tab = next
  if ((route.query?.tab || undefined) !== query.tab) router.replace?.({ query })
}

const trafficPanel = ref(null)

async function openTrafficManagement() {
  setTab('traffic')
  await nextTick()
  trafficPanel.value?.openManagement()
}

async function openRelatedSection(anchorId) {
  setTab('related')
  if (!anchorId || typeof document === 'undefined') return
  await nextTick()
  const target = document.getElementById(anchorId)
  if (!target) return
  const reduced = window.matchMedia?.('(prefers-reduced-motion: reduce)').matches
  target.scrollIntoView?.({ behavior: reduced ? 'instant' : 'smooth', block: 'start' })
  target.focus?.({ preventScroll: true })
}

// ---- Actions ----
const { deletingAgent, deleting, deleteError, startDelete, cancelDelete, confirmDelete } = useAgentDeletion(id => {
  if (id === agent.value?.id) router.push('/agents')
})
watch(() => agent.value?.id, cancelDelete)
const editingAgent = ref(null)

const refreshing = ref(false)
async function refreshDetail() {
  if (refreshing.value) return
  refreshing.value = true
  try {
    const requests = [refetchAgents?.(), refetchAgentStats()]
    if (['overview', 'related'].includes(activeTab.value)) requests.push(...refreshResources())
    if (traffic.enabled) {
      requests.push(traffic.retrySummary())
      if (activeTab.value === 'traffic') requests.push(traffic.retryTrend(), traffic.retryPolicy())
    }
    await Promise.allSettled(requests)
  } finally {
    refreshing.value = false
  }
}

const ddnsModalVisible = ref(false)

watch([agentId, () => Boolean(agent.value), canWrite], ([id, visible, writable], [previous]) => {
  if (id !== previous || !visible) upgradeGuideOpen.value = false
  if (id !== previous || !visible || !writable) {
    editingAgent.value = null
    ddnsModalVisible.value = false
    deletingAgent.value = null
    if (traffic.dirty) traffic.resetPolicy()
  }
})

</script>

<style scoped>
.agent-detail {
  display: grid;
  gap: var(--space-5);
  max-width: 75rem;
  margin: 0 auto;
  min-width: 0;
}

.agent-detail__tabs {
  margin-top: 0;
}

.agent-detail__panel { min-width: 0; }
.agent-detail__panel :deep(.agent-traffic__management),
.agent-detail__panel :deep([id^="detail-related-"]) { scroll-margin-top: 3.75rem; }
@media (max-width: 640px) {
  .agent-detail { gap: var(--space-3-5); }
}

.agent-detail__wrap {
  overflow-wrap: break-word;
  word-break: normal;
}

@media (min-width: 1920px) {
  .agent-detail { max-width: 1600px; }
}
</style>
