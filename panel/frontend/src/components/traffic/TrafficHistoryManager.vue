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
        <div class="traffic-history-manager__action-label">{{ t('agents.trafficTools.history.routineLabel') }}</div>
        <div class="traffic-history-manager__action-group" data-testid="traffic-history-actions-main">
          <button class="btn btn--secondary" type="button" :disabled="calibrating" @click="$emit('calibrate')">{{ t('agents.trafficTools.history.calibrate') }}</button>
          <button class="btn btn--secondary" type="button" :disabled="calibrating" @click="$emit('calibrate-zero')">{{ t('agents.trafficTools.history.calibrateZero') }}</button>
        </div>
      </div>
      <div
        class="traffic-history-manager__action-block traffic-history-manager__action-block--danger"
        data-testid="traffic-history-danger-block"
      >
        <div class="traffic-history-manager__action-label traffic-history-manager__action-label--danger">{{ t('agents.trafficTools.history.dangerLabel') }}</div>
        <p class="traffic-history-manager__action-hint">{{ t('agents.trafficTools.history.dangerHint') }}</p>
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
}

.traffic-history-manager__summary {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-2) var(--space-3);
}

.traffic-history-manager__summary-title {
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
}

.traffic-history-manager__summary-body {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-1-5);
}

.traffic-history-manager__chip {
  display: inline-flex;
  align-items: center;
  height: 1.625rem;
  padding: 0 var(--space-2-5);
  border-radius: var(--radius-pill);
  background: var(--color-bg-subtle);
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
}

.traffic-history-manager__actions {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: var(--space-3);
}

.traffic-history-manager__action-block {
  display: grid;
  align-content: start;
  gap: var(--space-2);
  min-width: 0;
  padding: var(--space-3) var(--space-4);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
}

.traffic-history-manager__action-block--danger {
  background: var(--color-danger-50);
}

.traffic-history-manager__action-label {
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
}

.traffic-history-manager__action-label--danger {
  color: var(--color-danger-text, var(--color-danger));
}

.traffic-history-manager__action-hint {
  margin: 0;
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  line-height: 1.45;
}

.traffic-history-manager__action-group {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-2);
}

@media (max-width: 720px) {
  .traffic-history-manager__actions {
    grid-template-columns: minmax(0, 1fr);
  }

  .traffic-history-manager__action-group .btn {
    flex: 1;
  }
}
</style>
