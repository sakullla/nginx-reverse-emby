<template>
  <div class="dashboard">
    <PageHeader :title="t('overview.title')" :description="t('overview.subtitle')">
      <template #actions>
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
      :loaded="onboardingLoaded"
    />

    <!-- No services and the checklist was skipped: keep publishing one click away -->
    <SectionCard
      v-if="showEmptyServicesGuide"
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

    <!-- Is everything OK, and what needs me -->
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
    <DashboardTrafficModule v-if="trafficEnabled" class="dashboard__traffic" />
  </div>
</template>

<script setup>
import { computed } from 'vue'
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
import { normalizeOnboardingState, useOnboardingPreference } from '../components/dashboard/onboardingState'
import {
  ATTENTION_NODES_PAGE_SIZE,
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
const agentsLoadError = computed(() => Boolean(fleet.isError?.value) && !counts.value)
const agentsErrorMessage = computed(() => fleet.error?.value?.message || t('overview.agentsErrorFallback'))
const retryingAgents = computed(() => Boolean(fleet.isFetching?.value))

function retryAgents() {
  return fleet.refetch?.()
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
const attentionFailed = computed(() => !attention.value && (Boolean(attentionIsError?.value) || attentionData.value?.ok === false))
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
  enabled: computed(() => authed.value && !onboardingState.value.dismissed && (attentionServicesTotal.value || 0) > 0)
})
const servicesList = computed(() => (Array.isArray(servicesQuery.data?.value?.items) ? servicesQuery.data.value.items : []))

const { data: systemInfo } = useSystemInfo()
const trafficEnabled = computed(() => !!systemInfo.value && systemInfo.value.traffic_stats_enabled !== false)

const onboardingLoaded = computed(() => (
  !agentsLoading.value && !agentsLoadError.value && attentionServicesTotal.value != null
))
const zeroServices = computed(() => onboardingLoaded.value && attentionServicesTotal.value === 0)

const showEmptyServicesGuide = computed(() =>
  zeroServices.value && onboardingState.value.dismissed
)

// ---- Health hero ----
const heroState = computed(() => {
  if (attentionItems.value.length) return 'attention'
  if (attentionFailed.value) return 'error'
  if (attentionLoading.value) return 'loading'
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
.dashboard {
  display: flex;
  flex-direction: column;
  gap: var(--space-5);
  margin: 0 auto;
}

.dashboard > :deep(.page-header) {
  margin-bottom: 0;
}

.dashboard__btn-icon {
  width: 1rem;
  height: 1rem;
}

@media (max-width: 640px) {
  .dashboard {
    gap: var(--space-4);
  }
}
</style>
