<template>
  <div class="dashboard">
    <header class="dashboard__header animate-fade-in-up">
      <div class="dashboard__header-text">
        <h1 class="dashboard__title">{{ t('overview.title') }}</h1>
        <p class="dashboard__subtitle">{{ t('overview.subtitle') }}</p>
      </div>
      <div class="dashboard__header-actions">
        <HelpMenuButton :completed-steps="onboardingCompletedSteps" />
        <RouterLink
          to="/services/new"
          class="btn btn--primary btn--sm"
          data-testid="dashboard-publish-service"
        >
          <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" aria-hidden="true">
            <line x1="12" y1="5" x2="12" y2="19" />
            <line x1="5" y1="12" x2="19" y2="12" />
          </svg>
          <span>{{ t('overview.publishService') }}</span>
        </RouterLink>
      </div>
    </header>

    <!-- Data-driven first-run checklist: online node -> publish first service -> verify access -->
    <OnboardingChecklist
      class="dashboard__onboarding card-enter"
      :agents="agents || []"
      :services="servicesList"
      :services-total="attentionServicesTotal"
      :loaded="onboardingLoaded"
    />

    <!-- Primary health summary: attention bar + service/cluster metrics + node tiles -->
    <AttentionBar
      :attention="attention"
      :agents="agents || []"
      :error="attentionFailed"
      class="dashboard__attention card-enter stagger-1"
      @retry="refetchAttention"
    />

    <!-- Loading state -->
    <SkeletonList v-if="isLoading" variant="cards" :count="3" :label="t('overview.loadingLabel')" />

    <!-- Error state -->
    <ErrorState
      v-else-if="agentsLoadError"
      class="card-enter"
      data-testid="dashboard-agents-error"
      :title="t('overview.agentsErrorTitle')"
      :message="agentsErrorMessage"
      :retrying="retryingAgents"
      @retry="retryAgents"
    />

    <!-- Empty nodes state -->
    <EmptyState
      v-else-if="!agents?.length"
      class="card-enter"
      data-testid="dashboard-empty-nodes"
      :title="t('overview.emptyNodesTitle')"
      :description="t('overview.emptyNodesDesc')"
    >
      <template #icon>
        <svg width="48" height="48" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" aria-hidden="true">
          <ellipse cx="12" cy="5" rx="9" ry="3" />
          <path d="M21 12c0 1.66-4 3-9 3s-9-1.34-9-3" />
          <path d="M3 5v14c0 1.66 4 3 9 3s9-1.34 9-3V5" />
        </svg>
      </template>
      <template #action>
        <RouterLink to="/agents" class="btn btn--primary">{{ t('overview.emptyNodesAction') }}</RouterLink>
      </template>
    </EmptyState>

    <template v-else>
      <div
        class="dashboard__health card-enter stagger-2"
        :class="{ 'dashboard__health--compact': isFewAgents }"
      >
        <section class="dashboard__health-cell">
          <ClusterMetricsCard
            :agents="agents || []"
            :service-summary="serviceSummary"
            :certs-total="certsTotal"
            :certs-expiring="expiringCount"
            :default-agent-id="defaultAgentId"
          />
        </section>
        <section class="dashboard__health-cell">
          <div class="dashboard__nodes-header">
            <h2 class="dashboard__nodes-title">{{ t('overview.nodesTitle') }}</h2>
            <RouterLink to="/agents" class="dashboard__nodes-link">{{ t('overview.viewAllNodes') }} →</RouterLink>
          </div>
          <AgentStatusTiles :agents="displayedAgents" :detailed="isFewAgents" />
        </section>
      </div>

      <!-- Empty services prompt when nodes exist but no services are published yet -->
      <section
        v-if="showEmptyServicesGuide"
        class="dashboard__empty-services card-enter stagger-2"
        data-testid="dashboard-empty-services"
      >
        <div class="dashboard__empty-services-text">
          <h2 class="dashboard__empty-services-title">{{ t('overview.emptyServicesTitle') }}</h2>
          <p class="dashboard__empty-services-desc">{{ t('overview.emptyServicesDesc') }}</p>
        </div>
        <div class="dashboard__empty-services-actions">
          <RouterLink
            :to="{ path: '/services/new', query: { kind: 'web' } }"
            class="btn btn--primary btn--sm"
            data-testid="dashboard-empty-add-web"
          >
            {{ t('overview.emptyServicesWeb') }}
          </RouterLink>
          <RouterLink
            :to="{ path: '/services/new', query: { kind: 'port' } }"
            class="btn btn--secondary btn--sm"
            data-testid="dashboard-empty-add-port"
          >
            {{ t('overview.emptyServicesPort') }}
          </RouterLink>
        </div>
      </section>
    </template>

    <!-- Second tier: Traffic trends + Top traffic (by node / by service) -->
    <DashboardTrafficModule v-if="trafficEnabled" class="card-enter stagger-3" />
  </div>
</template>

<script setup>
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import { useI18n } from '../i18n'
import { useSystemInfo } from '../hooks/useSystemInfo'
import { useAgents } from '../hooks/useAgents'
import { useAttention } from '../hooks/useAttention'
import { useAllServices } from '../hooks/useServices'
import AttentionBar from '../components/dashboard/AttentionBar.vue'
import OnboardingChecklist from '../components/dashboard/OnboardingChecklist.vue'
import AgentStatusTiles from '../components/dashboard/AgentStatusTiles.vue'
import ClusterMetricsCard from '../components/dashboard/ClusterMetricsCard.vue'
import DashboardTrafficModule from '../components/traffic/DashboardTrafficModule.vue'
import HelpMenuButton from '../components/help/HelpMenuButton.vue'
import SkeletonList from '../components/base/SkeletonList.vue'
import EmptyState from '../components/base/EmptyState.vue'
import ErrorState from '../components/base/ErrorState.vue'
import { normalizeOnboardingState, useOnboardingPreference } from '../components/dashboard/onboardingState'

const { t } = useI18n()

const {
  data: agents,
  isLoading,
  isError: agentsIsError,
  error: agentsError,
  isFetching: agentsIsFetching,
  refetch: refetchAgents
} = useAgents()

const agentsLoadError = computed(() => Boolean(agentsIsError?.value) && !(agents.value?.length))
const agentsErrorMessage = computed(() => agentsError?.value?.message || t('overview.agentsErrorFallback'))
const retryingAgents = computed(() => Boolean(agentsIsFetching?.value))

function retryAgents() {
  return refetchAgents?.()
}

const { data: attentionData, isError: attentionIsError, refetch: refetchAttention } = useAttention()
const attention = computed(() => (attentionData.value?.ok ? attentionData.value : null))
const attentionFailed = computed(() => !!attentionIsError?.value || attentionData.value?.ok === false)

const servicesQuery = useAllServices()
const servicesList = computed(() => (Array.isArray(servicesQuery.data?.value) ? servicesQuery.data.value : []))
const servicesLoaded = computed(() => !servicesQuery.isLoading?.value)

const { data: systemInfo } = useSystemInfo()
const trafficEnabled = computed(() => !!systemInfo.value && systemInfo.value.traffic_stats_enabled !== false)

const displayedAgents = computed(() => (agents.value || []).slice(0, 12))

const isFewAgents = computed(() => {
  const count = (agents.value || []).length
  return count > 0 && count <= 4
})

const defaultAgentId = computed(() => {
  const list = agents.value || []
  if (!list.length) return ''
  const online = list.find((a) => a.status === 'online')
  return online?.id || list[0].id
})

const certsTotal = computed(() => attention.value?.certs_total || 0)
const expiringCount = computed(() => attention.value?.expiring_certs?.count || 0)
const serviceSummary = computed(() => attention.value?.services || null)
const attentionServicesTotal = computed(() =>
  typeof serviceSummary.value?.total === 'number' ? serviceSummary.value.total : null
)

const agentServicesTotal = computed(() =>
  (agents.value || []).reduce((sum, agent) => {
    if (agent?.services_count && typeof agent.services_count === 'object') {
      return sum + (Number(agent.services_count.web) || 0) + (Number(agent.services_count.port) || 0)
    }
    return sum + (Number(agent?.http_rules_count) || 0) + (Number(agent?.l4_rules_count) || 0)
  }, 0)
)

const effectiveServiceCount = computed(() =>
  Math.max(servicesList.value.length, attentionServicesTotal.value || 0, agentServicesTotal.value)
)

const onboardingLoaded = computed(() => !isLoading.value && !agentsLoadError.value && servicesLoaded.value)

const showEmptyServicesGuide = computed(() =>
  onboardingLoaded.value && (agents.value || []).length > 0 && effectiveServiceCount.value === 0
)

const onboardingPref = useOnboardingPreference()
const onboardingCompletedSteps = computed(() => {
  const hasOnline = (agents.value || []).some((a) => a?.status === 'online')
  const hasSvc = effectiveServiceCount.value > 0
  const state = normalizeOnboardingState(onboardingPref.value)
  const confirmed = servicesList.value.some((svc) =>
    svc?.client_check?.confirmed === true ||
    svc?.state?.client_check?.confirmed === true ||
    (Array.isArray(svc?.checks) && svc.checks.some((check) => check?.kind === 'client_check' && check?.status === 'ok'))
  )
  const verified = hasSvc && (confirmed || state.verifyDone)
  return (hasOnline ? 1 : 0) + (hasSvc ? 1 : 0) + (verified ? 1 : 0)
})
</script>

<style scoped>
.dashboard {
  margin: 0 auto;
}

.dashboard__header {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: var(--space-4);
  margin-bottom: var(--space-5);
}

.dashboard__header-text {
  min-width: 0;
}

.dashboard__header-actions {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: var(--space-2);
  flex-shrink: 0;
}

.dashboard__title {
  font-size: var(--text-2xl);
  font-weight: var(--font-bold);
  color: var(--color-text-primary);
  margin: 0 0 var(--space-1);
  letter-spacing: -0.03em;
}

.dashboard__subtitle {
  font-size: var(--text-sm);
  color: var(--color-text-tertiary);
  margin: 0;
}

.dashboard__onboarding {
  margin-bottom: var(--space-4);
}

.dashboard__attention {
  margin-bottom: var(--space-4);
}

.dashboard__health {
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(0, 2.2fr);
  gap: var(--space-4);
  margin-bottom: var(--space-4);
}

.dashboard__health--compact {
  grid-template-columns: minmax(0, 1fr) minmax(0, 1fr);
  align-items: start;
}

.dashboard__health-cell {
  background: var(--color-bg-panel, var(--color-bg-surface));
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-card);
  box-shadow: var(--shadow-xs);
  padding: var(--space-5);
  min-width: 0;
}

.dashboard__nodes-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-3);
  margin-bottom: var(--space-3);
}

.dashboard__nodes-title {
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
  margin: 0;
}

.dashboard__nodes-link {
  display: inline-flex;
  align-items: center;
  padding: 0.25rem 0.5rem;
  border-radius: var(--radius-sm);
  font-size: 0.8125rem;
  color: var(--color-primary);
  text-decoration: none;
  font-weight: var(--font-medium);
  transition: background var(--duration-fast) var(--ease-default),
    color var(--duration-fast) var(--ease-default);
}

.dashboard__nodes-link:hover {
  color: var(--color-primary-hover);
  background: var(--color-primary-subtle);
}

.dashboard__empty-services {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: var(--space-4);
  padding: var(--space-4) var(--space-5);
  margin-bottom: var(--space-4);
  background: var(--color-bg-panel, var(--color-bg-surface));
  border: 1px dashed var(--color-border-strong);
  border-radius: var(--radius-card);
}

.dashboard__empty-services-text {
  min-width: 0;
  flex: 1 1 16rem;
}

.dashboard__empty-services-title {
  margin: 0 0 0.2rem;
  font-size: var(--text-base);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
}

.dashboard__empty-services-desc {
  margin: 0;
  font-size: var(--text-sm);
  color: var(--color-text-tertiary);
}

.dashboard__empty-services-actions {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-2);
  flex-shrink: 0;
}

@media (max-width: 1024px) {
  .dashboard__health {
    grid-template-columns: 1fr;
  }
}

@media (max-width: 768px) {
  .dashboard__header {
    flex-direction: column;
    align-items: stretch;
  }
}

@media (max-width: 640px) {
  .dashboard__title {
    font-size: var(--text-xl);
  }
}
</style>
