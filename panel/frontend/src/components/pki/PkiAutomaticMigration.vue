<template>
  <PkiSection
    v-if="migration || loadError"
    title="后量子自动迁移"
    aria-label="后量子自动迁移"
    :description="migration && !migration.enabled ? '启用后，节点沿用现有面板地址。系统自动换证，所有必需链路通过握手验证后切换至严格模式。' : ''"
  >
    <template #actions>
      <BaseButton v-if="!migration" variant="secondary" @click="refresh">重试</BaseButton>
      <BaseButton v-else-if="!migration.enabled" :loading="busy" :disabled="busy" @click="enable">
        启用自动迁移
      </BaseButton>
      <PkiStatusBadge
        v-else
        :status="migration.mode === 'strict' ? 'active' : 'info'"
        :label="migration.mode === 'strict' ? '严格模式' : '兼容模式'"
      />
    </template>
    <div v-if="error || loadError" class="migration-error" role="alert">{{ error || loadError }}</div>
    <template v-if="migration?.enabled">
      <div class="migration-progress" role="status">
        <strong>{{ phases[migration.phase] || '正在检查' }}</strong>
        <span>{{ locale === 'en-US' ? `${migration.ready} / ${migration.required} nodes ready` : `${migration.ready} / ${migration.required} 个节点就绪` }}</span>
      </div>
      <ul v-if="migration.blockers?.length" class="migration-blockers" aria-label="等待处理的链路">
        <li v-for="(blocker, index) in migration.blockers" :key="index">
          <div>
            <strong :title="blocker.agent_id || undefined">
              {{ agentDisplayName(blocker.agent_id) || kinds[blocker.kind] || '控制面' }}
            </strong>
            <span v-if="blocker.resource" class="migration-detail">{{ blocker.resource }}</span>
          </div>
          <span>{{ reasons[blocker.code] || '等待确认当前链路' }}</span>
          <time v-if="proofTime(blocker.last_proof)" :datetime="blocker.last_proof">
            {{ locale === 'en-US' ? `Last handshake ${proofTime(blocker.last_proof)}` : `上次握手 ${proofTime(blocker.last_proof)}` }}
          </time>
        </li>
      </ul>
    </template>
  </PkiSection>
</template>

<script setup>
import { onMounted, onUnmounted, ref } from 'vue'
import BaseButton from '../base/BaseButton.vue'
import PkiSection from './PkiSection.vue'
import PkiStatusBadge from './PkiStatusBadge.vue'
import { api } from '../../api/client'
import { locale } from '../../i18n/index.js'

defineProps({
  agentDisplayName: { type: Function, default: (id) => id }
})

const migration = ref(null)
const busy = ref(false)
const error = ref('')
const loadError = ref('')
let timer = 0
let refreshing = false
const requests = new AbortController()

const phases = {
  waiting_for_agents: '等待节点接入',
  rotating_ca: '正在轮换内部 CA',
  verifying_links: '正在验证链路',
  applying_strict: '正在切换严格模式',
  complete: '迁移完成'
}

const kinds = { authority: '内部 CA', relay: 'Relay', channel: 'Channel', plugin_rpc: '插件 RPC' }
const reasons = {
  authority_unavailable: '等待内部 CA 就绪',
  rotation_blocked: 'CA 轮换受阻，请查看操作记录',
  agent_offline: '等待节点上线',
  agent_update_required: '等待节点升级',
  tunnel_pending: '等待节点切换至安全通道',
  tunnel_unavailable: '安全通道暂时无法连接，节点会自动重试',
  task_stream_pending: '等待任务通道就绪',
  control_handshake_pending: '等待当前证书完成控制握手',
  current_certificate_pending: '等待节点应用当前证书',
  revision_pending: '等待节点应用当前配置',
  applied_revision_unknown: '等待当前配置记录',
  strict_mode_pending: '等待严格模式生效',
  strict_marker_retry: '严格模式已启用，正在重试本地状态写入',
  embedded_readiness_unavailable: '等待内置节点报告就绪状态',
  relay_handshake_pending: '等待 Relay 握手通过',
  relay_listener_unavailable: '等待 Relay 监听器可用',
  relay_owner_unavailable: '等待 Relay 所属节点上线',
  relay_pki_activation_pending: '等待 Relay 启用内部双向 TLS',
  relay_roster_pending: '等待 Relay 链路清单',
  channel_handshake_pending: '等待 Channel 握手通过',
  channel_peer_pending: '等待 Channel 对端就绪',
  channel_roster_pending: '等待 Channel 链路清单',
  rpc_handshake_pending: '等待插件 RPC 握手通过',
  rpc_attempt_pending: '等待配置中的插件 RPC 实例启动',
  rpc_roster_pending: '等待插件 RPC 实例清单'
}

function proofTime(value) {
  if (!value || value.startsWith('0001-')) return ''
  const time = new Date(value)
  return Number.isNaN(time.getTime()) ? '' : time.toLocaleString(locale.value)
}

function scheduleRefresh() {
  window.clearTimeout(timer)
  if (!requests.signal.aborted) {
    const pending = loadError.value || (migration.value?.enabled && migration.value.phase !== 'complete')
    timer = window.setTimeout(refresh, pending ? 5000 : 30000)
  }
}

async function refresh() {
  if (refreshing || busy.value) return
  refreshing = true
  const previous = migration.value
  try {
    const { data } = await api.get('/pki/control-migration', { signal: requests.signal })
    if (!busy.value && migration.value === previous && data?.migration) migration.value = data.migration
    loadError.value = ''
  } catch (cause) {
    if (!requests.signal.aborted && (cause.status || cause.response?.status) !== 404) {
      loadError.value = '暂时无法刷新自动迁移状态，系统会重试'
    }
  } finally {
    refreshing = false
    scheduleRefresh()
  }
}

async function enable() {
  busy.value = true
  error.value = ''
  try {
    const { data } = await api.post('/pki/control-migration/enable', {}, { signal: requests.signal })
    migration.value = data.migration
    loadError.value = ''
  } catch (cause) {
    if (!requests.signal.aborted) error.value = cause.response?.data?.message || '暂时无法启用自动迁移，请重试'
  } finally {
    busy.value = false
    scheduleRefresh()
  }
}

onMounted(refresh)
onUnmounted(() => {
  requests.abort()
  window.clearTimeout(timer)
})
</script>

<style scoped>
.migration-progress {
  align-items: center;
  display: flex;
  flex-wrap: wrap;
  gap: 8px 16px;
}

.migration-blockers {
  display: grid;
  gap: 8px;
  list-style: none;
  margin: 12px 0 0;
  padding: 0;
}

.migration-blockers li {
  display: flex;
  flex-wrap: wrap;
  gap: 6px 14px;
  overflow-wrap: anywhere;
}

.migration-detail {
  margin-inline-start: 6px;
}

.migration-error,
.migration-blockers time {
  font-size: 0.875rem;
}
</style>
