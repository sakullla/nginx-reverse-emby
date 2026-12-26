<template>
  <div class="traffic-history-manager">
    <div class="traffic-history-manager__summary">
      <span class="traffic-history-manager__summary-title">{{ t('agents.trafficTools.history.title') }}</span>
      <div class="traffic-history-manager__summary-body">
        <span class="traffic-history-manager__chip">{{ t('agents.trafficTools.history.hourly', { count: policy.hourly_retention_days }) }}</span>
        <span class="traffic-history-manager__chip">{{ t('agents.trafficTools.history.daily', { count: policy.daily_retention_months }) }}</span>
        <span class="traffic-history-manager__chip">{{ t('agents.trafficTools.history.monthly', { value: monthlyRetentionLabel }) }}</span>
      </div>
    </div>
    <div class="traffic-history-manager__actions">
      <div class="traffic-history-manager__action-block">
        <div class="traffic-history-manager__action-group" data-testid="traffic-history-actions-main">
          <button class="btn btn--secondary" type="button" :disabled="calibrating" @click="$emit('calibrate')">{{ t('agents.trafficTools.history.calibrate') }}</button>
          <button class="btn btn--secondary" type="button" :disabled="calibrating" @click="$emit('calibrate-zero')">{{ t('agents.trafficTools.history.calibrateZero') }}</button>
        </div>
      </div>
      <div
        class="traffic-history-manager__action-block traffic-history-manager__action-block--danger"
        data-testid="traffic-history-danger-block"
      >
        <div class="traffic-history-manager__action-group traffic-history-manager__action-group--danger" data-testid="traffic-history-actions-danger">
          <button class="btn btn--danger-soft" type="button" :disabled="cleaning" @click="$emit('cleanup')">{{ t('agents.trafficTools.history.cleanup') }}</button>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup>
import { computed } from 'vue'
import { useI18n } from '../../i18n/index.js'

const props = defineProps({
  policy: {
    type: Object,
    required: true,
    validator: v =>
      typeof v.hourly_retention_days === 'number' &&
      typeof v.daily_retention_months === 'number' &&
      (v.monthly_retention_months === null || v.monthly_retention_months === undefined || typeof v.monthly_retention_months === 'number')
  },
  calibrating: { type: Boolean, default: false },
  cleaning: { type: Boolean, default: false }
})

defineEmits(['calibrate', 'calibrate-zero', 'cleanup'])

const { t } = useI18n()

// An empty monthly retention means "keep forever", never "— months".
const monthlyRetentionLabel = computed(() => {
  const months = props.policy?.monthly_retention_months
  return typeof months === 'number' && months > 0
    ? t('agents.trafficTools.history.monthsValue', { count: months })
    : t('agents.trafficTools.forever')
})
</script>

<style scoped>
.traffic-history-manager {
  display: grid;
  gap: var(--space-4);
  container-type: inline-size;
}
.traffic-history-manager__summary,
.traffic-history-manager__summary-body,
.traffic-history-manager__actions,
.traffic-history-manager__action-group {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-2) var(--space-3);
  min-width: 0;
}
.traffic-history-manager__summary {
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
}
.traffic-history-manager__summary-body { font-variant-numeric: tabular-nums; }
.traffic-history-manager__summary-title { font-weight: var(--font-medium); }
.traffic-history-manager__actions { justify-content: space-between; gap: var(--space-3); }
.traffic-history-manager__action-group { gap: var(--space-2); }
@container (max-width: 32rem) {
  .traffic-history-manager__action-block { width: 100%; }
  .traffic-history-manager__action-group > button { flex: 1 1 7rem; white-space: normal; }
  .traffic-history-manager__summary-body { font-size: var(--text-xs); }
}
</style>
