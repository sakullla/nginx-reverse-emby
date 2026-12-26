<template>
  <section
    class="policy"
    data-workbench-section="healthCheck"
    data-service-field="options.health_check"
    data-testid="health-policy"
  >
    <div class="policy__toggle">
      <BaseSwitch
        :label="t('serviceFields.diffFields.healthCheck')"
        :model-value="Boolean(policy)"
        :disabled="!policy && !supported"
        :description="errorFor('enabled') || (!supported ? t('serviceFields.healthPolicy.unsupportedHint') : '')"
        :data-policy-invalid="errorFor('enabled') ? true : undefined"
        data-testid="enable-monitoring"
        @update:model-value="toggle"
      />
      <InfoTip
        v-if="supported"
        :label="t('serviceFields.common.aboutField', { field: t('serviceFields.diffFields.healthCheck') })"
        :content="t('serviceFields.healthPolicy.supportedHint')"
      />
    </div>
    <template v-if="policy">
      <div v-if="draft.kind === 'web'" class="policy__grid policy__web">
        <BaseInput
          v-model="policy.path"
          :label="t('serviceFields.healthPolicy.httpPathLabel')"
          :error="errorFor('path')"
          placeholder="/health"
          data-testid="health-policy-path"
        />
        <BaseInput
          v-model="policy.expected_status"
          :label="t('serviceFields.healthPolicy.expectedStatusLabel')"
          :error="errorFor('expected_status')"
          input-type="number"
          min="100"
          max="599"
          placeholder="200–399"
          data-testid="health-policy-expected_status"
        />
      </div>
      <div class="policy__grid">
        <BaseInput
          v-for="[key, labelKey] in fields"
          :key="key"
          v-model="policy[key]"
          :label="t('serviceFields.healthPolicy.' + labelKey)"
          :error="errorFor(key)"
          :data-testid="'health-policy-' + key"
          :max="HEALTH_POLICY_LIMITS[key]"
          min="1"
          input-type="number"
          inputmode="numeric"
        />
      </div>
      <BaseSwitch
        v-model="policy.isolate"
        :disabled="!policy.isolate && fixedTargets(draft) < 2"
        :label="t('serviceFields.diffFields.isolate')"
        :description="errorFor('isolate') || t('serviceFields.healthPolicy.isolateHint')"
        :data-policy-invalid="errorFor('isolate') ? true : undefined"
        data-testid="enable-isolation"
      />
      <span v-if="draft.kind === 'port' && draft.protocol === 'tcp_udp'">{{ t('serviceFields.healthPolicy.tcpOnlyHint') }}</span>
    </template>
    <p v-if="error && !knownField" class="policy__error" role="alert">{{ error }}</p>
  </section>
</template>

<script setup>
import { computed } from 'vue'
import { BaseInput, BaseSwitch, InfoTip } from '../../base'
import { useI18n } from '../../../i18n'
import { canMonitor, fixedTargets, HEALTH_POLICY_LIMITS } from './serviceHealthPolicy'

const props = defineProps({ draft: { type: Object, required: true }, error: String, errorField: String })
const { t } = useI18n()
const policy = computed(() => props.draft.health_check)
const supported = computed(() => canMonitor(props.draft))
const fields = [
  ['interval_seconds', 'intervalLabel'],
  ['timeout_seconds', 'timeoutLabel'],
  ['failures', 'failuresLabel'],
  ['recoveries', 'recoveriesLabel']
]
const knownField = computed(() => {
  if (props.errorField === 'enabled') return true
  if (!policy.value) return false
  if (['path', 'expected_status'].includes(props.errorField)) return props.draft.kind === 'web'
  return props.errorField === 'isolate' || fields.some(([key]) => key === props.errorField)
})
const errorFor = key => props.errorField === key ? props.error : ''

function toggle(enabled) {
  props.draft.health_check = enabled ? { interval_seconds: 30, timeout_seconds: 3, failures: 3, recoveries: 2, isolate: false, path: '/', expected_status: '' } : null
}
</script>

<style scoped>
.policy {
  display: grid;
  gap: var(--space-3);
  padding-block: 0 var(--space-4);
  font-size: var(--text-sm);
  color: var(--color-text-secondary);
}
.policy__toggle { display: flex; align-items: center; gap: var(--space-1-5); }
.policy__grid { display: grid; gap: var(--space-3); grid-template-columns: repeat(4, minmax(0, 1fr)); }
.policy__web { grid-template-columns: repeat(2, minmax(0, 1fr)); }
.policy__error,
.policy :deep([data-policy-invalid] .base-switch__description) { margin: 0; color: var(--color-danger); }
@container publisher (max-width: 45rem) {
  .policy__grid { grid-template-columns: repeat(2, minmax(0, 1fr)); }
}
@container publisher (max-width: 17rem) {
  .policy__grid { grid-template-columns: minmax(0, 1fr); }
}
</style>
