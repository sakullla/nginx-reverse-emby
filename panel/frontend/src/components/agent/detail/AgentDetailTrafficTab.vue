<template>
  <div class="agent-traffic" data-testid="detail-tab-traffic">
    <div class="agent-traffic__surface">
      <SectionCard :title="t('agents.detail.traffic.summaryTitle')" heading-tag="h2" data-testid="detail-traffic-summary">
        <template v-if="!traffic.summaryFailed && traffic.healthBadge.tone === 'danger'" #actions>
          <BaseBadge data-testid="traffic-tab-health-badge" :tone="traffic.healthBadge.tone" size="sm">{{ traffic.healthBadge.label }}</BaseBadge>
        </template>
        <ErrorState
          v-if="traffic.summaryFailed"
          compact
          data-testid="traffic-summary-error"
          :title="t('agents.detail.traffic.summaryError')"
          :retry-label="t('common.retry')"
          :retrying="traffic.summaryRetrying"
          @retry="traffic.retrySummary"
        />
        <TrafficSummaryCards
          v-else
          :summary="traffic.summary"
          :direction="traffic.savedPolicy.direction"
          :network-metrics="networkMetrics"
          :loading="traffic.summaryLoading"
          @open-analysis="scrollTo('breakdown')"
          @open-management="scrollTo('policy')"
        />
      </SectionCard>

      <SectionCard :title="t('agents.detail.traffic.trendTitle')" heading-tag="h2" data-testid="detail-traffic-trend">
        <template #actions>
          <TrafficTableToggle
            v-if="!traffic.trendFailed && traffic.trendPoints.length"
            v-model="asTable"
            data-testid="node-traffic-table"
          />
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
        <ErrorState
          v-if="traffic.trendFailed"
          compact
          data-testid="traffic-trend-error"
          :title="t('agents.detail.traffic.trendError')"
          :retry-label="t('common.retry')"
          :retrying="traffic.trendRetrying"
          @retry="traffic.retryTrend"
        />
        <div v-else class="agent-traffic__chart">
          <TrafficTrendChart
            :as-table="asTable"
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
        v-if="!traffic.summaryFailed"
        ref="breakdownRef"
        tabindex="-1"
        :title="t('agents.detail.traffic.breakdownTitle')"
        heading-tag="h2"
        data-testid="traffic-analysis-section-breakdown"
      >
        <template #title>
          {{ t('agents.detail.traffic.breakdownTitle') }}
          <InfoTip :content="t('agents.detail.traffic.breakdownDesc')" />
        </template>
        <template v-if="!traffic.summaryLoading" #actions>
          <span class="agent-traffic__context" data-testid="traffic-analysis-context">
            {{ t('agents.detail.traffic.analysisTotalLabel') }} {{ traffic.usedDisplay }}
          </span>
        </template>
        <div data-testid="traffic-analysis-breakdown-panel">
          <TrafficBreakdownTable :tabs="traffic.breakdownTabs" :clickable="true" @click-row="openTrend" />
        </div>
      </SectionCard>
    </div>

    <details
      ref="policyRef"
      class="agent-traffic__management"
      :open="managementOpen"
      @toggle="managementOpen = $event.target.open"
    >
      <summary class="agent-traffic__toggle" data-testid="traffic-management-toggle">
        {{ t('agents.detail.traffic.managementTitle') }}
        <span
          class="agent-traffic__context"
          :class="{ 'is-alert': traffic.dirty || traffic.managementTone === 'alert' }"
          data-testid="traffic-management-context"
        >{{ traffic.dirty ? t('agents.detail.traffic.unsaved') : traffic.managementHint }}</span>
        <span class="i-ph-caret-down agent-traffic__caret" aria-hidden="true" />
      </summary>

      <ErrorState
        v-if="traffic.policyFailed"
        compact
        data-testid="traffic-policy-error"
        :title="t('agents.detail.traffic.policyError')"
        :retry-label="t('common.retry')"
        :retrying="traffic.policyRetrying"
        @retry="traffic.retryPolicy"
      />
      <p v-else-if="traffic.policyLoading" role="status">{{ t('common.loading') }}</p>
      <template v-else>
        <section class="agent-traffic__policy" data-testid="traffic-management-section-policy">
          <TrafficPolicyForm
            v-model="traffic.policyForm"
            :show-interval="!local"
            :saving="traffic.savingPolicy"
            :dirty="traffic.dirty"
            :error="traffic.policyError"
            @update:model-value="traffic.policyError = ''"
            @reset="traffic.resetPolicy"
            @save="traffic.savePolicy"
          />
        </section>

        <section class="agent-traffic__history" data-testid="traffic-management-section-history">
          <h2>{{ t('agents.detail.traffic.historySectionTitle') }}</h2>
          <TrafficHistoryManager
            :policy="traffic.savedPolicy"
            :calibrating="traffic.calibrating || traffic.summaryFailed || traffic.summaryLoading || traffic.savingPolicy"
            :cleaning="traffic.cleaning || traffic.savingPolicy"
            @calibrate="openCalibration"
            @calibrate-zero="openConfirm('calibrate-zero')"
            @cleanup="openConfirm('cleanup')"
          />
        </section>
      </template>
    </details>

    <TrafficTrendModal
      v-model:visible="trendModal.visible"
      :agent-id="agentId"
      :scope-type="trendModal.scopeType"
      :scope-id="trendModal.scopeId"
      :scope-label="trendModal.scopeLabel"
      :direction="traffic.savedPolicy.direction"
    />
    <TrafficCalibrateModal
      v-model:visible="calibrateModalVisible"
      :agent-id="agentId"
      :current-used-bytes="traffic.summary.used_bytes ?? 0"
      :cycle-start="traffic.summary.cycle_start ?? ''"
      :cycle-end="traffic.summary.cycle_end ?? ''"
      :saving="traffic.calibrating"
      :error="calibrateError"
      @confirm="submitCalibration"
    />
    <DeleteConfirmDialog
      :show="confirm.visible"
      :title="confirm.title"
      :message="confirm.message"
      :confirm-text="confirm.confirmText"
      :loading="confirm.loading"
      :error="confirm.error"
      @confirm="runConfirm"
      @cancel="confirm.visible = false"
    />
  </div>
</template>

<script setup>
import { computed, nextTick, ref } from 'vue'
import { useI18n } from '../../../i18n/index.js'
import BaseBadge from '../../base/BaseBadge.vue'
import ErrorState from '../../base/ErrorState.vue'
import TrafficTableToggle from '../../traffic/TrafficTableToggle.vue'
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
  local: { type: Boolean, default: false },
  traffic: { type: Object, required: true },
  metrics: { type: Object, default: () => ({}) },
  refreshKey: { type: [Number, String], default: 0 },
})

const { t } = useI18n()

const networkMetrics = computed(() => props.metrics?.network || null)
const breakdownRef = ref(null)
const policyRef = ref(null)
const managementOpen = ref(props.traffic.dirty)
const asTable = ref(false)
const calibrateError = ref('')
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
  if (confirm.value.loading) return
  confirm.value.loading = true
  confirm.value.error = ''
  const isCleanup = confirm.value.type === 'cleanup'
  try {
    const done = isCleanup ? await props.traffic.cleanup() : await props.traffic.calibrate(0)
    if (done) confirm.value.visible = false
    else confirm.value.error = t(isCleanup ? 'agents.detail.traffic.cleanupError' : 'agents.detail.traffic.calibrateError')
  } finally {
    confirm.value.loading = false
  }
}

function openCalibration() {
  calibrateError.value = ''
  calibrateModalVisible.value = true
}

async function submitCalibration(usedBytes) {
  if (props.traffic.calibrating) return
  calibrateError.value = ''
  if (await props.traffic.calibrate(usedBytes)) calibrateModalVisible.value = false
  else calibrateError.value = t('agents.detail.traffic.calibrateError')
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
  if (section === 'policy') managementOpen.value = true
  await nextTick()
  const el = section === 'policy' ? policyRef.value : breakdownRef.value?.$el
  const focusTarget = section === 'policy' ? el?.querySelector('summary') : el
  focusTarget?.focus({ preventScroll: true })
  el?.scrollIntoView?.({ block: 'start', behavior: window.matchMedia?.('(prefers-reduced-motion: reduce)').matches ? 'instant' : 'smooth' })
}

defineExpose({ scrollTo })
</script>

<style scoped>
.agent-traffic {
  display: grid;
  gap: var(--space-5);
}

.agent-traffic__surface {
  display: grid;
  gap: var(--space-5);
  background: var(--color-bg-surface);
  border-radius: var(--radius-card);
  box-shadow: var(--shadow-surface);
  padding: clamp(1.25rem, 2.2vw, 1.5rem);
  min-width: 0;
}

.agent-traffic__surface > :deep(.section-block) {
  border-radius: 0;
  background: transparent;
  box-shadow: none;
  padding: 0;
  gap: var(--space-3-5);
}

.agent-traffic__surface > :deep(.section-block + .section-block) {
  padding-top: var(--space-5);
  border-top: 1px solid var(--color-border-subtle);
}

.agent-traffic__surface :deep(.section-block__header) {
  align-items: center;
}

.agent-traffic__granularity {
  display: inline-flex;
  gap: 2px;
  padding: 2px;
  border-radius: var(--radius-control);
  background: var(--color-bg-subtle);
}

.traffic-trend__mode {
  min-width: 2.5rem;
  min-height: 1.75rem;
  padding: 0 var(--space-2-5);
  border: 0;
  border-radius: var(--radius-sm);
  background: transparent;
  color: var(--color-text-secondary);
  font: inherit;
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  cursor: pointer;
  transition: background-color var(--duration-fast) var(--ease-default), color var(--duration-fast) var(--ease-default), box-shadow var(--duration-fast) var(--ease-default);
}

.traffic-trend__mode:hover {
  color: var(--color-text-primary);
}

.traffic-trend__mode:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.traffic-trend__mode--active {
  background: var(--color-segment-active-bg, var(--color-bg-surface));
  color: var(--color-text-primary);
  font-weight: var(--font-semibold);
  box-shadow: 0 0 0 1px var(--color-segment-active-border, var(--color-border-subtle));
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
  margin-left: auto;
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  font-variant-numeric: tabular-nums;
}

.agent-traffic__context.is-alert { color: var(--color-warning-text); }
.agent-traffic__management {
  min-width: 0;
  border-radius: var(--radius-card);
  background: var(--color-bg-surface);
  box-shadow: var(--shadow-surface);
}

.agent-traffic__toggle {
  display: flex;
  align-items: center;
  gap: var(--space-3);
  padding: var(--space-4) var(--space-5);
  list-style: none;
  cursor: pointer;
  font-size: var(--text-base);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
  border-radius: inherit;
}

.agent-traffic__toggle::-webkit-details-marker { display: none; }
.agent-traffic__toggle:hover { color: var(--color-primary); }
.agent-traffic__caret { flex-shrink: 0; color: var(--color-text-tertiary); }
.agent-traffic__management[open] .agent-traffic__caret { transform: rotate(180deg); }

.agent-traffic__policy,
.agent-traffic__history { padding: 0 var(--space-5) var(--space-5); }
.agent-traffic__history { padding-top: var(--space-5); border-top: 1px solid var(--color-border-subtle); }
.agent-traffic__history h2 { margin: 0 0 var(--space-3); font-size: var(--text-base); }
.agent-traffic__management > p { padding: var(--space-4); }

@media (pointer: coarse) {
  .traffic-trend__mode { min-height: 2.25rem; }
}

@media (max-width: 640px) {
  .agent-traffic__surface { padding: var(--space-4); }
  .agent-traffic__toggle,
  .agent-traffic__policy,
  .agent-traffic__history { padding-inline: var(--space-4); }
  .agent-traffic__toggle { font-size: var(--text-base); gap: var(--space-2); }
  .agent-traffic__chart {
    height: clamp(12rem, 53vw, 15rem);
  }
}
</style>
