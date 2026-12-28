<template>
  <div ref="dashboard" class="dashboard">
    <PageHeader :title="t('overview.title')">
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
        :nodes="nodeCounts"
        :certs="certsTotal"
        :traffic="trafficUsed"
        :show-traffic="trafficEnabled"
        @open-traffic="openTrafficRanking"
      />

      <div class="dashboard__grid" :class="{ 'dashboard__grid--split': trafficEnabled && !allClear }">
        <AttentionList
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
    </div>
  </div>
</template>

<script setup>
import { computed, nextTick, ref } from 'vue'
import { useQuery } from '@tanstack/vue-query'
import { useI18n } from '../i18n'
import { useSystemInfo } from '../hooks/useSystemInfo'
import { useAttention } from '../hooks/useAttention'
import { useTrafficAggregate } from '../hooks/useTrafficAggregate'
import { useAuthState } from '../context/useAuthState'
import AttentionList from '../components/dashboard/AttentionList.vue'
import HealthHero from '../components/dashboard/HealthHero.vue'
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
  onboardingServicesQueryOptions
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
const onlineCount = computed(() => (counts.value ? Number(counts.value.online) || 0 : null))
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

// Counts come from the server; the loaded rows (at most
// ATTENTION_NODES_PAGE_SIZE per status) only supply names and links.
const attentionItems = computed(() => buildAttentionItems(attention.value, {
  offline: { count: counts.value?.offline, nodes: fleet.data.value?.items },
  sync: { count: counts.value?.failed, nodes: Number(counts.value?.failed) > 0 ? failedNodes.data.value?.items : [] },
  upgrade: { count: counts.value?.upgrade, nodes: upgradeAgents.value },
  names: new Map((trafficTotals.data.value?.agents || []).map((agent) => [agent.agent_id, agent.name]))
}))
const dashboard = ref(null)
const trafficPanel = ref(null)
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
      trafficEnabled.value && detailsVisible.value && trafficTotals.refetch(options),
      trafficPanel.value?.refresh?.(options)
    ])
  } finally {
    refreshing.value = false
  }
}

// ---- Services (counts from /dashboard/attention) ----
const serviceSummary = computed(() => attention.value?.services || null)
const attentionServicesTotal = computed(() =>
  typeof serviceSummary.value?.total === 'number' ? serviceSummary.value.total : null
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

// ---- Key numbers ----
// Same query as the trend below in its default state, so it is loaded once.
const trafficTotals = useTrafficAggregate('', computed(() => authed.value && trafficEnabled.value && detailsVisible.value), 'day')
const trafficUsed = computed(() => {
  const agents = trafficTotals.data.value?.agents
  return Array.isArray(agents) ? summarizeTrafficUsage(agents)?.used ?? 0 : null
})
const nodeCounts = computed(() => (agentsLoadError.value ? null : counts.value))
const certsTotal = computed(() => (typeof attention.value?.certs_total === 'number' ? attention.value.certs_total : null))
const allClear = computed(() =>
  !attentionItems.value.length && !attentionFailed.value && !agentsLoadError.value &&
  !attentionLoading.value && !agentsLoading.value && nodeTotal.value !== 0
)
</script>

<style scoped>
.dashboard {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--page-gap);
  min-width: 0;
  container-type: inline-size;
}

.dashboard > :deep(.page-header) { margin-bottom: 0; }

.dashboard .dashboard__refresh {
  padding: 0;
  min-width: var(--control-height-md);
  color: var(--color-text-secondary);
}

.dashboard__btn-icon { font-size: 1rem; }
.dashboard__refresh .dashboard__btn-icon { font-size: 1.125rem; }
.is-refreshing { animation: refresh 0.8s linear infinite; }
@keyframes refresh { to { transform: rotate(360deg); } }

.dashboard__details {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  justify-self: start;
  min-height: 2.25rem;
  padding: 0;
  border: 0;
  background: transparent;
  font: inherit;
  font-weight: var(--font-medium);
  color: var(--color-text-secondary);
  cursor: pointer;
}

.dashboard__details:hover { color: var(--color-primary); }
.dashboard__notice { color: var(--color-warning-text); font-size: var(--text-sm); }
.dashboard__resume { justify-self: start; }

#dashboard-details,
.dashboard__grid {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--page-gap);
  align-items: start;
}

.dashboard__traffic { min-width: 0; }

/* The trend is wide and problems stay in view next to it; on narrow pages
   problems come first. */
@container (min-width: 901px) {
  .dashboard__grid--split {
    grid-template-areas: 'traffic attention';
    grid-template-columns: minmax(0, 1.8fr) minmax(20rem, 1fr);
    gap: var(--space-10);
  }
  .dashboard__grid--split > .dashboard__traffic { grid-area: traffic; }
  .dashboard__grid--split > .dashboard__attention { grid-area: attention; }
}

@container (max-width: 520px) {
  .dashboard .dashboard__refresh { min-width: 2.625rem; min-height: 2.625rem; }
}

@container (max-width: 320px) {
  .dashboard :deep(.page-header) { gap: var(--space-2); }
  .dashboard :deep(.page-header__actions .btn--primary) { padding-inline: var(--space-2); }
  .dashboard :deep(.page-header__actions .btn--primary .dashboard__btn-icon) { display: none; }
}

@media (max-width: 640px) {
  .dashboard, #dashboard-details, .dashboard__grid { gap: var(--space-6); }
}
</style>
