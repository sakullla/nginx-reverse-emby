<template>
  <form ref="form" class="traffic-policy-form" novalidate @submit.prevent="submit">
    <section class="traffic-policy-form__group" data-testid="traffic-policy-card-quota">
      <div class="traffic-policy-form__grid">
        <div class="traffic-policy-form__field">
          <label :for="ids.quota" class="traffic-policy-form__label">{{ t('agents.trafficTools.policy.monthlyQuota') }}</label>
          <div class="traffic-policy-form__quota">
            <input
              :disabled="saving"
              :id="ids.quota"
              :aria-describedby="!zeroQuota && !isInvalid('monthly_quota_value') ? ids.quota + '-hint' : undefined"
              v-bind="validationAttrs('monthly_quota_value')" :value="modelValue.monthly_quota_value"
              class="input-base traffic-policy-form__input"
              type="text"
              inputmode="decimal"
              :placeholder="t('agents.detail.traffic.unlimited')"
              @input="updateField('monthly_quota_value', $event.target.value)"
            >
            <BaseSelect
              :disabled="saving"
              :model-value="modelValue.monthly_quota_unit"
              :options="quotaUnits"
              :aria-label="t('agents.trafficTools.policy.quotaUnitAria')"
              class="traffic-policy-form__unit"
              @update:model-value="updateField('monthly_quota_unit', $event)"
            />
          </div>
          <FieldError v-if="isInvalid('monthly_quota_value')" :id="ids.error">{{ error }}</FieldError>
          <p v-else-if="zeroQuota" class="traffic-policy-form__warning" role="status">{{ t('agents.trafficTools.policy.zeroHint') }}</p>
          <FieldHint v-else :id="ids.quota + '-hint'" :text="t('agents.trafficTools.policy.quotaPlaceholder')" />
        </div>
        <div class="traffic-policy-form__field" data-testid="traffic-policy-block-direction">
          <label class="traffic-policy-form__toggle">
            <input
              :disabled="saving"
              :checked="modelValue.block_when_exceeded"
              class="traffic-policy-form__checkbox"
              type="checkbox"
              @change="updateField('block_when_exceeded', $event.target.checked)"
            >
            <span>{{ t('agents.trafficTools.policy.blockOn') }}</span>
          </label>
        </div>
        <div class="traffic-policy-form__field">
          <span class="traffic-policy-form__label">{{ t('agents.trafficTools.policy.direction') }}</span>
          <BaseSelect
            :disabled="saving"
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
            :disabled="saving"
            :id="ids.cycle"
            :aria-describedby="!isInvalid('cycle_start_day') ? ids.cycle + '-hint' : undefined"
            v-bind="validationAttrs('cycle_start_day')" :value="modelValue.cycle_start_day"
            class="input-base traffic-policy-form__input"
            type="number"
            min="1"
            max="28"
            @input="updateField('cycle_start_day', $event.target.valueAsNumber)"
          >
          <FieldError v-if="isInvalid('cycle_start_day')" :id="ids.error">{{ error }}</FieldError>
          <FieldHint v-else :id="ids.cycle + '-hint'" :text="t('agents.trafficTools.policy.cycleHint')" />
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
          <input v-bind="validationAttrs('hourly_retention_days')" :value="modelValue.hourly_retention_days" :aria-describedby="`${ids.retention}-hourly_retention_days`" :disabled="saving" class="input-base traffic-policy-form__input" type="number" min="1" @input="updateField('hourly_retention_days', $event.target.valueAsNumber)">
          <FieldHint :id="`${ids.retention}-hourly_retention_days`" :text="formatRetentionHint(modelValue.hourly_retention_days, 'days')" />
          <FieldError v-if="isInvalid('hourly_retention_days')" :id="ids.error">{{ error }}</FieldError>
        </label>
        <label class="traffic-policy-form__field">
          <span class="traffic-policy-form__label">
            {{ t('agents.trafficTools.policy.dailyRetention') }}
            <span class="traffic-policy-form__unit-tag">{{ t('agents.trafficTools.policy.unitMonths') }}</span>
          </span>
          <input v-bind="validationAttrs('daily_retention_months')" :value="modelValue.daily_retention_months" :aria-describedby="`${ids.retention}-daily_retention_months`" :disabled="saving" class="input-base traffic-policy-form__input" type="number" min="1" @input="updateField('daily_retention_months', $event.target.valueAsNumber)">
          <FieldHint :id="`${ids.retention}-daily_retention_months`" :text="formatRetentionHint(modelValue.daily_retention_months, 'months')" />
          <FieldError v-if="isInvalid('daily_retention_months')" :id="ids.error">{{ error }}</FieldError>
        </label>
        <label class="traffic-policy-form__field">
          <span class="traffic-policy-form__label">
            {{ t('agents.trafficTools.policy.monthlyRetention') }}
            <span class="traffic-policy-form__unit-tag">{{ t('agents.trafficTools.policy.unitMonths') }}</span>
          </span>
          <input
            :disabled="saving"
            v-bind="validationAttrs('monthly_retention_months')" :value="modelValue.monthly_retention_months"
            :aria-describedby="`${ids.retention}-monthly_retention_months`"
            class="input-base traffic-policy-form__input"
            type="number"
            min="1"
            :placeholder="t('agents.trafficTools.policy.monthlyRetentionPlaceholder')"
            @input="updateField('monthly_retention_months', $event.target.value)"
          >
          <FieldHint :id="`${ids.retention}-monthly_retention_months`" :text="formatRetentionHint(modelValue.monthly_retention_months, 'months', t('agents.trafficTools.forever'))" />
          <FieldError v-if="isInvalid('monthly_retention_months')" :id="ids.error">{{ error }}</FieldError>
        </label>
      </div>
    </section>

    <section v-if="showInterval" class="traffic-policy-form__group" data-testid="traffic-policy-card-advanced">
      <label class="traffic-policy-form__field">
        <span class="traffic-policy-form__label">{{ t('agents.trafficTools.policy.interval') }}</span>
        <input
          :disabled="saving"
          v-bind="validationAttrs('traffic_stats_interval')" :value="modelValue.traffic_stats_interval"
          class="input-base traffic-policy-form__input"
          type="text"
          :aria-describedby="!isInvalid('traffic_stats_interval') ? uid + '-interval-hint' : undefined"
          :placeholder="t('agents.trafficTools.policy.intervalExample')"
          @input="updateField('traffic_stats_interval', $event.target.value)"
        >
        <FieldError v-if="isInvalid('traffic_stats_interval')" :id="ids.error">{{ error }}</FieldError>
        <FieldHint v-else :id="uid + '-interval-hint'" :text="t('agents.trafficTools.policy.intervalPlaceholder')" />
      </label>
    </section>

    <div class="traffic-policy-form__footer">
      <FieldError v-if="error && !errorField" class="traffic-policy-form__error">{{ error }}</FieldError>
      <span v-else-if="dirty && !error" class="traffic-policy-form__pending">{{ t('agents.detail.traffic.unsaved') }}</span>
      <BaseButton v-if="dirty" variant="ghost" :disabled="saving" @click="emit('reset')">{{ t('agents.detail.traffic.restore') }}</BaseButton>
      <BaseButton type="submit" variant="primary" class="traffic-policy-form__save" :loading="saving" :disabled="saving || dirty === false" @click.prevent="submit">
        {{ t('agents.trafficTools.policy.save') }}
      </BaseButton>
    </div>
  </form>
</template>

<script setup>
import { computed, ref, useId, watch } from 'vue'
import FieldError from '../base/FieldError.vue'
import BaseButton from '../base/BaseButton.vue'
import BaseSelect from '../base/BaseSelect.vue'
import FieldHint from '../base/FieldHint.vue'
import { formatRetentionHint } from '../../utils/trafficStats.js'
import { useI18n } from '../../i18n/index.js'

const props = defineProps({
  modelValue: { type: Object, required: true },
  saving: { type: Boolean, default: false },
  showInterval: { type: Boolean, default: true },
  dirty: { type: Boolean, default: null },
  error: { type: String, default: '' },
  errorField: { type: String, default: '' },
})

const emit = defineEmits(['update:modelValue', 'save', 'reset'])

function submit() {
  if (!props.saving && props.dirty !== false) emit('save')
}

const { t } = useI18n()
const uid = useId()
const form = ref(null)
const isInvalid = key => Boolean(props.error && props.errorField === key)
function validationAttrs(key) {
  if (!isInvalid(key)) return {}
  return { 'aria-invalid': 'true', 'aria-errormessage': ids.error }
}
watch(() => props.error, error => {
  if (!error || !props.errorField) return
  const field = form.value?.querySelector('input[aria-invalid="true"]')
  field?.focus({ preventScroll: true })
  field?.scrollIntoView?.({ block: 'center', behavior: 'instant' })
}, { flush: 'post' })

const ids = {
  error: `traffic-policy-error-${uid}`,
  quota: `traffic-policy-quota-${uid}`,
  cycle: `traffic-policy-cycle-${uid}`,
  retention: `traffic-policy-retention-${uid}`,
}

const zeroQuota = computed(() => {
  const value = String(props.modelValue.monthly_quota_value ?? '').trim()
  return value !== '' && Number(value) === 0
})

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
    [key]: Number.isNaN(value) ? '' : value,
  })
}
</script>

<style scoped>
.traffic-policy-form {
  display: grid;
  container-type: inline-size;
  gap: var(--space-5);
}

.traffic-policy-form__group {
  display: grid;
  gap: var(--space-3);
  min-width: 0;
}

.traffic-policy-form__group-title {
  margin: 0;
  color: var(--color-text-primary);
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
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

.traffic-policy-form__field:has(.traffic-policy-form__toggle) { align-content: start; padding-top: 1.625rem; }
.traffic-policy-form__input[aria-invalid=true] { border-color: var(--color-danger); }
.traffic-policy-form__warning,
.traffic-policy-form__pending { color: var(--color-warning-text); font-size: var(--text-xs); margin: 0; }
.traffic-policy-form__pending { margin-right: auto; }

.traffic-policy-form__label {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1-5);
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
}

.traffic-policy-form__unit-tag {
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
}

.traffic-policy-form__input {
  width: 100%;
  min-width: 0;
  box-sizing: border-box;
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
  flex-wrap: wrap;
  gap: var(--space-2);
  align-items: center;
  justify-content: flex-end;
}

.traffic-policy-form__error {
  color: var(--color-danger-text);
  font-size: var(--text-sm);
  margin-right: auto;
  overflow-wrap: break-word;
  word-break: normal;
}

@container (max-width: 38rem) {
  .traffic-policy-form__grid { column-gap: var(--space-3); }
  .traffic-policy-form__field:has(.traffic-policy-form__quota, .traffic-policy-form__toggle) { grid-column: 1 / -1; }
  .traffic-policy-form__quota { max-width: none; }
  .traffic-policy-form__field:has(.traffic-policy-form__toggle) { padding-top: 0; }
  .traffic-policy-form__unit { width: 5.375rem; }
  .traffic-policy-form__toggle { min-height: 2rem; }
  .traffic-policy-form__label { flex-wrap: wrap; gap: 2px var(--space-1); font-size: var(--text-xs); }
  .traffic-policy-form__error { flex-basis: 100%; }
}
@container (max-width: 24rem) {
  .traffic-policy-form__grid--three { grid-template-columns: minmax(0, 1fr); }
  .traffic-policy-form__grid--three .traffic-policy-form__field {
    grid-template-columns: minmax(0, 1fr) minmax(0, 46%);
    align-items: center;
    column-gap: var(--space-2);
  }
  .traffic-policy-form__grid--three .traffic-policy-form__field > p { grid-column: 1 / -1; }
}
@container (max-width: 17rem) {
  .traffic-policy-form__grid,
  .traffic-policy-form__grid--three .traffic-policy-form__field { grid-template-columns: minmax(0, 1fr); }
  .traffic-policy-form__pending { flex-basis: 100%; }
}
</style>
