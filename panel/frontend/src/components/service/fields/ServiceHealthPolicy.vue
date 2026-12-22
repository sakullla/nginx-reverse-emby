<template>
  <section class="policy" data-service-field="options.health_check" data-testid="health-policy">
    <BaseSwitch
      :label="t('serviceFields.diffFields.healthCheck')"
      :model-value="Boolean(policy)"
      :disabled="!policy && !canMonitor(draft)"
      data-testid="enable-monitoring"
      @update:model-value="toggle"
    />
    <span v-if="!canMonitor(draft)">{{ t('serviceFields.healthPolicy.unsupportedHint') }}</span>
    <span v-else>{{ t('serviceFields.healthPolicy.supportedHint') }}</span>
    <template v-if="policy">
      <div class="policy__grid">
        <template v-if="draft.kind === 'web'">
          <label>{{ t('serviceFields.healthPolicy.httpPathLabel') }}<BaseInput v-model="policy.path" placeholder="/health" /></label>
          <label>{{ t('serviceFields.healthPolicy.expectedStatusLabel') }}<BaseInput v-model="policy.expected_status" input-type="number" min="100" max="599" placeholder="200–399" /></label>
        </template>
        <label v-for="[key, label, max] in fields" :key="key">
          {{ label }} · 1–{{ max }}
          <BaseInput v-model="policy[key]" input-type="number" min="1" :max="max" />
        </label>
      </div>
      <BaseSwitch v-model="policy.isolate" :disabled="!policy.isolate && fixedTargets(draft) < 2" :label="t('serviceFields.diffFields.isolate')" data-testid="enable-isolation" />
      <span>{{ t('serviceFields.healthPolicy.isolateHint') }}</span>
      <span v-if="draft.kind === 'port' && draft.protocol === 'tcp_udp'">{{ t('serviceFields.healthPolicy.tcpOnlyHint') }}</span>
      <BaseCallout v-if="error" tone="warning" role="alert">{{ error }}</BaseCallout>
    </template>
  </section>
</template>

<script setup>
import { computed } from 'vue'
import { BaseInput, BaseSwitch, BaseCallout } from '../../base'
import { useI18n } from '../../../i18n'
import { canMonitor, fixedTargets } from './serviceHealthPolicy'

const props = defineProps({ draft: { type: Object, required: true }, error: String })
const { t } = useI18n()
const policy = computed(() => props.draft.health_check)
const fields = computed(() => [
  ['interval_seconds', t('serviceFields.healthPolicy.intervalLabel'), 86400],
  ['timeout_seconds', t('serviceFields.healthPolicy.timeoutLabel'), 300],
  ['failures', t('serviceFields.healthPolicy.failuresLabel'), 100],
  ['recoveries', t('serviceFields.healthPolicy.recoveriesLabel'), 100]
])

function toggle(enabled) {
  props.draft.health_check = enabled ? { interval_seconds: 30, timeout_seconds: 3, failures: 3, recoveries: 2, isolate: false, path: '/', expected_status: '' } : null
}
</script>

<style scoped>
.policy {
  display: grid;
  gap: var(--space-3);
  padding-block: var(--space-4);
  font-size: var(--text-sm);
  color: var(--color-text-secondary);
}
.policy__grid { display: grid; gap: var(--space-3); grid-template-columns: repeat(auto-fit, minmax(min(100%, 164px), 1fr)); }
.policy label { min-width: 0; display: grid; gap: var(--space-2); }
</style>
