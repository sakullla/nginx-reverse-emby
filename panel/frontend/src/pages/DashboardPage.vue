<template>
  <div ref="dashboard" class="dashboard">
    <PageHeader :title="t('overview.title')" inline-actions>
      <template v-if="detailsVisible && updated && !denied" #meta>
        <span data-testid="dashboard-updated" class="dashboard__updated tabular-nums">{{ updated }}</span>
      </template>
      <template v-if="detailsVisible && !denied" #actions>
        <BaseButton
          variant="ghost"
          class="dashboard__refresh"
          :title="t('overview.refresh')"
          :aria-label="t('overview.refresh')"
          :aria-busy="refreshing"
          :disabled="refreshing"
          data-testid="dashboard-refresh"
          @click="refreshOverview"
        >
          <span class="i-ph-arrow-clockwise dashboard__btn-icon" :class="{ 'is-refreshing': refreshing }" aria-hidden="true"></span>
        </BaseButton>
        <BaseButton
          v-if="canWrite && serviceTotal > 0 && nodeTotal !== 0"
          to="/services/new"
          :variant="attentionItems.length || guideActive ? 'secondary' : 'primary'"
          data-testid="dashboard-publish-service"
        >
          <span class="i-ph-plus-bold dashboard__btn-icon" aria-hidden="true"></span>
          <span>{{ t('overview.publishService') }}</span>
        </BaseButton>
      </template>
    </PageHeader>

    <div v-if="accessError" role="alert" class="dashboard__notice" data-testid="dashboard-access-error">
      {{ t('overview.accessError') }}
      <BaseButton size="sm" variant="secondary" :loading="accessLoading" @click="retryAccess">{{ t('common.retry') }}</BaseButton>
    </div>
    <p v-if="denied" role="status" class="dashboard__notice">{{ t('overview.noAccess') }}</p>

    <template v-else>
      <OnboardingChecklist
        v-if="canWrite"
        :services="servicesList"
        :services-total="serviceTotal"
        :online-agent-count="onlineCount"
        :node-issue="nodeIssue"
        :can-join="canJoin"
        :issue-node="issueNode"
        :issue-filter="issueFilter"
        :loaded="guideVisible"
        :refreshing="refreshing"
        :secondary="serviceTotal > 0 && Boolean(attentionItems.length)"
        @refresh="refreshOverview"
        @dismiss="focusDashboardAction"
      />
      <div v-if="sampleEnabled && servicesQuery.isError.value" role="alert" class="dashboard__notice">
        {{ t('overview.evidenceError') }}
        <BaseButton variant="secondary" size="sm" :loading="servicesQuery.isFetching.value" @click="servicesQuery.refetch()">{{ t('common.retry') }}</BaseButton>
      </div>
      <div v-if="showEmptyServicesGuide && !nodeIssue" data-testid="dashboard-empty-services">
        <QuickLaunchBar />
      </div>

      <BaseButton
        v-if="showEmptyServicesGuide"
        class="dashboard__resume"
        variant="secondary"
        data-testid="dashboard-resume"
        @click="reopenOnboardingChecklist()"
      >
        {{ t('overview.onboarding.resume') }}
      </BaseButton>

      <button
        v-if="zeroServices && !onboardingState.dismissed"
        class="dashboard__details"
        type="button"
        data-testid="dashboard-toggle-details"
        aria-controls="dashboard-details"
        :aria-expanded="showDetails"
        @click="toggleDetails"
      >
        {{ t('overview.onboarding.details') }}
        <span v-if="attentionItems.length">
          {{ t('overview.onboarding.notices', { count: attentionItems.length }) }}
        </span>
        <span :class="showDetails ? 'i-ph-caret-up' : 'i-ph-caret-down'" aria-hidden="true"></span>
      </button>

      <div v-show="detailsVisible" id="dashboard-details">
        <div class="dashboard__lead">
          <AttentionList
            :items="attentionItems"
            :loading="attentionLoading || agentsLoading"
            :error="attentionFailed"
            :error-time="attentionTime"
            :retrying="attentionIsFetching"
            :nodes-error="agentsErrorMessage"
            :nodes-error-time="agentsErrorTime"
            :nodes-retrying="retryingAgents"
            :no-nodes="nodeTotal === 0 && !agentsErrorMessage"
            :can-write="canWrite"
            :can-join="canJoin"
            :emphasize="!zeroServices || onboardingState.dismissed"
            :summary="quietSummary.text"
            :summary-to="quietSummary.to"
            :headline="headline"
            :evidence-key="evidenceItem?.key"
            @retry="refetchAttention()"
            @retry-nodes="retryAgents"
          >
            <template #evidence-error>
              <div v-if="evidenceError" class="dashboard__notice" role="alert" data-testid="dashboard-evidence-error">
                {{ evidenceError }}
                <BaseButton variant="secondary" size="sm" :loading="evidence.isFetching.value || attentionIsFetching" @click="retryEvidence">
                  {{ t('common.retry') }}
                </BaseButton>
              </div>
            </template>
          </AttentionList>
          <HealthHero
            :services="serviceTotal"
            :service-summary="serviceSummary"
            :nodes="counts"
            :certs="certsTotal"
            :expiring-certs="expiringCertsCount"
            :traffic="trafficSummary?.used"
            :traffic-summary="trafficSummary"
            :traffic-off="trafficOff"
            :failed="failedNumbers"
            @open-traffic="openTrafficRanking"
          />
        </div>

        <div v-if="systemInfoQuery.isError.value" role="alert" data-testid="dashboard-settings-error" class="dashboard__notice">
          {{ t('overview.settingsError') }}
          <span v-if="systemInfo">{{ t('overview.stale', { time: snapshotTime(systemInfoQuery.dataUpdatedAt.value, locale) }) }}</span>
          <BaseButton variant="secondary" size="sm" :loading="systemInfoQuery.isFetching.value" @click="systemInfoQuery.refetch()">{{ t('common.retry') }}</BaseButton>
        </div>
        <div
          v-if="trafficEnabled && trafficTotals.isError.value && !trafficPanel?.showingTotals"
          role="alert" class="dashboard__notice" data-testid="dashboard-totals-error"
        >
          {{ t('overview.totalsError') }}
          <span v-if="trafficSummary">{{ t('overview.stale', { time: snapshotTime(trafficTotals.dataUpdatedAt.value, locale) }) }}</span>
          <BaseButton variant="secondary" size="sm" :loading="trafficTotals.isFetching.value" @click="trafficTotals.refetch()">{{ t('common.retry') }}</BaseButton>
        </div>
        <DashboardTrafficModule v-if="showTraffic" ref="trafficPanel" />
        <TrafficFlow
          v-if="detailsVisible && (trafficOff || flowAvailable)"
          :expandable="!trafficOff"
          :expanded="showFlow"
          :status="flowStatus"
          :flow="trafficFlow"
          :error="flowQuery.error.value?.message || t('overview.flow.errorFallback')"
          :retrying="flowQuery.isFetching.value"
          :stale="Boolean(trafficFlow && flowQuery.isError.value)"
          :updated="snapshotTime(flowQuery.dataUpdatedAt.value, locale)"
          @toggle="showFlow = !showFlow"
          @retry="flowQuery.refetch()"
        />
      </div>
    </template>
  </div>
</template>

<script setup>
import { computed, nextTick, ref } from 'vue'
import { useQuery } from '@tanstack/vue-query'
import { useI18n } from '../i18n'
import { useSystemInfo } from '../hooks/useSystemInfo'
import { connectedAgentCount } from '../utils/agentHelpers'
import { useAttention } from '../hooks/useAttention'
import { useService } from '../hooks/useServices'
import { serviceReadBlocked } from '../api/serviceModel'
import { useTrafficAggregate } from '../hooks/useTrafficAggregate'
import { useAuthState } from '../context/useAuthState'
import { useAccessControl } from '../context/useAccessControl'
import AttentionList from '../components/dashboard/AttentionList.vue'
import HealthHero from '../components/dashboard/HealthHero.vue'
import OnboardingChecklist from '../components/dashboard/OnboardingChecklist.vue'
import QuickLaunchBar from '../components/dashboard/QuickLaunchBar.vue'
import TrafficFlow from '../components/dashboard/TrafficFlow.vue'
import DashboardTrafficModule from '../components/traffic/DashboardTrafficModule.vue'
import BaseButton from '../components/base/BaseButton.vue'
import PageHeader from '../components/base/PageHeader.vue'
import { serviceHeadline, serviceNeedsAttention } from '../components/service/list/servicePresenter'
import { agentNeedsUpgrade, buildAttentionItems } from '../components/dashboard/attentionItems'
import { buildTrafficFlow } from '../components/dashboard/flowModel'
import { readableSnapshot, snapshotTime } from '../components/dashboard/snapshot'
import { summarizeTrafficUsage } from '../utils/trafficStats'
import { normalizeOnboardingState, reopenOnboardingChecklist, useOnboardingPreference } from '../components/dashboard/onboardingState'
import {
  ATTENTION_NODES_PAGE_SIZE,
  onboardingNodeIssue,
  agentsPageQueryOptions,
  fleetCountsQueryOptions,
  onboardingServicesQueryOptions,
  trafficFlowQueryOptions
} from '../components/dashboard/fleetQueries'

const { t, locale } = useI18n()
const { hasToken } = useAuthState()
const { actor, can, loading: accessLoading, error: accessError, refreshActor } = useAccessControl()
const denied = computed(() => Boolean(actor.value && !can('resource.read')))
const authed = computed(() => Boolean(hasToken.value && !denied.value))
const canWrite = computed(() => authed.value && can('resource.write'))
const canJoin = computed(() => authed.value && can('system.admin'))
const retryAccess = () => refreshActor({ force: true }).catch(() => undefined)

// Counts and complete sets are from the same server snapshot, never a
// sample of services ranked by traffic.
const attentionQuery = useAttention(authed)
const {
  dataUpdatedAt: attentionUpdatedAt,
  isError: attentionIsError,
  isFetching: attentionIsFetching,
  refetch: refetchAttention
} = attentionQuery
const attention = computed(() => readableSnapshot(attentionQuery))
const attentionFailed = computed(() => Boolean(attentionIsError.value))
const attentionLoading = computed(() => !attention.value && !attentionFailed.value)
const attentionTime = computed(() => attention.value ? snapshotTime(attentionUpdatedAt.value, locale.value) : '')
const updated = computed(() => attentionTime.value && !attentionFailed.value ? t('overview.updated', { time: attentionTime.value }) : '')
const serviceSummary = computed(() => attention.value?.services || null)
const serviceTotal = computed(() => serviceSummary.value?.total ?? null)
const certsTotal = computed(() => attention.value?.certs_total ?? null)
const expiringCertsCount = computed(() => attention.value?.expiring_certs?.count || 0)

// One small node page supplies all counts. Additional pages supply names
// only for groups that exist, and never request individual nodes.
const fleet = useQuery({ ...fleetCountsQueryOptions(), enabled: authed, refetchInterval: 30_000 })
const counts = computed(() => readableSnapshot(fleet)?.counts || null)
const nodeTotal = computed(() => counts.value?.all ?? null)
const onlineCount = computed(() => connectedAgentCount(counts.value))

function useNodePage(status, enabled, params = {}) {
  return useQuery({
    ...agentsPageQueryOptions({ page: 1, pageSize: ATTENTION_NODES_PAGE_SIZE, status, ...params }),
    enabled: computed(() => authed.value && enabled()),
    refetchInterval: 30_000
  })
}

const failedNodes = useNodePage('failed', () => counts.value?.failed > 0)
const upgradeNodes = useNodePage('upgrade', () => counts.value?.upgrade > 0)
const failedAgents = computed(() => counts.value?.failed ? readableSnapshot(failedNodes)?.items || [] : [])
const upgradeAgents = computed(() => counts.value?.upgrade ? (readableSnapshot(upgradeNodes)?.items || []).filter(agentNeedsUpgrade) : [])
const issue = computed(() => onboardingNodeIssue(counts.value, upgradeAgents.value))
// Upgrade and connection overlap. If a sample cannot settle the question,
// ask for a single eligible node instead of guessing or loading the fleet.
const checkEligible = computed(() =>
  canWrite.value && serviceTotal.value === 0 && issue.value === 'check' &&
  counts.value?.online > 0 && upgradeNodes.data.value != null
)
const eligible = useNodePage('online', () => checkEligible.value, { pageSize: 1, upgrade: '0' })
const checkPending = computed(() =>
  canWrite.value && serviceTotal.value === 0 && issue.value === 'check' && !counts.value?.online &&
  !counts.value?.failed && counts.value?.pending === 1
)
const pendingNode = useNodePage('pending', () => checkPending.value, { pageSize: 1 })
const nodeIssue = computed(() => {
  if (!checkEligible.value || !eligible.data.value) return issue.value
  return eligible.data.value.items.some(node => !agentNeedsUpgrade(node)) ? '' : 'upgrade'
})
const issueNode = computed(() => {
  if (nodeIssue.value === 'offline' && counts.value.offline === 1) return fleet.data.value.items[0]
  if (nodeIssue.value === 'upgrade' && counts.value.upgrade === 1) return upgradeAgents.value[0]
  if (nodeIssue.value === 'check' && counts.value.failed === 1) return failedAgents.value[0]
  if (checkPending.value) return pendingNode.data.value?.items?.[0]
  return null
})
const issueFilter = computed(() => {
  if (nodeIssue.value !== 'check' || counts.value?.online) return ''
  return counts.value?.failed ? 'failed' : counts.value?.pending ? 'pending' : ''
})
const nodeQueries = computed(() => [
  fleet,
  ...(counts.value?.failed > 0 ? [failedNodes] : []),
  ...(counts.value?.upgrade > 0 ? [upgradeNodes] : []),
  ...(checkPending.value ? [pendingNode] : []),
  ...(checkEligible.value ? [eligible] : [])
])
const agentsLoading = computed(() => nodeQueries.value.some(query => query.isLoading.value))
const agentsErrors = computed(() => nodeQueries.value.filter(query => query.isError.value))
const agentsErrorMessage = computed(() => {
  if (!agentsErrors.value.length) return ''
  return agentsErrors.value[0].error.value?.message || t('overview.agentsErrorFallback')
})
const agentsErrorTime = computed(() => {
  const times = agentsErrors.value.filter(readableSnapshot).map(query => query.dataUpdatedAt.value).filter(Boolean)
  return times.length ? snapshotTime(Math.min(...times), locale.value) : ''
})
const retryingAgents = computed(() => agentsErrors.value.some(query => query.isFetching.value))
const retryAgents = () => Promise.allSettled(agentsErrors.value.map(query => query.refetch()))

const onboardingPref = useOnboardingPreference()
const onboardingState = computed(() => normalizeOnboardingState(onboardingPref.value))
const guideActive = computed(() => canWrite.value && onboardingState.value.started && !onboardingState.value.dismissed &&
  (!onboardingState.value.verifyDone || onboardingState.value.reopened))
const guideLoaded = computed(() =>
  nodeTotal.value != null && !agentsErrorMessage.value && !agentsLoading.value && !attentionFailed.value &&
  serviceTotal.value != null
)
const zeroServices = computed(() => canWrite.value && serviceTotal.value === 0 && guideLoaded.value)
const showDetails = ref(false)
const detailsVisible = computed(() => !zeroServices.value || onboardingState.value.dismissed || showDetails.value)
const showEmptyServicesGuide = computed(() => zeroServices.value && onboardingState.value.dismissed)

// The cycle total shares the trend's default, all-node query.
const systemInfoQuery = useSystemInfo()
const systemInfo = systemInfoQuery.data
const trafficOff = computed(() => systemInfo.value?.traffic_stats_enabled === false)
const trafficEnabled = computed(() => authed.value && !!systemInfo.value && !trafficOff.value)
const showTraffic = computed(() => trafficEnabled.value && detailsVisible.value && !attentionLoading.value &&
  (serviceTotal.value !== 0 || guideLoaded.value || Boolean(agentsErrorMessage.value)))
const trafficTotals = useTrafficAggregate('', showTraffic, 'day')
const trafficAgents = computed(() => trafficEnabled.value ? readableSnapshot(trafficTotals)?.agents || [] : [])
const trafficSummary = computed(() => summarizeTrafficUsage(trafficAgents.value))
const failedNumbers = computed(() => [
  ...(attentionFailed.value ? ['services', 'certs'] : []),
  ...(agentsErrorMessage.value ? ['nodes'] : []),
  ...(trafficTotals.isError.value || systemInfoQuery.isError.value ? ['traffic'] : [])
])

const offlineAgents = computed(() => counts.value?.offline ? readableSnapshot(fleet)?.items || [] : [])
const nodeNames = computed(() => new Map([
  ...trafficAgents.value.map(agent => [agent.agent_id, agent.name]),
  ...[...offlineAgents.value, ...failedAgents.value, ...upgradeAgents.value].map(node => [node.id, node.name])
].filter(([, name]) => name)))
const summaryItems = computed(() => buildAttentionItems(attention.value, {
  offline: fleet.isError.value && attention.value ? null : { count: counts.value?.offline, nodes: offlineAgents.value },
  sync: fleet.isError.value && attention.value ? null : { count: counts.value?.failed, nodes: failedAgents.value },
  upgrade: { count: counts.value?.upgrade, nodes: upgradeAgents.value },
  names: nodeNames.value
}))
const guideVisible = computed(() => guideLoaded.value && (!serviceTotal.value || !summaryItems.value.length || onboardingState.value.reopened))
const sampleEnabled = computed(() => guideActive.value && guideVisible.value && serviceTotal.value > 0)
const servicesQuery = useQuery({ ...onboardingServicesQueryOptions(), enabled: sampleEnabled })
const servicesList = computed(() => sampleEnabled.value && !servicesQuery.isError.value ? servicesQuery.data.value?.items || [] : [])
const quietSummary = computed(() => {
  if (serviceTotal.value === 0) return { text: t(canWrite.value ? 'overview.emptyServicesTitle' : 'overview.emptyVisible') }
  const summary = serviceSummary.value
  const counts = summary?.by_status || {}
  const status = counts.pending ? 'pending' : counts.deleting ? 'deleting' : counts.disabled === serviceTotal.value ? 'disabled' : ''
  if (status) {
    return {
      text: t(`overview.attentionList.${status}`, { count: counts[status] }),
      to: `/services?status=${status}`
    }
  }
  if (![summary?.impaired, summary?.blocked, summary?.attention].every(Array.isArray) ||
      (counts.active || 0) + (counts.disabled || 0) !== serviceTotal.value) {
    return { text: t('overview.attentionList.unknown'), to: '/services' }
  }
  return {}
})

// Load at most one single-service issue even in a large fleet. Reuse
// the detail cache and pair results by stable ID and group, even mid-refresh.
const evidenceItem = computed(() => summaryItems.value.find(item =>
  item.serviceId && item.group === summaryItems.value[0].group
))
const evidenceId = computed(() => evidenceItem.value?.serviceId)
const evidence = useService(evidenceId, { enabled: authed, refetchInterval: 30_000 })
// useService retires a forbidden or missing object with null. Keep it
// hidden if the next read fails before access is established again.
const evidenceUnavailable = computed(() => Boolean(evidenceId.value &&
  (evidence.data.value === null || serviceReadBlocked(evidence.error.value))))
// The summary and the service detail are cached separately. On removal or
// access loss retire the summary's direct links too, including its ID union.
const attentionItems = computed(() => {
  if (!evidenceUnavailable.value) return summaryItems.value
  return summaryItems.value.map(item => item === evidenceItem.value
    ? { ...item, to: '', links: [], references: null, unavailable: true }
    : item)
})
const matchesEvidence = computed(() => {
  const item = readableSnapshot(evidence)
  if (evidenceUnavailable.value || !evidenceId.value || String(item?.id) !== String(evidenceId.value) || !serviceNeedsAttention(item)) return false
  const impaired = ['failed', 'degraded'].includes(item.status)
  if (evidenceItem.value.key === 'services') return impaired
  if (evidenceItem.value.key === 'undelivered') return item.status === 'blocked'
  return !impaired && item.status !== 'blocked'
})
const headline = computed(() => matchesEvidence.value ? serviceHeadline(evidence.data.value, t, locale.value) : null)
const evidenceError = computed(() => {
  if (!evidenceId.value) return ''
  if (evidenceUnavailable.value) return t('overview.evidenceUnavailable')
  if (evidence.isError.value) return headline.value
    ? t('overview.stale', { time: snapshotTime(evidence.dataUpdatedAt.value, locale.value) })
    : t('overview.evidenceError')
  if (evidence.data.value && !matchesEvidence.value) return t('overview.evidenceChanged')
  return ''
})
async function retryEvidence() {
  const options = { cancelRefetch: false }
  if (evidence.isError.value && !evidenceUnavailable.value) return evidence.refetch(options)
  // Even a fresh summary can still point at the same stale detail.
  await Promise.allSettled([evidence.refetch(options), refetchAttention(options)])
}

// Do not fetch, lay out, or poll a service traffic page until requested.
const showFlow = ref(false)
const flowAvailable = computed(() => showTraffic.value && (serviceTotal.value > 0 || attentionFailed.value))
const flowEnabled = computed(() => flowAvailable.value && detailsVisible.value && showFlow.value)
const flowQuery = useQuery({ ...trafficFlowQueryOptions(), enabled: flowEnabled, refetchInterval: 60_000 })
const trafficFlow = computed(() => {
  const snapshot = flowEnabled.value && readableSnapshot(flowQuery)
  if (!snapshot) return null
  return buildTrafficFlow({
    services: snapshot.items, total: snapshot.total,
    names: nodeNames.value, offlineIds: attention.value?.offline?.agent_ids
  })
})
const flowStatus = computed(() => {
  if (trafficOff.value) return 'off'
  if (trafficFlow.value) return 'ready'
  return flowQuery.isError.value ? 'error' : 'loading'
})

const dashboard = ref(null)
const trafficPanel = ref(null)
const refreshing = ref(false)

async function toggleDetails(event) {
  const trigger = event.currentTarget
  showDetails.value = !showDetails.value
  if (!showDetails.value) return
  await nextTick()
  const viewport = trigger.closest('main')
  if (viewport && viewport.getBoundingClientRect().bottom - trigger.getBoundingClientRect().bottom < 280) {
    trigger.scrollIntoView?.({ block: 'start' })
  }
}

async function focusDashboardAction() {
  await nextTick()
  const action = dashboard.value?.querySelector('.quick-launch__card, .dashboard__resume, [data-testid="dashboard-publish-service"]')
  action?.focus({ preventScroll: true })
  action?.scrollIntoView?.({ block: 'nearest' })
}

function openTrafficRanking() {
  trafficPanel.value?.openRanking?.()
}

async function refreshOverview() {
  if (refreshing.value || !authed.value) return
  refreshing.value = true
  const options = { cancelRefetch: false }
  try {
    await Promise.allSettled([
      refetchAttention(options),
      ...nodeQueries.value.map(query => query.refetch(options)),
      sampleEnabled.value && servicesQuery.refetch(options),
      evidenceId.value && evidence.refetch(options),
      flowEnabled.value && flowQuery.refetch(options),
      systemInfoQuery.refetch(options),
      showTraffic.value && !trafficPanel.value?.showingTotals && trafficTotals.refetch(options),
      trafficPanel.value?.refresh?.(options)
    ])
  } finally {
    refreshing.value = false
  }
}
</script>

<style scoped>
.dashboard,
#dashboard-details,
.dashboard__lead {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-6);
  min-width: 0;
}
.dashboard { container-type: inline-size; }
.dashboard > :deep(.page-header) { margin-bottom: 0; }
.dashboard__lead { gap: var(--space-4); }
.dashboard__updated { font-size: var(--text-sm); color: var(--color-text-secondary); }
.dashboard .dashboard__refresh { padding: 0; min-width: var(--control-height-md); color: var(--color-text-secondary); }
.dashboard__btn-icon { font-size: 1rem; }
.dashboard__refresh .dashboard__btn-icon { font-size: 1.125rem; }
.is-refreshing { animation: refresh 0.8s linear infinite; }
@keyframes refresh { to { transform: rotate(360deg); } }
@media (prefers-reduced-motion: reduce) { .is-refreshing { animation: none; } }

.dashboard__details, .dashboard__notice {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-2);
  min-height: 2.75rem;
  overflow-wrap: anywhere;
  color: var(--color-text-secondary);
  font: inherit;
  font-size: var(--text-sm);
}
.dashboard__details {
  justify-self: start;
  padding: var(--space-1) var(--space-3);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-md);
  background: var(--color-bg-surface);
  font-weight: var(--font-medium);
  cursor: pointer;
}
.dashboard__details:hover { color: var(--color-text-primary); background: var(--color-bg-hover); }
.dashboard__details:focus-visible { outline: none; box-shadow: var(--shadow-focus); }
.dashboard__notice { color: var(--color-warning-text); }
.dashboard__resume { justify-self: start; }
@media (max-width: 640px) {
  .dashboard, #dashboard-details, .dashboard__lead { gap: var(--space-4); }
  .dashboard .dashboard__refresh { min-width: 2.75rem; min-height: 2.75rem; }
}
</style>
