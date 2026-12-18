<template>
  <div class="agent-traffic" data-testid="detail-tab-traffic">
    <SectionCard :title="t('agents.detail.traffic.summaryTitle')" heading-tag="h2" data-testid="detail-traffic-summary">
      <template #actions>
        <BaseBadge data-testid="traffic-tab-health-badge" :tone="traffic.healthBadge.tone" size="sm">{{ traffic.healthBadge.label }}</BaseBadge>
      </template>
      <TrafficSummaryCards
        :summary="traffic.summary"
        :direction="traffic.policyForm.direction"
        :network-metrics="networkMetrics"
        :loading="traffic.summaryLoading"
        @open-analysis="scrollTo('breakdown')"
        @open-management="scrollTo('policy')"
      />
    </SectionCard>

    <SectionCard :title="t('agents.detail.traffic.trendTitle')" heading-tag="h2" data-testid="detail-traffic-trend">
      <template #actions>
        <div class="agent-traffic__granularity" role="group" :aria-label="t('agents.detail.traffic.granularityAria')">
          <button
            v-for="option in traffic.granularityOptions"
            :key="option.value"
            class="traffic-trend__mode"
            :class="{ 'traffic-trend__mode--active': traffic.granularity === option.value }"
            type="button"
            :aria-pressed="traffic.granularity === option.value ? 'true' : 'false'"
            @click="traffic.granularity = option.value"
          >
            {{ option.label }}
          </button>
        </div>
      </template>
      <div class="agent-traffic__chart">
        <TrafficTrendChart
          :points="traffic.trendPoints"
          :granularity="traffic.granularity"
          :quota-bytes="traffic.summary.monthly_quota_bytes ?? null"
          :refresh-key="refreshKey"
          :loading="traffic.trendLoading"
          :empty-title="t('agents.detail.traffic.trendEmpty')"
        />
      </div>
    </SectionCard>

    <SectionCard
      ref="breakdownRef"
      :title="t('agents.detail.traffic.breakdownTitle')"
      heading-tag="h2"
      data-testid="traffic-analysis-section-breakdown"
    >
      <template #title>
        {{ t('agents.detail.traffic.breakdownTitle') }}
        <InfoTip :content="t('agents.detail.traffic.breakdownDesc')" />
      </template>
      <div class="agent-traffic__context" data-testid="traffic-analysis-context">
        <div class="agent-traffic__context-main">
          <span class="agent-traffic__context-label">{{ t('agents.detail.traffic.analysisTotalLabel') }}</span>
          <span class="agent-traffic__context-value">{{ traffic.usedDisplay }}</span>
        </div>
        <span class="agent-traffic__context-hint">{{ traffic.quotaHint }}</span>
      </div>
      <div data-testid="traffic-analysis-breakdown-panel">
        <TrafficBreakdownTable :tabs="traffic.breakdownTabs" :clickable="true" @click-row="openTrend" />
      </div>
    </SectionCard>

    <SectionCard
      ref="policyRef"
      :title="t('agents.detail.traffic.policySectionTitle')"
      heading-tag="h2"
      data-testid="traffic-management-section-policy"
    >
      <template #description>{{ t('agents.detail.traffic.policySectionLead') }}</template>
      <div class="agent-traffic__context" data-testid="traffic-management-context">
        <div class="agent-traffic__context-main">
          <span class="agent-traffic__context-label">{{ t('agents.detail.traffic.remainingLabel') }}</span>
          <span class="agent-traffic__context-value">{{ traffic.remainingDisplay }}</span>
        </div>
        <span
          class="agent-traffic__context-hint"
          :class="{
            'agent-traffic__context-hint--alert': traffic.managementTone === 'alert',
            'agent-traffic__context-hint--muted': traffic.managementTone === 'muted',
          }"
        >{{ traffic.managementHint }}</span>
      </div>
      <TrafficPolicyForm v-model="traffic.policyForm" :saving="traffic.savingPolicy" @save="traffic.savePolicy" />
    </SectionCard>

    <SectionCard
      :title="t('agents.detail.traffic.historySectionTitle')"
      heading-tag="h2"
      data-testid="traffic-management-section-history"
    >
      <template #description>{{ t('agents.detail.traffic.historySectionLead') }}</template>
      <TrafficHistoryManager
        :policy="traffic.policyForm"
        :calibrating="traffic.calibrating"
        :cleaning="traffic.cleaning"
        @calibrate="calibrateModalVisible = true"
        @calibrate-zero="openConfirm('calibrate-zero')"
        @cleanup="openConfirm('cleanup')"
      />
    </SectionCard>

    <TrafficTrendModal
      v-model:visible="trendModal.visible"
      :agent-id="agentId"
      :scope-type="trendModal.scopeType"
      :scope-id="trendModal.scopeId"
      :scope-label="trendModal.scopeLabel"
      :direction="traffic.policyForm.direction"
    />
    <TrafficCalibrateModal
      v-model:visible="calibrateModalVisible"
      :agent-id="agentId"
      :current-used-bytes="traffic.summary.used_bytes ?? 0"
      :cycle-start="traffic.summary.cycle_start ?? ''"
      :cycle-end="traffic.summary.cycle_end ?? ''"
      @confirm="traffic.calibrate"
    />
    <DeleteConfirmDialog
      :show="confirm.visible"
      :title="confirm.title"
      :message="confirm.message"
      :confirm-text="confirm.confirmText"
      :loading="confirm.loading"
      @confirm="runConfirm"
      @cancel="confirm.visible = false"
    />
  </div>
</template>

<script setup>
import { computed, nextTick, ref } from 'vue'
import { useI18n } from '../../../i18n/index.js'
import BaseBadge from '../../base/BaseBadge.vue'
import InfoTip from '../../base/InfoTip.vue'
import SectionCard from '../../base/SectionCard.vue'
import DeleteConfirmDialog from '../../DeleteConfirmDialog.vue'
import TrafficBreakdownTable from '../../traffic/TrafficBreakdownTable.vue'
import TrafficCalibrateModal from '../../traffic/TrafficCalibrateModal.vue'
import TrafficHistoryManager from '../../traffic/TrafficHistoryManager.vue'
import TrafficPolicyForm from '../../traffic/TrafficPolicyForm.vue'
import TrafficSummaryCards from '../../traffic/TrafficSummaryCards.vue'
import TrafficTrendChart from '../../traffic/TrafficTrendChart.vue'
import TrafficTrendModal from '../../traffic/TrafficTrendModal.vue'

const props = defineProps({
  agentId: { type: String, required: true },
  traffic: { type: Object, required: true },
  metrics: { type: Object, default: () => ({}) },
  refreshKey: { type: [Number, String], default: 0 },
})

const { t } = useI18n()

const networkMetrics = computed(() => props.metrics?.network || null)
const breakdownRef = ref(null)
const policyRef = ref(null)
const calibrateModalVisible = ref(false)
const trendModal = ref({ visible: false, scopeType: '', scopeId: '', scopeLabel: '' })
const confirm = ref({ visible: false, type: '', title: '', message: '', confirmText: '', loading: false })

const CONFIRM_KEYS = {
  'calibrate-zero': ['calibrateZeroTitle', 'calibrateZeroMessage', 'calibrateZeroConfirm'],
  cleanup: ['cleanupTitle', 'cleanupMessage', 'cleanupConfirm'],
}

function openConfirm(type) {
  const [title, message, confirmText] = CONFIRM_KEYS[type]
  confirm.value = {
    visible: true,
    type,
    title: t(`agents.detail.traffic.${title}`),
    message: t(`agents.detail.traffic.${message}`),
    confirmText: t(`agents.detail.traffic.${confirmText}`),
    loading: false,
  }
}

async function runConfirm() {
  confirm.value.loading = true
  try {
    if (confirm.value.type === 'calibrate-zero') await props.traffic.calibrate(0)
    else if (confirm.value.type === 'cleanup') await props.traffic.cleanup()
  } finally {
    confirm.value.visible = false
    confirm.value.loading = false
  }
}

function openTrend(row) {
  trendModal.value = {
    visible: true,
    scopeType: row.scope_type,
    scopeId: row.scope_id,
    scopeLabel: row.label || props.traffic.breakdownLabel(row),
  }
}

// Bring a section into view (from the summary's Analyze / Manage links or
// from the overview tab).
async function scrollTo(section) {
  await nextTick()
  const target = section === 'policy' ? policyRef.value : breakdownRef.value
  const el = target?.$el
  if (el && typeof el.scrollIntoView === 'function') {
    el.scrollIntoView({ behavior: 'smooth', block: 'start' })
  }
}

defineExpose({ scrollTo })
</script>

<style scoped>
.agent-traffic {
  display: grid;
  gap: var(--space-4);
}

.agent-traffic__granularity {
  display: inline-flex;
  gap: 2px;
  padding: 2px;
  border-radius: var(--radius-pill);
  background: var(--color-bg-subtle);
}

.traffic-trend__mode {
  min-width: 2.5rem;
  min-height: 1.75rem;
  padding: 0 var(--space-2-5);
  border: 0;
  border-radius: var(--radius-pill);
  background: transparent;
  color: var(--color-text-secondary);
  font: inherit;
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  cursor: pointer;
  transition: background-color var(--duration-fast) var(--ease-default), color var(--duration-fast) var(--ease-default);
}

.traffic-trend__mode:hover {
  color: var(--color-text-primary);
}

.traffic-trend__mode:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.traffic-trend__mode--active {
  background: var(--color-bg-surface);
  color: var(--color-primary);
  box-shadow: var(--shadow-xs);
}

.agent-traffic__chart {
  height: clamp(11rem, 32vw, 16rem);
  min-height: 0;
  overflow: hidden;
}

.agent-traffic__chart :deep(.traffic-trend-chart) {
  height: 100%;
}

.agent-traffic__context {
  display: flex;
  flex-wrap: wrap;
  align-items: flex-end;
  justify-content: space-between;
  gap: var(--space-2) var(--space-4);
  padding: var(--space-3) var(--space-4);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
}

.agent-traffic__context-main {
  display: grid;
  gap: 2px;
  min-width: 0;
}

.agent-traffic__context-label {
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
}

.agent-traffic__context-value {
  color: var(--color-text-primary);
  font-size: var(--text-2xl);
  font-weight: var(--font-semibold);
  font-variant-numeric: tabular-nums;
  line-height: var(--leading-tight);
}

.agent-traffic__context-hint {
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
}

.agent-traffic__context-hint--alert {
  color: var(--color-danger-text, var(--color-danger));
  font-weight: var(--font-semibold);
}

.agent-traffic__context-hint--muted {
  color: var(--color-text-tertiary);
}

@media (max-width: 640px) {
  .agent-traffic__chart {
    height: clamp(10rem, 48vw, 13rem);
  }
}
</style>
