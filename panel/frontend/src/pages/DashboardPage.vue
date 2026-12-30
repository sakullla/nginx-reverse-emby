<template>
  <div ref="dashboard" class="dashboard">
    <PageHeader :title="t('overview.title')" inline-actions>
      <template v-if="detailsVisible && attentionItems.length" #description>
        <button type="button" class="dashboard__summary" data-testid="dashboard-summary" @click="focusAttention">
          <span class="i-ph-warning-circle-fill" :class="{ 'dashboard__critical': criticalCount }" aria-hidden="true"></span>
          <span>{{ attentionSummary }}</span>
          <span class="i-ph-arrow-down" aria-hidden="true"></span>
        </button>
      </template>
      <template v-if="detailsVisible" #actions>
        <BaseButton
          variant="ghost"
          class="dashboard__refresh"
          :title="refreshTitle"
          :aria-label="t('overview.refresh')"
          :aria-busy="refreshing"
          :disabled="refreshing"
          data-testid="dashboard-refresh"
          @click="refreshOverview"
        >
          <span class="i-ph-arrow-clockwise dashboard__btn-icon" :class="{ 'is-refreshing': refreshing }" aria-hidden="true"></span>
        </BaseButton>
        <BaseButton v-if="attentionServicesTotal > 0" to="/services/new" data-testid="dashboard-publish-service">
          <span class="i-ph-plus-bold dashboard__btn-icon" aria-hidden="true"></span>
          <span>{{ t('overview.publishService') }}</span>
        </BaseButton>
      </template>
    </PageHeader>

    <!-- First run: online node -> publish first service -> verify access -->
    <OnboardingChecklist
      :services="servicesList"
      :services-total="attentionServicesTotal"
      :online-agent-count="onlineCount"
      :node-issue="nodeIssue"
      :loaded="onboardingLoaded"
      :refreshing="refreshing"
      @refresh="refreshOverview"
      @dismiss="focusDashboardAction"
    />

    <!-- No services and the checklist was skipped: keep publishing one click away -->
    <div v-if="showEmptyServicesGuide && !nodeIssue" data-testid="dashboard-empty-services">
      <QuickLaunchBar />
    </div>

    <BaseButton
      v-else-if="showEmptyServicesGuide"
      class="dashboard__resume"
      data-testid="dashboard-resume"
      @click="reopenOnboardingChecklist()"
    >
      {{ t('overview.onboarding.resume') }}
    </BaseButton>

    <button
      v-if="zeroServices && !onboardingState.dismissed && !agentsLoadError"
      class="dashboard__details"
      type="button"
      data-testid="dashboard-toggle-details"
      aria-controls="dashboard-details"
      :aria-expanded="showDetails"
      @click="toggleDetails"
    >
      {{ t('overview.onboarding.details') }}
      <span v-if="attentionItems.length" class="dashboard__notice">
        {{ t('overview.onboarding.notices', { count: attentionItems.length }) }}
      </span>
      <span :class="showDetails ? 'i-ph-caret-up' : 'i-ph-caret-down'" aria-hidden="true"></span>
    </button>

    <div v-show="detailsVisible" id="dashboard-details">
      <HealthHero
        :services="attentionServicesTotal"
        :service-summary="serviceSummary"
        :nodes="nodeCounts"
        :certs="certsTotal"
        :expiring-certs="expiringCertsCount"
        :expiring-items="attention?.expiring_certs?.items"
        :traffic="trafficUsed"
        :traffic-summary="trafficSummary"
        :show-traffic="trafficEnabled"
        @open-traffic="openTrafficRanking"
      />

      <div class="dashboard__grid" :class="{ 'dashboard__grid--split': trafficEnabled && !allClear }">
        <AttentionList
          ref="attentionPanel"
          class="dashboard__attention"
          :items="attentionItems"
          :loading="attentionLoading || agentsLoading"
          :error="attentionFailed"
          :retrying="attentionRetrying"
          :nodes-error="agentsLoadError ? agentsErrorMessage : ''"
          :nodes-retrying="retryingAgents"
          :no-nodes="nodeTotal === 0"
          @retry="refetchAttention?.()"
          @retry-nodes="retryAgents"
        />
        <DashboardTrafficModule
          v-if="trafficEnabled && detailsVisible"
          ref="trafficPanel"
          class="dashboard__traffic"
        />
      </div>

      <div v-if="showSituationalRow" class="dashboard__situational" data-testid="dashboard-situational">
        <NodeHealthOverviewCard
          :counts="nodeCounts"
          :offline-nodes="offlineNodesList"
          :failed-nodes="failedNodesList"
          :upgrade-nodes="upgradeAgents"
          :traffic-agents="trafficAgents"
          :attention="attention"
          :show-traffic="trafficEnabled"
          :loading="agentsLoading"
          :error="agentsLoadError ? agentsErrorMessage : ''"
          :retrying="retryingAgents"
          @retry="retryAgents"
        />
        <HotServicesOverviewCard
          :services="hotServicesList"
          :attention-services="attentionServicesList"
          :show-traffic="trafficEnabled"
          :loading="hotServicesCardLoading"
          :error="hotServicesErrorMessage"
          :retrying="hotServicesRetrying"
          @retry="hotServicesQuery.refetch()"
        />
      </div>
    </div>
  </div>
</template>

<script setup>
import { computed, nextTick, ref } from 'vue'
import { useQuery } from '@tanstack/vue-query'
import { useI18n } from '../i18n'
import { useSystemInfo } from '../hooks/useSystemInfo'
import { connectedAgentCount } from '../utils/agentHelpers'
import { useAttention } from '../hooks/useAttention'
import { useTrafficAggregate } from '../hooks/useTrafficAggregate'
import { useAuthState } from '../context/useAuthState'
import AttentionList from '../components/dashboard/AttentionList.vue'
import HealthHero from '../components/dashboard/HealthHero.vue'
import NodeHealthOverviewCard from '../components/dashboard/NodeHealthOverviewCard.vue'
import HotServicesOverviewCard from '../components/dashboard/HotServicesOverviewCard.vue'
import OnboardingChecklist from '../components/dashboard/OnboardingChecklist.vue'
import QuickLaunchBar from '../components/dashboard/QuickLaunchBar.vue'
import DashboardTrafficModule from '../components/traffic/DashboardTrafficModule.vue'
import BaseButton from '../components/base/BaseButton.vue'
import PageHeader from '../components/base/PageHeader.vue'
import { agentNeedsUpgrade, buildAttentionItems } from '../components/dashboard/attentionItems'
import { summarizeTrafficUsage } from '../utils/trafficStats'
import { normalizeOnboardingState, reopenOnboardingChecklist, useOnboardingPreference } from '../components/dashboard/onboardingState'
import {
  ATTENTION_NODES_PAGE_SIZE,
  onboardingNodeIssue,
  agentsPageQueryOptions,
  fleetCountsQueryOptions,
  onboardingServicesQueryOptions,
  hotServicesQueryOptions
} from '../components/dashboard/fleetQueries'

const { t, locale } = useI18n()
const { hasToken } = useAuthState()
const authed = computed(() => Boolean(hasToken.value))

// ---- Nodes: server counts plus only the nodes that need attention ----
// One paged /agents request carries the counts of every status and the
// first offline nodes; failed and upgrade nodes are asked for only when the
// counts say there are any. No full node list.
const fleet = useQuery({
  ...fleetCountsQueryOptions(),
  enabled: authed,
  refetchInterval: 30_000,
  placeholderData: (previous) => previous
})
const counts = computed(() => fleet.data.value?.counts || null)
const failedNodes = useQuery({
  ...agentsPageQueryOptions({ page: 1, pageSize: ATTENTION_NODES_PAGE_SIZE, status: 'failed' }),
  enabled: computed(() => authed.value && Number(counts.value?.failed) > 0),
  refetchInterval: 30_000
})
const upgradeNodes = useQuery({
  ...agentsPageQueryOptions({ page: 1, pageSize: ATTENTION_NODES_PAGE_SIZE, status: 'upgrade' }),
  enabled: computed(() => authed.value && Number(counts.value?.upgrade) > 0),
  refetchInterval: 30_000
})

const agentsLoading = computed(() => Boolean(fleet.isLoading?.value))
const failedPageError = computed(() => counts.value?.failed > 0 && failedNodes.isError.value)
const upgradePageError = computed(() => counts.value?.upgrade > 0 && upgradeNodes.isError.value)
const agentsLoadError = computed(() => fleet.isError.value || failedPageError.value || upgradePageError.value)
const agentsErrorMessage = computed(() =>
  fleet.error?.value?.message || failedNodes.error?.value?.message || upgradeNodes.error?.value?.message || t('overview.agentsErrorFallback')
)
const retryingAgents = computed(() => fleet.isFetching.value || failedNodes.isFetching.value || upgradeNodes.isFetching.value)

function retryAgents() {
  if (failedPageError.value) failedNodes.refetch()
  if (upgradePageError.value) upgradeNodes.refetch()
  return fleet.refetch()
}

const nodeTotal = computed(() => (counts.value ? Number(counts.value.all) || 0 : null))
const onlineCount = computed(() => connectedAgentCount(counts.value))
const offlineNodesList = computed(() => (Array.isArray(fleet.data.value?.items) ? fleet.data.value.items : []))
const failedNodesList = computed(() => (Number(counts.value?.failed) > 0 && Array.isArray(failedNodes.data.value?.items) ? failedNodes.data.value.items : []))
const upgradeAgents = computed(() => (Number(counts.value?.upgrade) > 0 ? (upgradeNodes.data.value?.items || []).filter(agentNeedsUpgrade) : []))

const { data: systemInfo } = useSystemInfo()
const trafficEnabled = computed(() => !!systemInfo.value && systemInfo.value.traffic_stats_enabled !== false)

// ---- Attention summary ----
const {
  data: attentionData,
  dataUpdatedAt: attentionUpdatedAt,
  isError: attentionIsError,
  isFetching: attentionIsFetching,
  refetch: refetchAttention
} = useAttention()
const attention = computed(() => (attentionData.value?.ok ? attentionData.value : null))
const attentionFailed = computed(() => Boolean(attentionIsError?.value) || attentionData.value?.ok === false)
const attentionLoading = computed(() => !attention.value && !attentionFailed.value)
const attentionRetrying = computed(() => Boolean(attentionIsFetching?.value))

// ---- Services (counts from /dashboard/attention) ----
const serviceSummary = computed(() => attention.value?.services || null)
const attentionServicesTotal = computed(() =>
  typeof serviceSummary.value?.total === 'number' ? serviceSummary.value.total : null
)
const attentionServicesList = computed(() =>
  Array.isArray(serviceSummary.value?.attention) ? serviceSummary.value.attention : []
)

const onboardingPref = useOnboardingPreference()
const onboardingState = computed(() => normalizeOnboardingState(onboardingPref.value))

// The onboarding "access confirmed" step and its links look at one short
// services page, only while the checklist can still show.
const loadingServiceSample = computed(() =>
  authed.value && onboardingState.value.started && !onboardingState.value.dismissed && (attentionServicesTotal.value || 0) > 0
)
const servicesQuery = useQuery({
  ...onboardingServicesQueryOptions(),
  enabled: loadingServiceSample
})
const servicesList = computed(() => (Array.isArray(servicesQuery.data?.value?.items) ? servicesQuery.data.value.items : []))

const nodeIssue = computed(() => onboardingNodeIssue(counts.value, upgradeAgents.value))
const onboardingLoaded = computed(() => (
  counts.value != null && !agentsLoadError.value && !attentionFailed.value &&
  attentionServicesTotal.value != null && !upgradeNodes.isLoading.value
))
const showDetails = ref(false)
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

const zeroServices = computed(() => onboardingLoaded.value && attentionServicesTotal.value === 0)
const detailsVisible = computed(() => !zeroServices.value || onboardingState.value.dismissed || showDetails.value || agentsLoadError.value)

const showEmptyServicesGuide = computed(() =>
  zeroServices.value && onboardingState.value.dismissed
)

// ---- Key numbers & traffic ----
// Same query as the trend below in its default state, so it is loaded once.
const trafficTotals = useTrafficAggregate('', computed(() => authed.value && trafficEnabled.value && detailsVisible.value), 'day')
const trafficAgents = computed(() => (Array.isArray(trafficTotals.data.value?.agents) ? trafficTotals.data.value.agents : []))
const trafficSummary = computed(() => (
  Array.isArray(trafficTotals.data.value?.agents) ? summarizeTrafficUsage(trafficTotals.data.value.agents) : null
))
const trafficUsed = computed(() => (
  Array.isArray(trafficTotals.data.value?.agents) ? (trafficSummary.value?.used ?? 0) : null
))
const nodeCounts = computed(() => (agentsLoadError.value ? null : counts.value))
const certsTotal = computed(() => (typeof attention.value?.certs_total === 'number' ? attention.value.certs_total : null))
const expiringCertsCount = computed(() => Number(attention.value?.expiring_certs?.count) || 0)

// ---- Bottom situational snapshot: single lightweight page_size=5 services query ----
const hotServicesEnabled = computed(() =>
  authed.value && detailsVisible.value && (
    (attentionServicesTotal.value || 0) > 0 ||
    (attentionFailed.value && (nodeTotal.value || 0) > 0)
  )
)
const hotServicesQuery = useQuery({
  ...hotServicesQueryOptions('-traffic'),
  enabled: hotServicesEnabled,
  refetchInterval: 30_000,
  placeholderData: (previous) => previous
})
const hotServicesList = computed(() => (Array.isArray(hotServicesQuery.data?.value?.items) ? hotServicesQuery.data.value.items : []))
const hotServicesLoading = computed(() => Boolean(
  hotServicesEnabled.value && (hotServicesQuery.isPending?.value || hotServicesQuery.isLoading?.value)
))
const hotServicesCardLoading = computed(() => Boolean(hotServicesLoading.value || attentionLoading.value))
const hotServicesErrorMessage = computed(() => (
  hotServicesEnabled.value && hotServicesQuery.isError?.value
    ? (hotServicesQuery.error?.value?.message || t('overview.hotServices.errorFallback'))
    : ''
))
const hotServicesRetrying = computed(() => Boolean(hotServicesQuery.isFetching?.value))

const showSituationalRow = computed(() => (
  (attentionServicesTotal.value || 0) > 0 || ((nodeTotal.value || 0) > 0 && attentionServicesTotal.value !== 0)
))

// Counts come from the server; the loaded rows (at most
// ATTENTION_NODES_PAGE_SIZE per status) only supply names and links.
const attentionItems = computed(() => buildAttentionItems(attention.value, {
  offline: { count: counts.value?.offline, nodes: fleet.data.value?.items },
  sync: { count: counts.value?.failed, nodes: failedNodesList.value },
  upgrade: { count: counts.value?.upgrade, nodes: upgradeAgents.value },
  names: new Map(trafficAgents.value.map((agent) => [agent.agent_id, agent.name]))
}))
const criticalCount = computed(() => attentionItems.value.filter((item) => item.severity === 'danger').length)
const attentionSummary = computed(() => {
  const count = attentionItems.value.length
  const danger = criticalCount.value
  return t(danger ? 'overview.attentionList.summaryDanger' : 'overview.attentionList.summary', { count, danger }, count)
})
const dashboard = ref(null)
const trafficPanel = ref(null)
const attentionPanel = ref(null)

function focusAttention() {
  attentionPanel.value?.focusFirst?.()
}

const refreshing = ref(false)
// When the numbers were last loaded belongs to the refresh action.
const refreshTitle = computed(() => {
  const time = attentionUpdatedAt?.value
  if (!time || !attention.value || attentionFailed.value) return t('overview.refresh')
  const updated = new Date(time).toLocaleTimeString(locale.value, { hour: '2-digit', minute: '2-digit', second: '2-digit', hour12: false })
  return `${t('overview.refresh')} · ${t('overview.updated', { time: updated })}`
})

async function focusDashboardAction() {
  await nextTick()
  const action = dashboard.value?.querySelector('.dashboard__resume, .quick-launch__card, [data-testid="dashboard-publish-service"]')
  action?.focus({ preventScroll: true })
  action?.scrollIntoView?.({ block: 'nearest' })
}

function openTrafficRanking() {
  if (typeof trafficPanel.value?.openRanking === 'function') {
    trafficPanel.value.openRanking()
    return
  }
  dashboard.value?.querySelector('[data-testid="dashboard-traffic"]')?.scrollIntoView?.({ behavior: 'smooth', block: 'start' })
}

async function refreshOverview() {
  if (refreshing.value) return
  refreshing.value = true
  const options = { cancelRefetch: false }
  try {
    await Promise.allSettled([
      refetchAttention?.(options),
      fleet.refetch(options),
      counts.value?.failed > 0 && failedNodes.refetch(options),
      counts.value?.upgrade > 0 && upgradeNodes.refetch(options),
      loadingServiceSample.value && servicesQuery.refetch(options),
      hotServicesEnabled.value && hotServicesQuery.refetch(options),
      trafficEnabled.value && detailsVisible.value && trafficTotals.refetch(options),
      trafficPanel.value?.refresh?.(options)
    ])
  } finally {
    refreshing.value = false
  }
}

const allClear = computed(() =>
  !attentionItems.value.length && !attentionFailed.value && !agentsLoadError.value &&
  !attentionLoading.value && !agentsLoading.value && nodeTotal.value !== 0
)
</script>

<style scoped>
.dashboard {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-4);
  min-width: 0;
  container-type: inline-size;
}

.dashboard > :deep(.page-header) { margin-bottom: 0; }

@container (min-width: 660px) {
  .dashboard :deep(.page-header__main) {
    display: flex;
    align-items: center;
    gap: var(--space-5);
  }

  .dashboard :deep(.page-header__description) { display: flex; }
}

.dashboard__summary {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1-5);
  padding: 0;
  border: 0;
  border-radius: var(--radius-xs);
  background: transparent;
  color: var(--color-text-secondary);
  font: inherit;
  line-height: 1.6;
  cursor: pointer;
}

.dashboard__summary .i-ph-warning-circle-fill { color: var(--color-warning-text); }
.dashboard__summary .dashboard__critical { color: var(--color-danger-text); }
.dashboard__summary .i-ph-arrow-down { font-size: 0.75rem; }
.dashboard__summary:hover { color: var(--color-primary); }

.dashboard .dashboard__refresh {
  padding: 0;
  min-width: var(--control-height-md);
  color: var(--color-text-secondary);
  background: var(--color-bg-surface);
  border-color: var(--color-border-default);
  box-shadow: var(--shadow-xs);
}

.dashboard .dashboard__refresh:hover:not(:disabled) {
  color: var(--color-text-primary);
  border-color: var(--color-border-strong);
  background: var(--color-bg-hover);
}

.dashboard__btn-icon { font-size: 1rem; }
.dashboard__refresh .dashboard__btn-icon { font-size: 1.125rem; }
.is-refreshing { animation: refresh 0.8s linear infinite; }
@keyframes refresh { to { transform: rotate(360deg); } }

@media (prefers-reduced-motion: reduce) {
  .is-refreshing { animation: none; }
}

.dashboard__details {
  display: inline-flex;
  align-items: center;
  gap: var(--space-2);
  justify-self: start;
  min-height: 2rem;
  padding: var(--space-1) var(--space-3);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-md);
  background: var(--color-bg-surface);
  box-shadow: var(--shadow-xs);
  font: inherit;
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
  color: var(--color-text-secondary);
  cursor: pointer;
  transition:
    color var(--duration-fast) var(--ease-default),
    border-color var(--duration-fast) var(--ease-default),
    background-color var(--duration-fast) var(--ease-default);
}

.dashboard__details:hover {
  color: var(--color-text-primary);
  border-color: var(--color-border-strong);
  background: var(--color-bg-hover);
}

.dashboard__details:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.dashboard__notice {
  padding: 0.0625rem var(--space-1-5);
  border-radius: var(--radius-xs);
  background: var(--color-warning-soft);
  border: 1px solid var(--color-warning-border);
  color: var(--color-warning-text);
  font-family: var(--font-mono);
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
}

.dashboard__resume { justify-self: start; }

#dashboard-details,
.dashboard__grid,
.dashboard__situational {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-4);
  align-items: start;
}

.dashboard__traffic { min-width: 0; }

/* Throughput trend leads visually on the wide side while preserving DOM order
   (health-hero -> attention-list -> traffic-module) for a11y & mobile stack. */
@container (min-width: 840px) {
  .dashboard__grid--split {
    grid-template-columns: minmax(0, 1.42fr) minmax(22rem, 1fr);
    gap: var(--space-4);
    align-items: stretch;
  }
  .dashboard__grid--split > .dashboard__traffic {
    grid-column: 1;
    grid-row: 1;
  }
  .dashboard__grid--split > .dashboard__attention {
    grid-column: 2;
    grid-row: 1;
  }
  .dashboard__situational {
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: var(--space-4);
    align-items: stretch;
  }
}

@container (max-width: 520px) {
  .dashboard .dashboard__refresh { min-width: 2.5rem; min-height: 2.5rem; }
}

@container (max-width: 320px) {
  .dashboard :deep(.page-header) { gap: var(--space-2); }
  .dashboard :deep(.page-header__actions .btn--primary) { padding-inline: var(--space-2); }
  .dashboard :deep(.page-header__actions .btn--primary .dashboard__btn-icon) { display: none; }
}

@media (max-width: 640px) {
  .dashboard, #dashboard-details, .dashboard__grid, .dashboard__situational { gap: var(--space-3); }
}
</style>
