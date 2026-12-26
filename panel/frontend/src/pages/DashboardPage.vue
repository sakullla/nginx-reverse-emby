<template>
  <div ref="dashboard" class="dashboard">
    <PageHeader :title="t('overview.title')">
      <template v-if="detailsVisible" #actions>
        <span v-if="updatedTime" class="dashboard__updated tabular-nums">
          {{ t('overview.updated', { time: updatedTime }) }}
        </span>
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
          <span class="i-ph-arrows-clockwise dashboard__btn-icon" :class="{ 'is-refreshing': refreshing }" aria-hidden="true"></span>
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
      <QuickLaunchBar first-service />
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
      <span class="i-ph-pulse" aria-hidden="true"></span>
      {{ t('overview.onboarding.details') }}
      <span v-if="attentionItems.length" class="dashboard__notice">
        {{ t('overview.onboarding.notices', { count: attentionItems.length }) }}
      </span>
      <span :class="showDetails ? 'i-ph-caret-up' : 'i-ph-caret-down'" aria-hidden="true"></span>
    </button>

    <div v-show="detailsVisible" id="dashboard-details">
      <HealthHero
        :state="heroState"
        :attention-count="attentionItems.length"
        :critical-count="criticalCount"
        :severity="topSeverity(attentionItems)"
        :services="heroServices"
        :nodes="heroNodes"
        :certs="heroCerts"
        @review="reviewIssues"
      />

      <div
        v-if="trafficEnabled || showAttentionList || !nodesSynced"
        class="dashboard__grid"
        :class="{
          'dashboard__grid--split': showAttentionList && trafficEnabled,
          'dashboard__grid--no-traffic': !trafficEnabled
        }"
      >
        <div v-if="showAttentionList || !nodesSynced" class="dashboard__operations">
          <AttentionList
            v-if="showAttentionList"
            ref="attentionPanel"
            :items="attentionItems"
            :loading="attentionLoading"
            :error="attentionFailed"
            :retrying="attentionRetrying"
            @retry="refetchAttention?.()"
          />

          <NodeHealthPanel
            v-if="!nodesSynced"
            :agents="attentionCandidates"
            :total="nodeTotal"
            :attention-total="attentionNodeTotal"
            :loading="agentsLoading || loadingNodeDetails"
            :error="agentsLoadError"
            :error-message="agentsErrorMessage"
            :retrying="retryingAgents"
            :pending="Number(counts?.pending) || 0"
            @retry="retryAgents"
          />
        </div>

        <DashboardTrafficModule
          v-if="trafficEnabled && detailsVisible"
          ref="trafficPanel"
          class="dashboard__traffic"
          :stacked="showAttentionList"
        />
      </div>

      <!-- Compact 1-click template publishing bar when services exist or checklist was dismissed -->
      <QuickLaunchBar v-if="showQuickLaunch" />
    </div>
  </div>
</template>

<script setup>
import { computed, nextTick, ref } from 'vue'
import { useQuery } from '@tanstack/vue-query'
import { useI18n } from '../i18n'
import { useSystemInfo } from '../hooks/useSystemInfo'
import { useAttention } from '../hooks/useAttention'
import { useAuthState } from '../context/useAuthState'
import AttentionList from '../components/dashboard/AttentionList.vue'
import HealthHero from '../components/dashboard/HealthHero.vue'
import NodeHealthPanel from '../components/dashboard/NodeHealthPanel.vue'
import OnboardingChecklist from '../components/dashboard/OnboardingChecklist.vue'
import QuickLaunchBar from '../components/dashboard/QuickLaunchBar.vue'
import DashboardTrafficModule from '../components/traffic/DashboardTrafficModule.vue'
import BaseButton from '../components/base/BaseButton.vue'
import PageHeader from '../components/base/PageHeader.vue'
import { agentNeedsUpgrade, buildAttentionItems, topSeverity } from '../components/dashboard/attentionItems'
import { getAgentSyncStatus } from '../utils/syncStatus'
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
const loadingNodeDetails = computed(() => failedNodes.isLoading.value || upgradeNodes.isLoading.value)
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
const attentionCandidates = computed(() => {
  const seen = new Set()
  const out = []
  for (const agent of [
    ...(fleet.data.value?.items || []),
    ...(Number(counts.value?.failed) > 0 ? failedNodes.data.value?.items || [] : []),
    ...upgradeAgents.value
  ]) {
    if (!agent?.id || seen.has(agent.id)) continue
    seen.add(agent.id)
    out.push(agent)
  }
  return out
})
// Counts come from the server; the loaded rows (≤ ATTENTION_NODES_PAGE_SIZE
// per status) only supply names and links.
const upgradeTotal = computed(() => Math.max(0, Number(counts.value?.upgrade) || 0))
// Distinct nodes needing attention: offline + failed (exclusive statuses)
// plus upgrade nodes that are neither. When every upgrade node is loaded the
// overlap is exact; otherwise the overlap seen on the loaded page is removed
// and the result is capped at the node total.
const attentionNodeTotal = computed(() => {
  if (!counts.value) return null
  const down = (Number(counts.value.offline) || 0) + (Number(counts.value.failed) || 0)
  const upgrade = upgradeTotal.value
  if (!upgrade) return down
  const overlap = upgradeAgents.value.filter((agent) => ['offline', 'failed'].includes(getAgentSyncStatus(agent))).length
  const total = down + upgrade - overlap
  const all = Number(counts.value.all)
  return Number.isFinite(all) && all > 0 ? Math.min(total, all) : total
})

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

const attentionItems = computed(() => buildAttentionItems(attention.value, upgradeAgents.value, { upgradeCount: upgradeTotal.value }))
const criticalCount = computed(() => attentionItems.value.filter(item => item.severity === 'danger').length)
const attentionPanel = ref(null)
const dashboard = ref(null)
const trafficPanel = ref(null)
const refreshing = ref(false)
const updatedTime = computed(() => {
  const time = attentionUpdatedAt?.value
  if (!time || !attention.value || attentionFailed.value) return ''
  return new Date(time).toLocaleTimeString(locale.value, { hour: '2-digit', minute: '2-digit', second: '2-digit', hour12: false })
})

function reviewIssues() {
  attentionPanel.value?.reviewAll()
}

async function focusDashboardAction() {
  await nextTick()
  const action = dashboard.value?.querySelector('.dashboard__resume, .quick-launch__card, [data-testid="dashboard-publish-service"]')
  action?.focus({ preventScroll: true })
  action?.scrollIntoView?.({ block: 'nearest' })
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

const { data: systemInfo } = useSystemInfo()
const trafficEnabled = computed(() => !!systemInfo.value && systemInfo.value.traffic_stats_enabled !== false)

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

const showQuickLaunch = computed(() =>
  !agentsLoadError.value
  && !nodeIssue.value
  && (attentionServicesTotal.value || 0) > 0
)

// ---- Health hero ----
const heroState = computed(() => {
  if (attentionItems.value.length) return 'attention'
  if (attentionFailed.value || agentsLoadError.value) return 'error'
  if (attentionLoading.value || agentsLoading.value) return 'loading'
  if (zeroServices.value) return 'empty'
  return 'clear'
})

const showAttentionList = computed(() =>
  attentionItems.value.length > 0 || attentionFailed.value || attentionLoading.value
)

const heroServices = computed(() => {
  const summary = serviceSummary.value
  if (summary && typeof summary.total === 'number') {
    return { total: summary.total, web: Number(summary.web) || 0, port: Number(summary.port) || 0 }
  }
  return { total: null, web: 0, port: 0 }
})

const nodesSynced = computed(() => Boolean(
  nodeTotal.value && !agentsLoading.value && !agentsLoadError.value &&
  !attentionNodeTotal.value && !Number(counts.value?.pending)
))

const heroNodes = computed(() => {
  if (agentsLoading.value || agentsLoadError.value || !counts.value) return { online: null, total: null }
  // Server counts with the attention list's semantics: offline is only the
  // offline status; sync-failed nodes are connected and named apart.
  return {
    online: onlineCount.value,
    synced: nodesSynced.value,
    total: nodeTotal.value,
    offline: Number(counts.value.offline) || 0,
    failed: Number(counts.value.failed) || 0
  }
})

const heroCerts = computed(() => ({
  total: typeof attention.value?.certs_total === 'number' ? attention.value.certs_total : null,
  expiring: Number(attention.value?.expiring_certs?.count) || 0
}))
</script>

<style scoped>
.dashboard {
  --dashboard-gap: clamp(var(--space-3), 1.25vw, var(--space-5));
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-5);
  min-width: 0;
  container-type: inline-size;
}

.dashboard > :deep(.page-header) { margin-bottom: 0; }
.dashboard__updated {
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
  margin-right: var(--space-1);
}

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
  width: 100%;
  min-height: 2.875rem;
  padding: var(--space-2) var(--space-4);
  border: 0;
  background: var(--color-bg-surface);
  box-shadow: var(--shadow-surface);
  border-radius: var(--radius-card);
  font: inherit;
  font-weight: var(--font-medium);
  color: var(--color-text-secondary);
  cursor: pointer;
}

.dashboard__details:hover { color: var(--color-primary); }
.dashboard__details > span:last-child { margin-left: auto; }
.dashboard__notice { color: var(--color-warning-text); font-size: var(--text-sm); }
.dashboard__resume { justify-self: start; }

#dashboard-details,
.dashboard__grid,
.dashboard__operations {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--dashboard-gap);
  align-items: start;
  align-content: start;
}

.dashboard__grid { grid-template-areas: 'traffic' 'operations'; }
.dashboard__grid:has(> .dashboard__traffic:only-child) { grid-template-areas: 'traffic'; }
.dashboard__operations { grid-area: operations; }
.dashboard__traffic { grid-area: traffic; min-width: 0; }

.dashboard__grid--split {
  grid-template-areas: 'traffic operations';
  grid-template-columns: minmax(0, 1.86fr) minmax(21.25rem, 1fr);
}

.dashboard__grid--no-traffic {
  grid-template-areas: 'operations';
}
.dashboard__grid--no-traffic .dashboard__operations:has(.attention-list) {
  grid-template-columns: repeat(2, minmax(0, 1fr));
}

@container (max-width: 900px) {
  .dashboard__grid--split, .dashboard__grid--no-traffic {
    grid-template-columns: minmax(0, 1fr);
    grid-template-areas: none;
  }
  .dashboard__grid--split .dashboard__operations,
  .dashboard__grid--no-traffic .dashboard__operations { display: contents; }
  .dashboard__grid--split .dashboard__traffic { grid-area: auto; }
  .dashboard__operations > :deep(.node-health) { order: 1; }
}

@container (max-width: 520px) {
  .dashboard__updated { display: none; }
  .dashboard .dashboard__refresh { min-width: 2.625rem; min-height: 2.625rem; }
}

@container (max-width: 320px) {
  .dashboard :deep(.page-header) { gap: var(--space-2); }
  .dashboard :deep(.page-header__actions .btn--primary) { padding-inline: var(--space-2); }
  .dashboard :deep(.page-header__actions .btn--primary .dashboard__btn-icon) { display: none; }
}

@media (max-width: 640px) {
  .dashboard { gap: var(--space-4); }
}
</style>
