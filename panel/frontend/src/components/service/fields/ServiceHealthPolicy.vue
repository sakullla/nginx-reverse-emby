<template>
  <section class="policy" data-service-field="options.health_check" data-testid="health-policy">
    <BaseSwitch
      :label="t('serviceFields.diffFields.healthCheck')"
      :model-value="Boolean(policy)"
      :disabled="!policy && !canMonitor(draft)"
      data-testid="enable-monitoring"
      @update:model-value="toggle"
    />
    <span v-if="!canMonitor(draft)">{{ en ? 'Only fixed HTTP and TCP targets support scheduled checks.' : '仅支持固定 HTTP 和 TCP 后端，动态代理、偏移端口段和纯 UDP 不支持。' }}</span>
    <span v-else>{{ en ? 'Monitoring requires a compatible node. Checks alone do not change routing.' : '需要支持周期检查的节点。只开启检查不改变流量分配。' }}</span>
    <template v-if="policy">
      <div class="policy__grid">
        <template v-if="draft.kind === 'web'">
          <label>{{ en ? 'HTTP path' : '检查路径' }}<BaseInput v-model="policy.path" placeholder="/health" /></label>
          <label>{{ en ? 'Expected status' : '预期 HTTP 状态' }}<BaseInput v-model="policy.expected_status" type="number" min="100" max="599" placeholder="200–399" /></label>
        </template>
        <label v-for="[key, label, max] in fields" :key="key">
          {{ label }} · 1–{{ max }}
          <BaseInput v-model="policy[key]" type="number" min="1" :max="max" />
        </label>
      </div>
      <BaseSwitch v-model="policy.isolate" :disabled="!policy.isolate && fixedTargets(draft) < 2" :label="t('serviceFields.diffFields.isolate')" data-testid="enable-isolation" />
      <span>{{ en ? 'Requires two or more fixed backends. New connections skip isolated targets. If all fail, new connections fail until recovery. Existing connections continue.' : '至少需要两个固定后端。新连接会跳过隔离目标，全部失败时拒绝新连接，恢复后自动接入。已有连接保持不变。' }}</span>
      <span v-if="draft.kind === 'port' && draft.protocol === 'tcp_udp'">{{ en ? 'Checks and isolation apply to TCP only. UDP is unchanged.' : '检查与隔离仅作用于 TCP，UDP 流量保持不变。' }}</span>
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
const { t, isEnglish: en } = useI18n()
const policy = computed(() => props.draft.health_check)
const fields = computed(() => [
  ['interval_seconds', en.value ? 'Interval (s)' : '间隔（秒）', 86400],
  ['timeout_seconds', en.value ? 'Timeout (s)' : '超时（秒）', 300],
  ['failures', en.value ? 'Consecutive failures' : '连续失败次数', 100],
  ['recoveries', en.value ? 'Consecutive successes' : '连续恢复次数', 100]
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
