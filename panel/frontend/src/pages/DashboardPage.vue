<template>
  <div class="dashboard">
    <PageHeader :title="t('overview.title')">
      <template v-if="attentionServicesTotal > 0" #actions>
        <BaseButton to="/services/new" data-testid="dashboard-publish-service">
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
    />

    <!-- Quick-start scenario grid shown in zero-service empty state to eliminate lower-page blank space -->
    <section
      v-if="zeroServices && !onboardingState.dismissed && !agentsLoadError"
      class="dashboard__quickstart"
      :aria-label="t('overview.onboarding.quickStartTitle')"
      data-testid="dashboard-quick-start"
    >
      <div class="dashboard__quickstart-head">
        <h3 class="dashboard__quickstart-title">{{ t('overview.onboarding.quickStartTitle') }}</h3>
        <p class="dashboard__quickstart-desc">{{ t('overview.onboarding.quickStartDesc') }}</p>
      </div>
      <div class="dashboard__quickstart-grid">
        <RouterLink class="dashboard__quickstart-card" :to="{ path: '/services/new', query: { kind: 'web' } }" data-testid="dashboard-quick-web">
          <span class="dashboard__quickstart-icon i-ph-globe" aria-hidden="true"></span>
          <strong class="dashboard__quickstart-card-title">{{ t('overview.onboarding.quickWebTitle') }}</strong>
          <p class="dashboard__quickstart-card-desc">{{ t('overview.onboarding.quickWebDesc') }}</p>
          <span class="dashboard__quickstart-cta">
            {{ t('overview.emptyServicesWeb') }}
            <span class="i-ph-arrow-right" aria-hidden="true"></span>
          </span>
        </RouterLink>

        <RouterLink class="dashboard__quickstart-card" :to="{ path: '/services/new', query: { kind: 'port' } }" data-testid="dashboard-quick-port">
          <span class="dashboard__quickstart-icon i-ph-plugs-connected" aria-hidden="true"></span>
          <strong class="dashboard__quickstart-card-title">{{ t('overview.onboarding.quickPortTitle') }}</strong>
          <p class="dashboard__quickstart-card-desc">{{ t('overview.onboarding.quickPortDesc') }}</p>
          <span class="dashboard__quickstart-cta">
            {{ t('overview.emptyServicesPort') }}
            <span class="i-ph-arrow-right" aria-hidden="true"></span>
          </span>
        </RouterLink>

        <RouterLink class="dashboard__quickstart-card" to="/agents" data-testid="dashboard-quick-nodes">
          <span class="dashboard__quickstart-icon i-ph-hard-drives" aria-hidden="true"></span>
          <strong class="dashboard__quickstart-card-title">{{ t('overview.onboarding.quickNodeTitle') }}</strong>
          <p class="dashboard__quickstart-card-desc">{{ t('overview.onboarding.quickNodeDesc') }}</p>
          <span class="dashboard__quickstart-cta">
            {{ t('overview.onboarding.quickNodeAction') }}
            <span class="i-ph-arrow-right" aria-hidden="true"></span>
          </span>
        </RouterLink>
      </div>
    </section>

    <!-- No services and the checklist was skipped: keep publishing one click away -->
    <SectionCard
      v-if="showEmptyServicesGuide && !nodeIssue"
      class="dashboard__empty-services"
      data-testid="dashboard-empty-services"
    >
      <EmptyState
        compact
        illustration="services"
        :title="t('overview.emptyServicesTitle')"
        :description="t('overview.emptyServicesDesc')"
      >
        <template #action>
          <BaseButton
            :to="{ path: '/services/new', query: { kind: 'web' } }"
            data-testid="dashboard-empty-add-web"
          >
            {{ t('overview.emptyServicesWeb') }}
          </BaseButton>
          <BaseButton
            :to="{ path: '/services/new', query: { kind: 'port' } }"
            variant="secondary"
            data-testid="dashboard-empty-add-port"
          >
            {{ t('overview.emptyServicesPort') }}
          </BaseButton>
        </template>
      </EmptyState>
    </SectionCard>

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
      @click="showDetails = !showDetails"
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
        :severity="topSeverity(attentionItems)"
        :services="heroServices"
        :nodes="heroNodes"
        :certs="heroCerts"
      >
        <AttentionList
          v-if="showAttentionList"
          :items="attentionItems"
          :loading="attentionLoading"
          :error="attentionFailed"
          :retrying="attentionRetrying"
          @retry="refetchAttention?.()"
        />
      </HealthHero>

      <!-- Only the nodes that need attention, or a one-line summary -->
      <NodeHealthPanel
        :agents="attentionCandidates"
        :total="nodeTotal"
        :attention-total="attentionNodeTotal"
        :loading="agentsLoading"
        :error="agentsLoadError"
        :error-message="agentsErrorMessage"
        :retrying="retryingAgents"
        @retry="retryAgents"
      />

      <!-- Secondary: traffic trends and TOP -->
      <DashboardTrafficModule v-if="trafficEnabled && detailsVisible" class="dashboard__traffic" />
    </div>
  </div>
</template>

<script setup>
import { computed, ref } from 'vue'
import { RouterLink } from 'vue-router'
import { useQuery } from '@tanstack/vue-query'
import { useI18n } from '../i18n'
import { useSystemInfo } from '../hooks/useSystemInfo'
import { useAttention } from '../hooks/useAttention'
import { useAuthState } from '../context/useAuthState'
import AttentionList from '../components/dashboard/AttentionList.vue'
import HealthHero from '../components/dashboard/HealthHero.vue'
import NodeHealthPanel from '../components/dashboard/NodeHealthPanel.vue'
import OnboardingChecklist from '../components/dashboard/OnboardingChecklist.vue'
import DashboardTrafficModule from '../components/traffic/DashboardTrafficModule.vue'
import BaseButton from '../components/base/BaseButton.vue'
import EmptyState from '../components/base/EmptyState.vue'
import PageHeader from '../components/base/PageHeader.vue'
import SectionCard from '../components/base/SectionCard.vue'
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

const { t } = useI18n()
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
  isError: attentionIsError,
  isFetching: attentionIsFetching,
  refetch: refetchAttention
} = useAttention()
const attention = computed(() => (attentionData.value?.ok ? attentionData.value : null))
const attentionFailed = computed(() => Boolean(attentionIsError?.value) || attentionData.value?.ok === false)
const attentionLoading = computed(() => !attention.value && !attentionFailed.value)
const attentionRetrying = computed(() => Boolean(attentionIsFetching?.value))

const attentionItems = computed(() => buildAttentionItems(attention.value, upgradeAgents.value, { upgradeCount: upgradeTotal.value }))

// ---- Services (counts from /dashboard/attention) ----
const serviceSummary = computed(() => attention.value?.services || null)
const attentionServicesTotal = computed(() =>
  typeof serviceSummary.value?.total === 'number' ? serviceSummary.value.total : null
)

const onboardingPref = useOnboardingPreference()
const onboardingState = computed(() => normalizeOnboardingState(onboardingPref.value))

// The onboarding "access confirmed" step and its links look at one short
// services page, only while the checklist can still show.
const servicesQuery = useQuery({
  ...onboardingServicesQueryOptions(),
  enabled: computed(() => authed.value && onboardingState.value.started && !onboardingState.value.dismissed && (attentionServicesTotal.value || 0) > 0)
})
const servicesList = computed(() => (Array.isArray(servicesQuery.data?.value?.items) ? servicesQuery.data.value.items : []))

const { data: systemInfo } = useSystemInfo()
const trafficEnabled = computed(() => !!systemInfo.value && systemInfo.value.traffic_stats_enabled !== false)

const nodeIssue = computed(() => onboardingNodeIssue(counts.value, upgradeAgents.value))
const onboardingLoaded = computed(() => (
  counts.value != null && !fleet.isError.value && !attentionFailed.value &&
  attentionServicesTotal.value != null && !upgradeNodes.isLoading.value
))
const showDetails = ref(false)
const zeroServices = computed(() => onboardingLoaded.value && attentionServicesTotal.value === 0)
const detailsVisible = computed(() => !zeroServices.value || onboardingState.value.dismissed || showDetails.value || agentsLoadError.value)

const showEmptyServicesGuide = computed(() =>
  zeroServices.value && onboardingState.value.dismissed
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

const heroNodes = computed(() => {
  if (agentsLoading.value || agentsLoadError.value || !counts.value) return { online: null, total: null }
  // Server counts with the attention list's semantics: offline is only the
  // offline status; sync-failed nodes are connected and named apart.
  return {
    online: onlineCount.value,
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
.dashboard__details {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  width: 100%;
  min-height: 2.75rem;
  padding: var(--space-2) var(--space-3);
  border: 0;
  background: transparent;
  border-radius: var(--radius-control);
  font: inherit;
  color: var(--color-text-secondary);
  cursor: pointer;
}
.dashboard__details:hover { background: var(--color-bg-hover); }
.dashboard__details > span:last-child { margin-left: auto; }
.dashboard__notice { color: var(--color-warning-text); font-size: var(--text-sm); }
.dashboard__resume { align-self: flex-start; }
.dashboard,
#dashboard-details {
  display: flex;
  flex-direction: column;
  gap: var(--space-5);
  min-width: 0;
}

.dashboard > :deep(.page-header) {
  margin-bottom: 0;
}

.dashboard__btn-icon {
  width: 1rem;
  height: 1rem;
}

.dashboard__quickstart {
  display: grid;
  gap: var(--space-3);
  min-width: 0;
}

.dashboard__quickstart-head {
  display: grid;
  gap: 2px;
}

.dashboard__quickstart-title {
  margin: 0;
  font-size: var(--text-base);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
}

.dashboard__quickstart-desc {
  margin: 0;
  font-size: var(--text-sm);
  color: var(--color-text-secondary);
}

.dashboard__quickstart-grid {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: var(--space-3-5);
  min-width: 0;
}

.dashboard__quickstart-card {
  display: flex;
  flex-direction: column;
  gap: var(--space-2);
  min-width: 0;
  padding: var(--space-4);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-card);
  background: var(--color-bg-surface);
  box-shadow: var(--shadow-surface);
  text-decoration: none;
  color: inherit;
  transition: border-color var(--duration-fast) var(--ease-default), box-shadow var(--duration-fast) var(--ease-default), transform var(--duration-fast) var(--ease-default);
}

.dashboard__quickstart-card:hover {
  border-color: var(--color-border-strong);
  box-shadow: var(--shadow-surface-hover);
  transform: translateY(-1px);
}

.dashboard__quickstart-card:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.dashboard__quickstart-icon {
  width: 1.375rem;
  height: 1.375rem;
  color: var(--color-primary);
}

.dashboard__quickstart-card-title {
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
}

.dashboard__quickstart-card-desc {
  margin: 0;
  font-size: var(--text-xs);
  line-height: 1.55;
  color: var(--color-text-secondary);
}

.dashboard__quickstart-cta {
  margin-top: auto;
  padding-top: var(--space-1);
  display: inline-flex;
  align-items: center;
  gap: var(--space-1);
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
  color: var(--color-primary);
}

@media (max-width: 900px) {
  .dashboard__quickstart-grid {
    grid-template-columns: minmax(0, 1fr);
  }
}

@media (max-width: 640px) {
  .dashboard {
    gap: var(--space-4);
  }
}
</style>
