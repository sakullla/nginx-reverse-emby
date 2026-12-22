<template>
  <SectionCard :title="en ? 'Configuration history' : '配置变更历史'" data-testid="service-history">
    <template #actions>
      <BaseButton variant="secondary" size="sm" :loading="loading" @click="refresh">{{ en ? 'Refresh' : '刷新' }}</BaseButton>
    </template>
    <div class="history">
      <BaseCallout v-if="error" tone="warning">{{ error }}</BaseCallout>
      <BaseCallout v-if="outcome" tone="success" role="status">{{ outcome }}</BaseCallout>
      <template v-if="history">
        <span>{{ en ? 'Retained until the service is deleted. Earliest restorable change' : '历史保留至服务删除。最早可恢复时间' }} · {{ earliest }}</span>
        <BaseCallout v-if="!history.can_restore" tone="info">{{ en ? 'Only administrators can compare configurations and restore a change.' : '仅管理员可比较完整配置并恢复变更。' }}</BaseCallout>
        <BaseButton v-else-if="service.enabled && !service.cutover && !service.deletion" variant="secondary" size="sm" @click="review('unpublished')">
          {{ en ? 'Stop publishing, keep configuration' : '撤销发布并保留配置' }}
        </BaseButton>
        <p v-if="!history.items.length">{{ en ? 'No configuration history yet.' : '尚无配置历史。' }}</p>
        <article v-for="entry in history.items.slice(0, limit)" :key="entry.version">
          <div class="history__line">
            <strong>{{ date(entry.created_at) }}</strong>
            <BaseBadge :tone="entry.version === history.current_version ? 'primary' : 'neutral'">{{ status(entry.status) }}</BaseBadge>
            <span v-if="entry.version === history.current_version">{{ en ? 'Current' : '当前' }}</span>
          </div>
          <span>{{ entry.source }} · {{ entry.actor || '—' }} · {{ actionLabel(entry.action) }} · {{ entry.version }}</span>
          <div v-if="entry.changed_fields?.length">{{ entry.changed_fields.map(fieldLabel).join(' · ') }}</div>
          <div v-if="entry.operation_id">{{ en ? 'Operation' : '操作' }} · <CopyField inline :value="entry.operation_id" /></div>
          <span v-for="node in entry.nodes" :key="node.agent_id">{{ node.agent_id }} · r{{ node.revision }} · {{ status(node.state) }}</span>
          <div v-if="entry.reason && entry.reason !== 'current_version'">{{ reason(entry.reason) }}</div>
          <details v-if="history.can_restore && entry.version !== history.current_version">
            <summary>{{ en ? 'Compare current → selected' : '比较当前配置与此版本' }}</summary>
            <ServiceImpact :impact="{ before: current?.config, after: entry.config, affected_agents: entry.nodes?.map(n => n.agent_id) }" compare />
          </details>
          <div class="history__line">
            <BaseButton v-if="history.can_restore && entry.restorable" variant="secondary" size="sm" data-testid="preview-restore" @click="review(entry.version)">
              {{ en ? 'Preview restore' : '预览恢复' }}
            </BaseButton>
            <BaseButton v-if="entry.version === history.current_version && ['failed', 'pending', 'degraded'].includes(service.status)" variant="secondary" size="sm" @click="$emit('retry')">
              {{ en ? 'Retry deployment' : '重试下发' }}
            </BaseButton>
          </div>
        </article>
        <BaseButton v-if="limit < history.items.length" variant="ghost" @click="limit += 20">{{ en ? 'Load earlier changes' : '加载更早变更' }}</BaseButton>
      </template>
    </div>
    <BaseModal :model-value="!!target" :title="en ? 'Restore as a new change' : '恢复为新版本'" :prevent-close="saving" show-footer @update:model-value="close">
      <div class="history">
        <BaseCallout tone="warning">
          {{ en ? 'Certificates and shared resources are retained. Sent notifications and interrupted connections cannot be undone.' : '保留已签发的证书和共享资源。无法撤回已发通知或恢复已中断的连接。' }}
        </BaseCallout>
        <div v-if="previewing" role="status">{{ en ? 'Checking dependencies…' : '正在校验依赖…' }}</div>
        <BaseCallout v-if="reviewError" tone="danger" role="alert">{{ reviewError }}</BaseCallout>
        <ServiceImpact v-if="preview" :impact="preview.impact" compare />
      </div>
      <template #footer>
        <BaseButton variant="secondary" :disabled="saving" @click="close">{{ t('common.cancel') }}</BaseButton>
        <BaseButton variant="primary" :loading="saving" :disabled="!preview?.plan_token || !!reviewError" data-testid="apply-restore" @click="apply">
          {{ en ? 'Apply change' : '应用变更' }}
        </BaseButton>
      </template>
    </BaseModal>
  </SectionCard>
</template>

<script setup>
import { computed, ref, watch } from 'vue'
import { useQueryClient } from '@tanstack/vue-query'
import { fetchServiceHistory, restoreService } from '../../../api'
import { useI18n } from '../../../i18n'
import { BaseBadge, BaseButton, BaseCallout, BaseModal, CopyField, SectionCard } from '../../base'
import { TRACKED_PATHS } from '../editor/serviceDiff'
import ServiceImpact from '../editor/ServiceImpact.vue'
import { protectionError, writeOptions } from '../editor/serviceChanges'

const props = defineProps({ service: { type: Object, required: true } })
const emit = defineEmits(['refresh', 'retry'])
const { isEnglish: en, t } = useI18n()
const qc = useQueryClient()
const history = ref(null)
const loading = ref(false)
const limit = ref(20)
const error = ref('')
const outcome = ref('')
const previewing = ref(false)
const saving = ref(false)
const target = ref(null)
const preview = ref(null)
const reviewError = ref('')
const current = computed(() => history.value?.items.find(row => row.version === history.value.current_version))
const earliest = computed(() => date(history.value?.items.filter(row => row.restorable).at(-1)?.created_at))
const date = value => value ? new Date(value).toLocaleString(en.value ? 'en-US' : 'zh-CN') : '—'
const status = value => en.value ? value : ({
  saved: '已保存', applied: '已生效', succeeded: '已生效', completed: '已完成', pending: '待生效', failed: '失败',
  degraded: '部分异常', drained: '连接已排空', forced: '已强制执行', partial: '部分生效', partially_applied: '部分生效', running: '下发中', accepted: '已受理', queued: '排队中'
})[value] || value

function actionLabel(action = '') {
  if (en.value) return action.replace(/^service\./, '').replace(/[_.]/g, ' ')
  return ({
    'service.create': '创建', 'service.update': '修改', 'service.restore': '恢复',
    'service.patch': '编辑', 'service.retry': '重试', 'service.baseline': '升级基线',
    'service.enable': '启用', 'service.disable': '停用', 'service.delete': '删除'
  })[action] || action
}

function fieldLabel(key) {
  if (key === 'options') return en.value ? 'Advanced settings' : '高级配置'
  const field = TRACKED_PATHS.find(item => item.key === key)
  return field ? t(field.labelKey) : key
}

function reason(code) {
  const labels = {
    cutover_in_progress: ['请先完成或取消入口切换。', 'Complete or cancel the cutover first.'],
    deletion_in_progress: ['正在删除，暂不可恢复。', 'Deletion in progress.'],
    protected_fields_changed: ['凭据或受保护字段已改变，请在设置中重新配置。', 'Protected fields changed. Reconfigure them in Settings.'],
    dependency_changed: ['共享资源已改变，请先确认依赖。', 'Shared resources changed. Check dependencies.'],
    no_restorable_changes: ['没有可恢复的配置差异。', 'No restorable differences.'],
    permission_denied: ['无恢复权限。', 'No restore permission.']
  }
  return labels[code]?.[en.value ? 1 : 0] || code
}

let sequence = 0
async function load() {
  const seq = ++sequence
  loading.value = true
  error.value = ''
  try {
    const result = await fetchServiceHistory(props.service.id)
    if (sequence === seq) history.value = result
  } catch (err) {
    if (sequence !== seq) return
    history.value = null
    error.value = err.status === 403 ? reason('permission_denied') : (en.value ? 'History unavailable. Retry after storage is available.' : '无法读取历史，请确认存储正常后重试。')
  } finally {
    if (sequence === seq) loading.value = false
  }
}
function refresh() {
  emit('refresh')
  load()
}
watch(() => [props.service.id, props.service.version, props.service.status].join('/'), (_, old) => {
  if (old && old.split('/')[0] !== String(props.service.id)) {
    close()
    outcome.value = ''
    history.value = null
  }
  load()
}, { immediate: true })

function close() {
  target.value = null
  preview.value = null
  reviewError.value = ''
}

async function review(version) {
  close()
  target.value = { id: props.service.id, version, options: writeOptions({ version: history.value.current_version }) }
  const selected = target.value
  previewing.value = true
  try {
    const plan = await restoreService(selected.id, version, { version: selected.options.version, preview: true })
    if (target.value !== selected) return
    if (!plan.valid || !plan.plan_token) {
      reviewError.value = protectionError(plan, en.value)
      return
    }
    preview.value = plan
  } catch (err) {
    if (target.value === selected) reviewError.value = protectionError(err, en.value)
  } finally {
    if (target.value === selected) previewing.value = false
  }
}

async function apply() {
  if (!preview.value?.plan_token || saving.value) return
  const selected = target.value
  saving.value = true
  try {
    const result = await restoreService(selected.id, selected.version, { ...selected.options, planToken: preview.value.plan_token })
    qc.invalidateQueries({ queryKey: ['services'] })
    qc.invalidateQueries({ queryKey: ['agents'] })
    if (target.value !== selected) return
    close()
    outcome.value = (en.value ? 'Configuration saved. Check node progress below.' : '已保存新版本，请核对各节点生效进度。') + ' ' + (result.service?.version || '')
    refresh()
  } catch (err) {
    if (target.value === selected) reviewError.value = protectionError(err, en.value)
  } finally {
    saving.value = false
  }
}
</script>

<style scoped>
.history, .history article { display: grid; min-width: 0; gap: var(--space-3); justify-items: start; font-size: var(--text-sm); line-height: 1.55; overflow-wrap: anywhere; }
.history article { width: 100%; border-top: 1px solid var(--color-border); padding-top: var(--space-4); gap: var(--space-2); }
.history span { color: var(--color-text-secondary); }
.history__line { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-2); }
.history summary { cursor: pointer; color: var(--color-primary); padding-block: var(--space-2); }
.history details, .history article > div { max-width: 100%; }
</style>
