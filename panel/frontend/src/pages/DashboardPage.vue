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
      :agents="agents || []"
      :services="servicesList"
      :services-total="attentionServicesTotal"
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
      :agents="agents || []"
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
import { useI18n } from '../i18n'
import { useSystemInfo } from '../hooks/useSystemInfo'
import { useAgents } from '../hooks/useAgents'
import { useAttention } from '../hooks/useAttention'
import { useAllServices } from '../hooks/useServices'
import AttentionList from '../components/dashboard/AttentionList.vue'
import HealthHero from '../components/dashboard/HealthHero.vue'
import NodeHealthPanel from '../components/dashboard/NodeHealthPanel.vue'
import OnboardingChecklist from '../components/dashboard/OnboardingChecklist.vue'
import DashboardTrafficModule from '../components/traffic/DashboardTrafficModule.vue'
import BaseButton from '../components/base/BaseButton.vue'
import EmptyState from '../components/base/EmptyState.vue'
import PageHeader from '../components/base/PageHeader.vue'
import SectionCard from '../components/base/SectionCard.vue'
import { buildAttentionItems, topSeverity } from '../components/dashboard/attentionItems'
import { normalizeOnboardingState, useOnboardingPreference } from '../components/dashboard/onboardingState'

const { t } = useI18n()

// ---- Nodes ----
const {
  data: agents,
  isLoading,
  isError: agentsIsError,
  error: agentsError,
  isFetching: agentsIsFetching,
  refetch: refetchAgents
} = useAgents()

const agentsLoading = computed(() => Boolean(isLoading?.value))
const agentsLoadError = computed(() => Boolean(agentsIsError?.value) && !(agents.value?.length))
const agentsErrorMessage = computed(() => agentsError?.value?.message || t('overview.agentsErrorFallback'))
const retryingAgents = computed(() => Boolean(agentsIsFetching?.value))

function retryAgents() {
  return refetchAgents?.()
}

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

const attentionItems = computed(() => buildAttentionItems(attention.value, agents.value || []))

// ---- Services ----
const servicesQuery = useAllServices()
const servicesList = computed(() => (Array.isArray(servicesQuery.data?.value) ? servicesQuery.data.value : []))
const servicesLoaded = computed(() => !servicesQuery.isLoading?.value)

const { data: systemInfo } = useSystemInfo()
const trafficEnabled = computed(() => !!systemInfo.value && systemInfo.value.traffic_stats_enabled !== false)

const serviceSummary = computed(() => attention.value?.services || null)
const attentionServicesTotal = computed(() =>
  typeof serviceSummary.value?.total === 'number' ? serviceSummary.value.total : null
)

function agentKindCount(agent, kind) {
  if (agent?.services_count && typeof agent.services_count === 'object') {
    return Number(agent.services_count[kind]) || 0
  }
  return kind === 'web' ? (Number(agent?.http_rules_count) || 0) : (Number(agent?.l4_rules_count) || 0)
}

const agentServicesTotal = computed(() =>
  (agents.value || []).reduce((sum, agent) => sum + agentKindCount(agent, 'web') + agentKindCount(agent, 'port'), 0)
)

const effectiveServiceCount = computed(() =>
  Math.max(servicesList.value.length, attentionServicesTotal.value || 0, agentServicesTotal.value)
)

const onboardingLoaded = computed(() => !agentsLoading.value && !agentsLoadError.value && servicesLoaded.value)
const zeroServices = computed(() => onboardingLoaded.value && effectiveServiceCount.value === 0)

const onboardingPref = useOnboardingPreference()
const showEmptyServicesGuide = computed(() =>
  zeroServices.value && normalizeOnboardingState(onboardingPref.value).dismissed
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
  if (!servicesLoaded.value || servicesQuery.isError?.value) return { total: null, web: 0, port: 0 }
  const list = servicesList.value
  return {
    total: list.length,
    web: list.filter((service) => service?.kind === 'web').length,
    port: list.filter((service) => service?.kind === 'port').length
  }
})

const heroNodes = computed(() => {
  if (agentsLoading.value || agentsLoadError.value) return { online: null, total: null }
  const list = agents.value || []
  return { online: list.filter((agent) => agent?.status === 'online').length, total: list.length }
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
