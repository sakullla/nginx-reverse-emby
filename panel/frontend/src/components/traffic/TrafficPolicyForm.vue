<template>
  <div class="traffic-policy-form">
    <section class="traffic-policy-form__group" data-testid="traffic-policy-card-quota">
      <header class="traffic-policy-form__group-head">
        <h3 class="traffic-policy-form__group-title">{{ t('agents.trafficTools.policy.quotaTitle') }}</h3>
        <p class="traffic-policy-form__group-lead">{{ t('agents.trafficTools.policy.quotaLead') }}</p>
      </header>
      <div class="traffic-policy-form__grid">
        <div class="traffic-policy-form__field traffic-policy-form__field--span-2">
          <label :for="ids.quota" class="traffic-policy-form__label">{{ t('agents.trafficTools.policy.monthlyQuota') }}</label>
          <div class="traffic-policy-form__quota">
            <input
              :id="ids.quota"
              :value="modelValue.monthly_quota_value"
              class="input-base traffic-policy-form__input"
              type="text"
              inputmode="decimal"
              :placeholder="t('agents.trafficTools.policy.quotaPlaceholder')"
              @input="updateField('monthly_quota_value', $event.target.value)"
            >
            <BaseSelect
              :model-value="modelValue.monthly_quota_unit"
              :options="quotaUnits"
              :aria-label="t('agents.trafficTools.policy.quotaUnitAria')"
              class="traffic-policy-form__unit"
              @update:model-value="updateField('monthly_quota_unit', $event)"
            />
          </div>
        </div>
        <div class="traffic-policy-form__field" data-testid="traffic-policy-block-direction">
          <span class="traffic-policy-form__label">{{ t('agents.trafficTools.policy.blockLabel') }}</span>
          <label class="traffic-policy-form__toggle">
            <input
              :checked="modelValue.block_when_exceeded"
              class="traffic-policy-form__checkbox"
              type="checkbox"
              @change="updateField('block_when_exceeded', $event.target.checked)"
            >
            <span>{{ modelValue.block_when_exceeded ? t('agents.trafficTools.policy.blockOn') : t('agents.trafficTools.policy.blockOff') }}</span>
          </label>
        </div>
        <div class="traffic-policy-form__field">
          <span class="traffic-policy-form__label">{{ t('agents.trafficTools.policy.direction') }}</span>
          <BaseSelect
            :model-value="modelValue.direction"
            :options="directionOptions"
            :aria-label="t('agents.trafficTools.policy.direction')"
            class="traffic-policy-form__select"
            @update:model-value="updateField('direction', $event)"
          />
        </div>
        <div class="traffic-policy-form__field">
          <label :for="ids.cycle" class="traffic-policy-form__label">{{ t('agents.trafficTools.policy.cycleDay') }}</label>
          <input
            :id="ids.cycle"
            :value="modelValue.cycle_start_day"
            class="input-base traffic-policy-form__input"
            type="number"
            min="1"
            max="28"
            @input="updateField('cycle_start_day', Number($event.target.value))"
          >
        </div>
      </div>
    </section>

    <section class="traffic-policy-form__group" data-testid="traffic-policy-card-retention">
      <header class="traffic-policy-form__group-head">
        <h3 class="traffic-policy-form__group-title">{{ t('agents.trafficTools.policy.retentionTitle') }}</h3>
      </header>
      <div class="traffic-policy-form__grid traffic-policy-form__grid--three">
        <label class="traffic-policy-form__field">
          <span class="traffic-policy-form__label">
            {{ t('agents.trafficTools.policy.hourlyRetention') }}
            <span class="traffic-policy-form__unit-tag">{{ t('agents.trafficTools.policy.unitDays') }}</span>
          </span>
          <input :value="modelValue.hourly_retention_days" class="input-base traffic-policy-form__input" type="number" min="1" @input="updateField('hourly_retention_days', Number($event.target.value))">
          <span class="traffic-policy-form__hint">{{ formatRetentionHint(modelValue.hourly_retention_days, 'days') }}</span>
        </label>
        <label class="traffic-policy-form__field">
          <span class="traffic-policy-form__label">
            {{ t('agents.trafficTools.policy.dailyRetention') }}
            <span class="traffic-policy-form__unit-tag">{{ t('agents.trafficTools.policy.unitMonths') }}</span>
          </span>
          <input :value="modelValue.daily_retention_months" class="input-base traffic-policy-form__input" type="number" min="1" @input="updateField('daily_retention_months', Number($event.target.value))">
          <span class="traffic-policy-form__hint">{{ formatRetentionHint(modelValue.daily_retention_months, 'months') }}</span>
        </label>
        <label class="traffic-policy-form__field">
          <span class="traffic-policy-form__label">
            {{ t('agents.trafficTools.policy.monthlyRetention') }}
            <span class="traffic-policy-form__unit-tag">{{ t('agents.trafficTools.policy.unitMonths') }}</span>
          </span>
          <input
            :value="modelValue.monthly_retention_months"
            class="input-base traffic-policy-form__input"
            type="number"
            min="1"
            :placeholder="t('agents.trafficTools.policy.monthlyRetentionPlaceholder')"
            @input="updateField('monthly_retention_months', $event.target.value)"
          >
          <span class="traffic-policy-form__hint">{{ formatRetentionHint(modelValue.monthly_retention_months, 'months', t('agents.trafficTools.forever')) }}</span>
        </label>
      </div>
    </section>

    <section class="traffic-policy-form__group" data-testid="traffic-policy-card-advanced">
      <header class="traffic-policy-form__group-head">
        <h3 class="traffic-policy-form__group-title">{{ t('agents.trafficTools.policy.advancedTitle') }}</h3>
      </header>
      <label class="traffic-policy-form__field">
        <span class="traffic-policy-form__label">{{ t('agents.trafficTools.policy.interval') }}</span>
        <input
          :value="modelValue.traffic_stats_interval"
          class="input-base traffic-policy-form__input"
          type="text"
          :placeholder="t('agents.trafficTools.policy.intervalPlaceholder')"
          @input="updateField('traffic_stats_interval', $event.target.value)"
        >
      </label>
    </section>

    <div class="traffic-policy-form__footer">
      <BaseButton variant="primary" class="traffic-policy-form__save" :loading="saving" :disabled="saving" @click="$emit('save')">
        {{ t('agents.trafficTools.policy.save') }}
      </BaseButton>
    </div>
  </div>
</template>

<script setup>
import { computed, useId } from 'vue'
import BaseButton from '../base/BaseButton.vue'
import BaseSelect from '../base/BaseSelect.vue'
import { formatRetentionHint } from '../../utils/trafficStats.js'
import { useI18n } from '../../i18n/index.js'

const props = defineProps({
  modelValue: { type: Object, required: true },
  saving: { type: Boolean, default: false },
})

const emit = defineEmits(['update:modelValue', 'save'])

const { t } = useI18n()
const uid = useId()
const ids = {
  quota: `traffic-policy-quota-${uid}`,
  cycle: `traffic-policy-cycle-${uid}`,
}

const quotaUnits = [
  { value: 'B', label: 'B' },
  { value: 'KiB', label: 'KiB' },
  { value: 'MiB', label: 'MiB' },
  { value: 'GiB', label: 'GiB' },
  { value: 'TiB', label: 'TiB' },
]

const directionOptions = computed(() => [
  { value: 'both', label: t('agents.trafficTools.policy.directionBoth') },
  { value: 'rx', label: t('agents.trafficTools.policy.directionRx') },
  { value: 'tx', label: t('agents.trafficTools.policy.directionTx') },
  { value: 'max', label: t('agents.trafficTools.policy.directionMax') },
])

function updateField(key, value) {
  emit('update:modelValue', {
    ...props.modelValue,
    [key]: value,
  })
}
</script>

<style scoped>
.traffic-policy-form {
  display: grid;
  gap: var(--space-5);
}

.traffic-policy-form__group {
  display: grid;
  gap: var(--space-3);
  min-width: 0;
}

.traffic-policy-form__group + .traffic-policy-form__group {
  padding-top: var(--space-5);
  border-top: 1px solid var(--color-border-subtle);
}

.traffic-policy-form__group-head {
  display: grid;
  gap: 2px;
}

.traffic-policy-form__group-title {
  margin: 0;
  color: var(--color-text-primary);
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
}

.traffic-policy-form__group-lead {
  margin: 0;
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
}

.traffic-policy-form__grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: var(--space-3) var(--space-4);
}

.traffic-policy-form__grid--three {
  grid-template-columns: repeat(3, minmax(0, 1fr));
}

.traffic-policy-form__field {
  display: grid;
  align-content: start;
  gap: var(--space-1-5);
  min-width: 0;
}

.traffic-policy-form__field--span-2 {
  grid-column: 1 / -1;
}

.traffic-policy-form__label {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1-5);
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
}

.traffic-policy-form__unit-tag {
  padding: 0 var(--space-1-5);
  border-radius: var(--radius-pill);
  background: var(--color-bg-subtle);
  color: var(--color-text-tertiary);
  font-size: var(--text-2xs, 0.6875rem);
  font-weight: var(--font-medium);
}

.traffic-policy-form__input {
  width: 100%;
}

.traffic-policy-form__hint {
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
}

.traffic-policy-form__quota {
  display: flex;
  gap: var(--space-2);
  max-width: 28rem;
}

.traffic-policy-form__quota .traffic-policy-form__input {
  flex: 1;
  min-width: 0;
}

.traffic-policy-form__unit {
  width: 6.5rem;
  flex-shrink: 0;
}

.traffic-policy-form__select {
  width: 100%;
}

.traffic-policy-form__toggle {
  display: inline-flex;
  align-items: center;
  gap: var(--space-2);
  min-height: var(--control-height-md);
  color: var(--color-text-primary);
  font-size: var(--text-sm);
  cursor: pointer;
}

.traffic-policy-form__checkbox {
  width: 1rem;
  height: 1rem;
  margin: 0;
  accent-color: var(--color-primary);
}

.traffic-policy-form__footer {
  display: flex;
  justify-content: flex-end;
}

@media (max-width: 720px) {
  .traffic-policy-form__grid,
  .traffic-policy-form__grid--three {
    grid-template-columns: minmax(0, 1fr);
  }

  .traffic-policy-form__quota {
    max-width: none;
  }
}
</style>
